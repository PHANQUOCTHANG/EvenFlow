"""Cache ngu nghia -- lop giam tai lon nhat cua tro ly AI (L3, EV-161).

Hai tang, co chu y:
  1. Exact hash  -- 0 lan goi embedding, bat ~30% (nguoi ta hay copy cau goi y)
  2. Embedding   -- 1 lan goi embedding, uu tien Redis Vector Search (`FT.SEARCH KNN`)
                    va tu dong fallback ve quet cosine tren Hash neu Redis chua bat RediSearch.

Nguong 0.93 la chat. Ha nguong se tang ti le hit nhung bat dau tra loi lech y khach.
"""

from __future__ import annotations

import hashlib
import json
import logging
import re
import struct
import unicodedata
from typing import Any

from redis.asyncio import Redis
from redis.exceptions import RedisError

from app import metrics

log = logging.getLogger(__name__)

SIMILARITY_THRESHOLD = 0.93
TTL_SECONDS = 900  # 15 phut: du dai de phu mot dot mo ban, du ngan de khong cu
VECTOR_INDEX_NAME = "idx:ai_cache_vec"
VECTOR_KEY_PREFIX = "ai:vdoc:"


def normalize(text: str) -> str:
    """Chuan hoa de tang ti le trung o tang exact-hash.

    Bo dau, ha chu thuong, gom khoang trang, bo dau cau. "Con ve khong?" va
    "còn vé không" tro thanh cung mot khoa.
    """
    text = text.replace("đ", "d").replace("Đ", "d")
    text = unicodedata.normalize("NFD", text.lower())
    text = "".join(c for c in text if unicodedata.category(c) != "Mn")
    text = re.sub(r"[^\w\s]", " ", text)
    return re.sub(r"\s+", " ", text).strip()


def _pack_f32(vec: list[float]) -> bytes:
    return struct.pack(f"<{len(vec)}f", *vec)


def _escape_tag(val: str) -> str:
    return re.sub(r"([^a-zA-Z0-9_])", r"\\\1", val)


