"""Tool-call lay so lieu THAT tu he thong (BR-A5, EV-163).

Nguyen tac xuyen suot cua thiet ke AI trong EventFlow:

    LLM DIEN GIAI. HE THONG TINH TOAN.

Moi con so xuat hien trong cau tra loi cua tro ly -- vi tri hang cho, thoi gian
uoc tinh, tinh trang ve, doanh so trong bao cao -- deu phai di qua day. Khong
bao gio de mo hinh tu nghi ra mot con so.

Ly do rat cu the: mot cau tra loi sai kieu "ban o vi tri 200, khoang 5 phut nua"
trong khi that ra khach o vi tri 40.000 se tao ra mot lan khieu nai that, va
hang nghin lan nhu the trong mot dot mo ban thi thanh su co truyen thong.
"""

from __future__ import annotations

import asyncio
import logging
import math
import re
from dataclasses import dataclass, field

import httpx

log = logging.getLogger(__name__)

_NUMBER_RE = re.compile(r"\d+(?:[.,]\d+)*")


class ToolError(RuntimeError):
    """Loi khi goi tool phu thuoc ben ngoai (HTTP status, timeout, connection)."""


def extract_numbers(text: str) -> set[str]:
    """Trich xuat cac token so da chuan hoa (bo dau ngan cach hang nghin) de truy nguyen."""
    out: set[str] = set()
    for raw in _NUMBER_RE.findall(text):
        normalized = raw.replace(",", "").replace(".", "")
        if normalized:
            out.add(normalized)
        # Giu them dang thap phan goc neu co (vd 1.5 -> 1.5 va 1, 5)
        out.add(raw)
    return out


@dataclass(frozen=True)
class GroundedContext:
    """Ngu canh da xac minh tu he thong that va tap con so hop le cho bo loc dau ra."""

    summary_text: str
    grounded_numbers: frozenset[str] = field(default_factory=frozenset)


