"""Consumer cho hang doi ai.anomaly.q -- phat hien bat thuong va de xuat rule (EVF-90 / EV-167).

Nguyen tac BR-B2:
    - Gom cum thong ke truoc (summarize_clusters), KHONG day log tho/PII vao LLM.
    - Moi rule de xuat LUON co `status="PENDING_APPROVAL"` va `enabled=False`.
      Khong bao gio tu dong chan hay kich hoat rule khi chua co nguoi duyet.
"""

from __future__ import annotations

import functools
import json
import logging
import re
import uuid
from collections.abc import Callable
from dataclasses import asdict, dataclass
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

from app.gemini.client import GeminiClient, RateLimited, wrap_untrusted
from app.gemini.guarded import PermitDenied, guarded_generate
from app.mq.protocol import MAX_ATTEMPTS, PermanentError
from app.mq.runtime import Delivery
from app.pipeline.anomaly_cluster import ClusterSummary, summarize_clusters

log = logging.getLogger(__name__)

_PROMPTS = Path(__file__).parent.parent / "prompts"
ALLOWED_ACTIONS = {"CHALLENGE", "SLOW_LANE", "RATE_LIMIT"}


@dataclass(frozen=True)
class AnomalyJob:
    job_id: str
    event_id: str
    window_seconds: int
    events: list[dict[str, Any]]
    enqueued_at: float = 0.0


@dataclass(frozen=True)
class ProposedRule:
    proposal_id: str
    event_id: str
    cluster_id: str
    rule_name: str
    condition_expr: str
    recommended_action: str
    threshold: float
    confidence: float
    rationale: str
    cluster_stats: dict[str, Any]
    status: str = "PENDING_APPROVAL"
    enabled: bool = False
    model: str = "statistical-fallback"
    created_at: str = ""

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)


def _strip_json_fence(raw: str) -> str:
    txt = raw.strip()
    m = re.search(r"```(?:json)?\s*(\{.*?\})\s*```", txt, flags=re.DOTALL)
    if m:
        return m.group(1)
    return txt


def _fallback_proposal_from_cluster(event_id: str, cluster: ClusterSummary, *, model: str) -> ProposedRule:
    action = "CHALLENGE" if cluster.anomaly_score < 0.85 else "SLOW_LANE"
    return ProposedRule(
        proposal_id=str(uuid.uuid4()),
        event_id=event_id,
        cluster_id=cluster.cluster_id,
        rule_name=f"auto_cluster_{cluster.cluster_id}",
        condition_expr=(
            f"ua_family == '{cluster.ua_family}' and burst_ratio >= {max(0.5, round(cluster.burst_ratio - 0.1, 2))} "
            f"and mean_interval_ms <= {max(50, int(cluster.mean_interval_ms + 30))}"
        ),
        recommended_action=action,
        threshold=round(cluster.anomaly_score, 2),
        confidence=round(min(0.95, cluster.anomaly_score), 2),
        rationale=(
            f"Cum {cluster.cluster_id} ({cluster.sample_count} mau, {cluster.unique_fingerprints} fingerprint) "
            f"co burst_ratio={cluster.burst_ratio:.2f}, mean_interval_ms={cluster.mean_interval_ms:.1f}ms."
        ),
        cluster_stats=cluster.to_llm_dict(),
        status="PENDING_APPROVAL",
        enabled=False,
        model=model,
        created_at=datetime.now(UTC).isoformat(),
    )