class SemanticCache:
    def __init__(
        self,
        redis: Redis,
        embedder,
        similarity_threshold: float = SIMILARITY_THRESHOLD,
    ) -> None:
        self._redis = redis
        self._embedder = embedder
        self._similarity_threshold = similarity_threshold
        self._vector_search_supported: bool | None = None
        self._index_dims: int | None = None
        self._lookups = 0
        self._hits = 0

    def key(self, event_id: str, question: str) -> str:
        """Khoa cache LUON gom event_id de khong bao gio tra nham su kien khac."""
        h = hashlib.sha256(normalize(question).encode()).hexdigest()[:16]
        return f"ai:cache:{{{event_id}}}:{h}"

    def _record_lookup(self, hit: bool) -> None:
        self._lookups += 1
        if hit:
            self._hits += 1
        metrics.CACHE_HIT.set(self._hits / self._lookups)

    async def _ensure_vector_index(self, dims: int) -> bool:
        """Tao RediSearch HNSW vector index mot lan; tra False neu Redis khong ho tro RediSearch."""
        if self._vector_search_supported is False:
            return False
        if self._vector_search_supported is True and self._index_dims == dims:
            return True
        if not hasattr(self._redis, "execute_command"):
            self._vector_search_supported = False
            return False
        try:
            await self._redis.execute_command(
                "FT.CREATE",
                VECTOR_INDEX_NAME,
                "ON",
                "HASH",
                "PREFIX",
                "1",
                VECTOR_KEY_PREFIX,
                "SCHEMA",
                "event_id",
                "TAG",
                "answer",
                "TEXT",
                "embedding",
                "VECTOR",
                "HNSW",
                "6",
                "TYPE",
                "FLOAT32",
                "DIM",
                str(dims),
                "DISTANCE_METRIC",
                "COSINE",
            )
            self._vector_search_supported = True
            self._index_dims = dims
            return True
        except (RedisError, RuntimeError, ConnectionError, OSError, TypeError, ValueError) as exc:
            msg = str(exc).lower()
            if "index already exists" in msg:
                self._vector_search_supported = True
                self._index_dims = dims
                return True
            if "unknown command" in msg or "unknown subcommand" in msg:
                self._vector_search_supported = False
                return False
            log.debug("FT.CREATE khong kha dung, fallback hash scan: %s", exc)
            self._vector_search_supported = False
            return False

    async def get(self, event_id: str, question: str) -> str | None:
        # Tang 1: exact hash, khong ton gi.
        if (hit := await self._redis.get(self.key(event_id, question))) is not None:
            self._record_lookup(True)
            return hit.decode() if isinstance(hit, bytes) else hit

        # Tang 2: lang gieng gan nhat theo embedding.
        try:
            vec = await self._embedder.embed(question)
        except Exception:
            log.exception("embed that bai, bo qua cache ngu nghia")
            self._record_lookup(False)
            return None

        neighbor = await self._nearest(event_id, vec)
        if neighbor is None:
            self._record_lookup(False)
            return None
        score, answer = neighbor
        if score < self._similarity_threshold:
            self._record_lookup(False)
            return None

        self._record_lookup(True)
        log.debug("cache ngu nghia hit", extra={"score": round(score, 3)})
        return answer

    async def put(self, event_id: str, question: str, answer: str) -> None:
        key = self.key(event_id, question)
        await self._redis.setex(key, TTL_SECONDS, answer)
        try:
            vec = await self._embedder.embed(question)
        except Exception:
            log.warning("embed that bai, bo qua ghi vector", exc_info=True)
            return

        if vec and await self._ensure_vector_index(len(vec)):
            doc_key = f"{VECTOR_KEY_PREFIX}{key}"
            try:
                async with self._redis.pipeline() as pipe:
                    pipe.hset(
                        doc_key,
                        mapping={
                            "event_id": event_id,
                            "answer": answer,
                            "embedding": _pack_f32(vec),
                        },
                    )
                    pipe.expire(doc_key, TTL_SECONDS)
                    await pipe.execute()
            except (TypeError, AttributeError):
                # Fallback neu mock pipeline khong ho tro `mapping=`.
                pass

        async with self._redis.pipeline() as pipe:
            pipe.hset(
                f"ai:vec:{{{event_id}}}",
                key,
                json.dumps({"v": vec, "a": answer}),
            )
            pipe.expire(f"ai:vec:{{{event_id}}}", TTL_SECONDS)
            await pipe.execute()

    async def _nearest(self, event_id: str, vec: list[float]) -> tuple[float, str] | None:
        """Uu tien FT.SEARCH KNN (RediSearch); fallback quet cosine tren Redis Hash."""
        if vec and await self._ensure_vector_index(len(vec)):
            knn = await self._nearest_ft_search(event_id, vec)
            if knn is not None:
                return knn

        raw = await self._redis.hgetall(f"ai:vec:{{{event_id}}}")
        if not raw:
            return None

        best: tuple[float, str] | None = None
        for payload in raw.values():
            try:
                item = json.loads(payload)
                item_v = item["v"]
                item_a = item["a"]
            except (TypeError, ValueError, KeyError):
                continue
            score = _cosine(vec, item_v)
            if best is None or score > best[0]:
                best = (score, item_a)
        return best

    async def _nearest_ft_search(
        self, event_id: str, vec: list[float]
    ) -> tuple[float, str] | None:
        query = f"(@event_id:{{{_escape_tag(event_id)}}})=>[KNN 1 @embedding $vec AS score]"
        try:
            res = await self._redis.execute_command(
                "FT.SEARCH",
                VECTOR_INDEX_NAME,
                query,
                "PARAMS",
                "2",
                "vec",
                _pack_f32(vec),
                "SORTBY",
                "score",
                "RETURN",
                "2",
                "answer",
                "score",
                "DIALECT",
                "2",
            )
        except (RedisError, RuntimeError, ConnectionError, OSError, TypeError, ValueError) as exc:
            log.debug("FT.SEARCH that bai, fallback hash scan: %s", exc)
            return None

        return _parse_ft_search_result(res)


def _parse_ft_search_result(res: Any) -> tuple[float, str] | None:
    """Doc ket qua [total, doc_key, [field, val, ...]] cua RediSearch FT.SEARCH."""
    if not isinstance(res, (list, tuple)) or len(res) < 3:
        return None
    fields_raw = res[2]
    fields: dict[str, str] = {}
    if isinstance(fields_raw, dict):
        fields = {
            (k.decode() if isinstance(k, bytes) else str(k)): (
                v.decode() if isinstance(v, bytes) else str(v)
            )
            for k, v in fields_raw.items()
        }
    elif isinstance(fields_raw, (list, tuple)):
        for i in range(0, len(fields_raw) - 1, 2):
            k = fields_raw[i].decode() if isinstance(fields_raw[i], bytes) else str(fields_raw[i])
            v = (
                fields_raw[i + 1].decode()
                if isinstance(fields_raw[i + 1], bytes)
                else str(fields_raw[i + 1])
            )
            fields[k] = v

    if "answer" not in fields or "score" not in fields:
        return None
    try:
        cosine_distance = float(fields["score"])
    except ValueError:
        return None
    # RediSearch COSINE distance = 1 - cosine_similarity.
    similarity = 1.0 - cosine_distance
    return similarity, fields["answer"]


def _cosine(a: list[float], b: list[float]) -> float:
    if len(a) != len(b):
        return 0.0
    dot = sum(x * y for x, y in zip(a, b))
    na = sum(x * x for x in a) ** 0.5
    nb = sum(y * y for y in b) ** 0.5
    if na == 0 or nb == 0:
        return 0.0
    return dot / (na * nb)