class SystemTools:
    """Cac cong cu doc so lieu that. Chi doc, khong bao gio ghi.

    Tro ly AI khong duoc phep thay doi trang thai he thong -- khong huy don,
    khong giu ve, khong dieu chinh hang cho. Quyen ghi khong nam o day de
    mot cu prompt injection thanh cong cung khong lam duoc gi nguy hiem.

    Duong dan phai khop bang route cua gateway (services/gateway/internal/proxy/routes.go):
    event-service nam duoi /api/v1/events/{id}; queue va availability van o /v1.
    """

    def __init__(self, base_url: str, client: httpx.AsyncClient | None = None) -> None:
        self._base = base_url.rstrip("/")
        self._client = client or httpx.AsyncClient(timeout=2.0)

    async def queue_position(self, event_id: str, queue_token: str) -> dict:
        """Vi tri that trong hang cho."""
        try:
            r = await self._client.get(
                f"{self._base}/v1/events/{event_id}/queue/status",
                headers={"X-Queue-Token": queue_token},
            )
            r.raise_for_status()
            return r.json()
        except httpx.HTTPError as exc:
            raise ToolError(f"queue_position that bai: {exc}") from exc

    async def availability_bucket(self, event_id: str) -> str:
        """Tinh trang ve dang KHOANG, khong phai con so chinh xac.

        Tra ve MANY / FEW / SOLD_OUT. Con so chinh xac bi giau di co chu y
        (BR-A4): no vua gay tam ly hoang loan, vua cho bot mot kenh do toc do
        ban de canh thoi gian tan cong.
        """
        try:
            r = await self._client.get(f"{self._base}/v1/events/{event_id}/availability")
            r.raise_for_status()
            return r.json().get("bucket", "MANY")
        except httpx.HTTPError as exc:
            raise ToolError(f"availability_bucket that bai: {exc}") from exc

    async def _fetch_event(self, event_id: str) -> dict:
        """Doc chi tiet su kien theo route chuan qua gateway (/api/v1/events/{id})."""
        r = await self._client.get(f"{self._base}/api/v1/events/{event_id}")
        r.raise_for_status()
        return r.json()

    async def event_config(self, event_id: str) -> dict:
        """Cau hinh dung de dien vao template FAQ."""
        try:
            data = await self._fetch_event(event_id)
            return {
                "max_per_identity": data.get("max_per_identity", 4),
                "hold_minutes": data.get("hold_ttl_seconds", 600) // 60,
            }
        except httpx.HTTPError as exc:
            raise ToolError(f"event_config that bai: {exc}") from exc

    async def event_context(self, event_id: str) -> str:
        """Ngu canh su kien de nhet vao prompt.

        Chi lay cac truong CAN cho viec tra loi. Nhet ca ban ghi vao prompt vua
        ton token vua tang be mat ro ri thong tin noi bo.
        """
        try:
            d = await self._fetch_event(event_id)
            fields = ("title", "venue", "starts_at", "sale_start_at", "description")
            return "\n".join(f"{k}: {d.get(k, '')}" for k in fields)
        except httpx.HTTPError as exc:
            raise ToolError(f"event_context that bai: {exc}") from exc

    async def gather_grounded_context(
        self, event_id: str, queue_token: str = ""
    ) -> GroundedContext:
        """Gom du lieu su kien + trang thai ve + vi tri hang cho (neu co token) thanh ngu canh xac thuc."""
        lines: list[str] = []
        numbers: set[str] = set()

        async def _safe_event() -> dict | None:
            try:
                return await self._fetch_event(event_id)
            except (ToolError, httpx.HTTPError) as exc:
                log.warning("gather event failed: %s", exc)
                return None

        async def _safe_avail() -> str | None:
            try:
                return await self.availability_bucket(event_id)
            except (ToolError, httpx.HTTPError) as exc:
                log.warning("gather availability failed: %s", exc)
                return None

        async def _safe_queue() -> dict | None:
            if not queue_token:
                return None
            try:
                return await self.queue_position(event_id, queue_token)
            except (ToolError, httpx.HTTPError) as exc:
                log.warning("gather queue_position failed: %s", exc)
                return None

        evt, bucket, pos = await asyncio.gather(_safe_event(), _safe_avail(), _safe_queue())

        if evt:
            for k in ("title", "venue", "starts_at", "sale_start_at", "description"):
                val = evt.get(k, "")
                line = f"{k}: {val}"
                lines.append(line)
                numbers |= extract_numbers(str(val))
            max_id = evt.get("max_per_identity")
            hold_sec = evt.get("hold_ttl_seconds")
            if max_id is not None:
                lines.append(f"max_per_identity: {max_id}")
                numbers |= extract_numbers(str(max_id))
            if isinstance(hold_sec, (int, float)) and hold_sec > 0:
                hold_min = max(1, int(hold_sec) // 60)
                lines.append(f"hold_minutes: {hold_min}")
                numbers.add(str(hold_min))

        if bucket:
            # Chi dua khoang (MANY / FEW / SOLD_OUT), TUYET DOI khong dua so ton chinh xac (BR-A4).
            lines.append(f"availability_bucket: {bucket}")

        if pos:
            state = pos.get("state", "")
            lines.append(f"queue_state: {state}")
            rank = pos.get("rank")
            if isinstance(rank, (int, float)) and not isinstance(rank, bool):
                rank_int = int(rank)
                lines.append(f"queue_rank: {rank_int}")
                numbers.add(str(rank_int))
            eta_sec = pos.get("eta_seconds")
            if isinstance(eta_sec, (int, float)) and not isinstance(eta_sec, bool) and eta_sec > 0:
                eta_min = max(1, math.ceil(float(eta_sec) / 60.0))
                lines.append(f"queue_eta_minutes: {eta_min}")
                numbers.add(str(eta_min))

        return GroundedContext(
            summary_text="\n".join(lines),
            grounded_numbers=frozenset(numbers),
        )