class AnomalyConsumer:
    def __init__(
        self,
        gemini: GeminiClient,
        *,
        redis: Any = None,
        limiter: Any = None,
        circuit_tracker: Any = None,
        save_fn: Callable[[ProposedRule], Any] | None = None,
    ) -> None:
        self._gemini = gemini
        self._redis = redis
        self._save_fn = save_fn
        self._system_prompt = (_PROMPTS / "anomaly.v1.md").read_text(encoding="utf-8")
        self._generate = (
            functools.partial(guarded_generate, limiter, gemini, circuit_tracker=circuit_tracker)
            if limiter is not None
            else gemini.generate
        )

    @staticmethod
    def parse(body: bytes) -> AnomalyJob:
        data = json.loads(body.decode("utf-8"))
        if not isinstance(data, dict):
            raise TypeError("payload anomaly phai la JSON object")
        event_id = str(data.get("event_id") or "").strip()
        if not event_id:
            raise ValueError("thieu event_id trong job anomaly")
        events = data.get("events")
        if not isinstance(events, list):
            raise TypeError("events phai la danh sach")
        return AnomalyJob(
            job_id=str(data.get("job_id") or ""),
            event_id=event_id,
            window_seconds=int(data.get("window_seconds") or 30),
            events=events,
            enqueued_at=float(data.get("enqueued_at") or 0.0),
        )

    def build_prompt(self, cluster: ClusterSummary) -> str:
        # Chi truyen dac trung cum da an danh, KHONG bao gio truyen log tho.
        payload = json.dumps(cluster.to_llm_dict(), ensure_ascii=False, indent=2)
        return "\n\n".join([
            self._system_prompt,
            wrap_untrusted("dac_trung_cum_thong_ke", payload),
        ])

    async def analyze_cluster(
        self,
        event_id: str,
        cluster: ClusterSummary,
        *,
        allow_fallback: bool = True,
    ) -> ProposedRule:
        if getattr(self._gemini, "_mock", False):
            return _fallback_proposal_from_cluster(event_id, cluster, model="mock+statistical")

        try:
            gen = await self._generate(self.build_prompt(cluster), max_output_tokens=512)
            parsed = json.loads(_strip_json_fence(gen.text or ""))
            action = str(parsed.get("recommended_action") or "CHALLENGE").upper()
            if action not in ALLOWED_ACTIONS:
                action = "CHALLENGE"
            threshold = float(parsed.get("threshold", cluster.anomaly_score))
            confidence = float(parsed.get("confidence", cluster.anomaly_score))
            # BR-B2: bat buoc PENDING_APPROVAL va enabled=False bat ke LLM tra gi.
            return ProposedRule(
                proposal_id=str(uuid.uuid4()),
                event_id=event_id,
                cluster_id=cluster.cluster_id,
                rule_name=str(parsed.get("rule_name") or f"cluster_{cluster.cluster_id}")[:64],
                condition_expr=str(parsed.get("condition_expr") or f"burst_ratio >= {cluster.burst_ratio}")[:256],
                recommended_action=action,
                threshold=max(0.0, min(1.0, threshold)),
                confidence=max(0.0, min(1.0, confidence)),
                rationale=str(parsed.get("rationale") or "")[:500],
                cluster_stats=cluster.to_llm_dict(),
                status="PENDING_APPROVAL",
                enabled=False,
                model=gen.model,
                created_at=datetime.now(UTC).isoformat(),
            )
        except (PermitDenied, RateLimited):
            if not allow_fallback:
                raise
            return _fallback_proposal_from_cluster(event_id, cluster, model="statistical-fallback")
        except Exception as exc:
            if not allow_fallback:
                raise
            log.warning("LLM anomaly phan tich loi, dung statistical fallback: %s", exc)
            return _fallback_proposal_from_cluster(event_id, cluster, model="statistical-fallback")

    async def handle_message(self, body: bytes, *, allow_fallback: bool = True) -> list[ProposedRule]:
        job = self.parse(body)
        clusters = summarize_clusters(job.events, window_seconds=job.window_seconds)
        if not clusters:
            return []

        proposals: list[ProposedRule] = []
        for cluster in clusters[:3]:
            prop = await self.analyze_cluster(job.event_id, cluster, allow_fallback=allow_fallback)
            await self._persist(prop)
            proposals.append(prop)
        return proposals

    async def _persist(self, prop: ProposedRule) -> None:
        if self._save_fn is not None:
            res = self._save_fn(prop)
            if hasattr(res, "__await__"):
                await res
            return
        if self._redis is not None:
            key = f"ai:anomaly:proposals:{prop.event_id}"
            await self._redis.hset(key, prop.proposal_id, json.dumps(prop.to_dict(), ensure_ascii=False))
            await self._redis.expire(key, 7 * 24 * 3600)


def make_handler(consumer: AnomalyConsumer):
    """Noi AnomalyConsumer vao ConsumerRuntime (`ai.anomaly.q`)."""

    async def handler(delivery: Delivery) -> str | None:
        try:
            allow_fallback = delivery.attempt >= MAX_ATTEMPTS
            await consumer.handle_message(delivery.body, allow_fallback=allow_fallback)
            return None
        except PermanentError:
            raise
        except (json.JSONDecodeError, UnicodeDecodeError, ValueError, TypeError) as exc:
            raise PermanentError(f"job anomaly hong: {type(exc).__name__}") from exc

    return handler
