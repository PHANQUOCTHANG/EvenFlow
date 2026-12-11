"""Theo doi va kiem soat ngan sach token theo tung su kien (EV-165, BR-A6).

Nguong nghiep vu:
- Cham 80% ngan sach -> canh bao Ops + nang nac su kien len SAVING.
- Cham 100% ngan sach -> tu dong khoa LLM sang FAQ_ONLY cho su kien do va bao Ops.
"""

from __future__ import annotations

import logging
from dataclasses import dataclass
from typing import Any

from redis.asyncio import Redis

from app import metrics

log = logging.getLogger(__name__)

ALERT_THRESHOLD = 0.80
EXHAUST_THRESHOLD = 1.0
DEFAULT_EVENT_LIMIT = 2_000_000


def _key_used(event_id: str) -> str:
    return f"ai:budget:{{{event_id}}}:used"


def _key_limit(event_id: str) -> str:
    return f"ai:budget:{{{event_id}}}:limit"


def _key_alerted_80(event_id: str) -> str:
    return f"ai:budget:{{{event_id}}}:alerted_80"


def _key_alerted_100(event_id: str) -> str:
    return f"ai:budget:{{{event_id}}}:alerted_100"


@dataclass(frozen=True)
class BudgetStatus:
    event_id: str
    used_tokens: int
    limit_tokens: int
    ratio: float
    alert_80: bool
    exhausted_100: bool
    newly_alerted_80: bool = False
    newly_exhausted_100: bool = False

    @property
    def state(self) -> str:
        if self.exhausted_100:
            return "EXHAUSTED_100"
        if self.alert_80:
            return "WARNING_80"
        return "NORMAL"

    def to_dict(self) -> dict[str, Any]:
        return {
            "event_id": self.event_id,
            "used_tokens": self.used_tokens,
            "limit_tokens": self.limit_tokens,
            "ratio": round(self.ratio, 4),
            "alert_80": self.alert_80,
            "exhausted_100": self.exhausted_100,
            "state": self.state,
        }


class EventTokenBudget:
    """Bo dem token theo su kien luu tren Redis, tu canh bao 80% va khoa o 100%."""

    def __init__(
        self,
        redis: Redis,
        *,
        default_limit: int = DEFAULT_EVENT_LIMIT,
        signal_writer: Any = None,
    ) -> None:
        self._redis = redis
        self._default_limit = max(1, default_limit)
        self._signal_writer = signal_writer

    async def set_limit(self, event_id: str, limit_tokens: int) -> int:
        if limit_tokens <= 0:
            raise ValueError("limit_tokens phai > 0")
        await self._redis.set(_key_limit(event_id), str(limit_tokens))
        return limit_tokens

    async def get_limit(self, event_id: str) -> int:
        raw = await self._redis.get(_key_limit(event_id))
        if raw is None:
            return self._default_limit
        try:
            val = int(raw.decode() if isinstance(raw, bytes) else raw)
            return val if val > 0 else self._default_limit
        except (ValueError, TypeError):
            return self._default_limit

    async def status(self, event_id: str) -> BudgetStatus:
        try:
            used_raw = await self._redis.get(_key_used(event_id))
            used = int(used_raw.decode() if isinstance(used_raw, bytes) else (used_raw or 0))
            limit = await self.get_limit(event_id)
        except (RuntimeError, ConnectionError, OSError, ValueError, TypeError) as exc:
            log.warning("doc budget su kien %s that bai: %s", event_id, exc)
            return BudgetStatus(
                event_id=event_id,
                used_tokens=0,
                limit_tokens=self._default_limit,
                ratio=0.0,
                alert_80=False,
                exhausted_100=False,
            )

        ratio = min(used / limit, 99.0) if limit > 0 else 0.0
        return BudgetStatus(
            event_id=event_id,
            used_tokens=max(0, used),
            limit_tokens=limit,
            ratio=ratio,
            alert_80=ratio >= ALERT_THRESHOLD,
            exhausted_100=ratio >= EXHAUST_THRESHOLD,
        )

    async def record_usage(self, event_id: str, tokens: int) -> BudgetStatus:
        """Cong token thuc dung cho `event_id` va kich hoat canh bao 80% / khoa 100% neu cham nguong."""
        delta = max(0, int(tokens))
        try:
            used = int(await self._redis.incrby(_key_used(event_id), delta))
            limit = await self.get_limit(event_id)
        except (RuntimeError, ConnectionError, OSError, ValueError, TypeError) as exc:
            log.warning("cap nhat budget su kien %s that bai: %s", event_id, exc)
            return BudgetStatus(
                event_id=event_id,
                used_tokens=0,
                limit_tokens=self._default_limit,
                ratio=0.0,
                alert_80=False,
                exhausted_100=False,
            )

        ratio = used / limit if limit > 0 else 0.0
        newly_80 = False
        newly_100 = False

        # setnx tra True dung mot lan cho moi nguong de tranh spam canh bao Ops.
        if ratio >= ALERT_THRESHOLD and await self._redis.set(_key_alerted_80(event_id), "1", nx=True):
            newly_80 = True
            metrics.BUDGET_ALERTS_TOTAL.labels("80%").inc()
            log.warning(
                "Ops Alert: su kien %s da dung %.1f%% ngan sach token (%d/%d)",
                event_id,
                ratio * 100.0,
                used,
                limit,
            )

        if ratio >= EXHAUST_THRESHOLD and await self._redis.set(_key_alerted_100(event_id), "1", nx=True):
            newly_100 = True
            metrics.BUDGET_ALERTS_TOTAL.labels("100%").inc()
            log.error(
                "Ops Alert: su kien %s HET 100%% ngan sach token (%d/%d) -> tu khoa FAQ_ONLY",
                event_id,
                used,
                limit,
            )

        if self._signal_writer is not None and ratio >= ALERT_THRESHOLD:
            await self._signal_writer.publish_budget_ratio(ratio)

        return BudgetStatus(
            event_id=event_id,
            used_tokens=used,
            limit_tokens=limit,
            ratio=ratio,
            alert_80=ratio >= ALERT_THRESHOLD,
            exhausted_100=ratio >= EXHAUST_THRESHOLD,
            newly_alerted_80=newly_80,
            newly_exhausted_100=newly_100,
        )
