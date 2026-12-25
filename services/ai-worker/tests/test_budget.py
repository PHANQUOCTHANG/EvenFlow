"""Unit tests for per-event token budget tracker (EV-165, BR-A6)."""

from __future__ import annotations

import pytest

from app import metrics
from app.pipeline.budget import (
    ALERT_THRESHOLD,
    DEFAULT_EVENT_LIMIT,
    EXHAUST_THRESHOLD,
    EventTokenBudget,
    _key_limit,
    _key_used,
)


class FakeRedis:
    """In-memory async Redis double supporting get, set(nx=...), and incrby."""

    def __init__(self, data: dict[str, str | bytes] | None = None, fail: bool = False) -> None:
        self.data: dict[str, str | bytes] = dict(data or {})
        self.fail = fail

    async def get(self, key: str) -> str | bytes | None:
        if self.fail:
            raise ConnectionError("redis down")
        return self.data.get(key)

    async def set(self, key: str, value: str, nx: bool = False) -> bool:
        if self.fail:
            raise ConnectionError("redis down")
        if nx and key in self.data:
            return False
        self.data[key] = value
        return True

    async def incrby(self, key: str, delta: int) -> int:
        if self.fail:
            raise ConnectionError("redis down")
        raw = self.data.get(key, "0")
        current = int(raw.decode() if isinstance(raw, bytes) else raw)
        updated = current + delta
        self.data[key] = str(updated)
        return updated


class FakeSignalWriter:
    """Spy signal writer capturing published budget ratios."""

    def __init__(self) -> None:
        self.published_ratios: list[float] = []

    async def publish_budget_ratio(self, ratio: float, ttl_seconds: int = 120) -> None:
        self.published_ratios.append(ratio)


@pytest.mark.asyncio
async def test_set_and_get_limit_valid_and_invalid() -> None:
    redis = FakeRedis()
    tracker = EventTokenBudget(redis, default_limit=2500)

    assert await tracker.get_limit("ev-1") == 2500

    assert await tracker.set_limit("ev-1", 5000) == 5000
    assert await tracker.get_limit("ev-1") == 5000

    redis.data[_key_limit("ev-bytes")] = b"7500"
    assert await tracker.get_limit("ev-bytes") == 7500

    for bad_val in ("abc", "0", "-10"):
        redis.data[_key_limit("ev-bad")] = bad_val
        assert await tracker.get_limit("ev-bad") == 2500

    with pytest.raises(ValueError):
        await tracker.set_limit("ev-1", 0)
    with pytest.raises(ValueError):
        await tracker.set_limit("ev-1", -5)

    clamped = EventTokenBudget(redis, default_limit=0)
    assert await clamped.get_limit("ev-missing") == 1
    assert DEFAULT_EVENT_LIMIT == 2_000_000


@pytest.mark.asyncio
async def test_status_states_and_serialization() -> None:
    redis = FakeRedis()
    tracker = EventTokenBudget(redis, default_limit=1000)

    fresh = await tracker.status("ev-s")
    assert fresh.used_tokens == 0
    assert fresh.limit_tokens == 1000
    assert fresh.ratio == 0.0
    assert fresh.alert_80 is False
    assert fresh.exhausted_100 is False
    assert fresh.state == "NORMAL"
    assert fresh.to_dict() == {
        "event_id": "ev-s",
        "used_tokens": 0,
        "limit_tokens": 1000,
        "ratio": 0.0,
        "alert_80": False,
        "exhausted_100": False,
        "state": "NORMAL",
    }

    redis.data[_key_used("ev-s")] = "800"
    warn = await tracker.status("ev-s")
    assert warn.ratio == pytest.approx(ALERT_THRESHOLD)
    assert warn.alert_80 is True
    assert warn.exhausted_100 is False
    assert warn.state == "WARNING_80"

    redis.data[_key_used("ev-s")] = "1000"
    exhausted = await tracker.status("ev-s")
    assert exhausted.ratio == pytest.approx(EXHAUST_THRESHOLD)
    assert exhausted.alert_80 is True
    assert exhausted.exhausted_100 is True
    assert exhausted.state == "EXHAUSTED_100"

    redis.data[_key_used("ev-s")] = "200000"
    capped = await tracker.status("ev-s")
    assert capped.ratio == 99.0


@pytest.mark.asyncio
async def test_record_usage_thresholds_dedup_metrics_and_signal_writer() -> None:
    redis = FakeRedis()
    writer = FakeSignalWriter()
    tracker = EventTokenBudget(redis, default_limit=1000, signal_writer=writer)

    base_80 = metrics.BUDGET_ALERTS_TOTAL.labels("80%")._value.get()
    base_100 = metrics.BUDGET_ALERTS_TOTAL.labels("100%")._value.get()

    s1 = await tracker.record_usage("ev-dedup", 500)
    assert s1.used_tokens == 500
    assert s1.alert_80 is False
    assert s1.newly_alerted_80 is False
    assert s1.newly_exhausted_100 is False
    assert writer.published_ratios == []

    # Crossing 80%: fires alert and metric once, publishes ratio
    s2 = await tracker.record_usage("ev-dedup", 300)
    assert s2.used_tokens == 800
    assert s2.alert_80 is True
    assert s2.exhausted_100 is False
    assert s2.newly_alerted_80 is True
    assert s2.newly_exhausted_100 is False
    assert metrics.BUDGET_ALERTS_TOTAL.labels("80%")._value.get() == base_80 + 1
    assert writer.published_ratios == [pytest.approx(0.8)]

    # Staying between 80% and 100%: does not re-trigger 80% alert
    s3 = await tracker.record_usage("ev-dedup", 100)
    assert s3.used_tokens == 900
    assert s3.alert_80 is True
    assert s3.newly_alerted_80 is False
    assert metrics.BUDGET_ALERTS_TOTAL.labels("80%")._value.get() == base_80 + 1
    assert writer.published_ratios == [pytest.approx(0.8), pytest.approx(0.9)]

    # Reaching 100%: fires exhaustion alert and metric once
    s4 = await tracker.record_usage("ev-dedup", 100)
    assert s4.used_tokens == 1000
    assert s4.exhausted_100 is True
    assert s4.newly_alerted_80 is False
    assert s4.newly_exhausted_100 is True
    assert metrics.BUDGET_ALERTS_TOTAL.labels("100%")._value.get() == base_100 + 1

    # Additional usage above 100%: does not duplicate 100% alert
    s5 = await tracker.record_usage("ev-dedup", 50)
    assert s5.used_tokens == 1050
    assert s5.newly_exhausted_100 is False
    assert metrics.BUDGET_ALERTS_TOTAL.labels("100%")._value.get() == base_100 + 1


@pytest.mark.asyncio
async def test_record_usage_single_jump_triggers_both_alerts_and_clamps_negative() -> None:
    redis = FakeRedis()
    tracker = EventTokenBudget(redis, default_limit=1000)

    neg = await tracker.record_usage("ev-jump", -50)
    assert neg.used_tokens == 0
    assert neg.state == "NORMAL"

    jump = await tracker.record_usage("ev-jump", 1200)
    assert jump.used_tokens == 1200
    assert jump.alert_80 is True
    assert jump.exhausted_100 is True
    assert jump.newly_alerted_80 is True
    assert jump.newly_exhausted_100 is True
    assert jump.state == "EXHAUSTED_100"


@pytest.mark.asyncio
async def test_redis_errors_degrade_safely() -> None:
    redis = FakeRedis(fail=True)
    tracker = EventTokenBudget(redis, default_limit=4000)

    st = await tracker.status("ev-err")
    rec = await tracker.record_usage("ev-err", 250)

    for res in (st, rec):
        assert res.event_id == "ev-err"
        assert res.used_tokens == 0
        assert res.limit_tokens == 4000
        assert res.ratio == 0.0
        assert res.alert_80 is False
        assert res.exhausted_100 is False
        assert res.state == "NORMAL"
