"""Unit tests for SignalWriter, GeminiCircuitTracker, and SignalCache gauge sync (EV-164)."""

from __future__ import annotations

import pytest

from app import metrics
from app.pipeline.degradation import (
    KEY_BUDGET_RATIO,
    KEY_CIRCUIT_OPEN,
    KEY_QUEUE_LAG,
    GeminiCircuitTracker,
    Mode,
    SignalCache,
    SignalReader,
    SignalWriter,
    mode_value,
)


class FakeSetexRedis:
    """In-memory async Redis double tracking setex calls and supporting get/error injection."""

    def __init__(
        self,
        data: dict[str, str | bytes] | None = None,
        *,
        fail: bool = False,
        fail_keys: set[str] | None = None,
    ) -> None:
        self.data: dict[str, str | bytes] = dict(data or {})
        self.fail = fail
        self.fail_keys = fail_keys or set()
        self.calls: list[tuple[str, int, str]] = []

    async def setex(self, key: str, ttl_seconds: int, value: str) -> None:
        if self.fail or key in self.fail_keys:
            raise ConnectionError("redis down")
        self.calls.append((key, ttl_seconds, value))
        self.data[key] = value

    async def get(self, key: str) -> str | bytes | None:
        if self.fail or key in self.fail_keys:
            raise ConnectionError(f"redis failed on {key}")
        return self.data.get(key)


def test_mode_value_matches_prometheus_enum() -> None:
    assert mode_value(Mode.NORMAL) == 0
    assert mode_value(Mode.SAVING) == 1
    assert mode_value(Mode.FAQ_ONLY) == 2
    assert mode_value(Mode.OFF) == 3


@pytest.mark.asyncio
async def test_signal_writer_publishes_formatted_values_and_clamps_negatives() -> None:
    redis = FakeSetexRedis()
    writer = SignalWriter(redis)

    await writer.publish_queue_lag(42.567, ttl_seconds=45)
    await writer.publish_queue_lag(-3.2)
    await writer.publish_circuit_open(True, ttl_seconds=90)
    await writer.publish_circuit_open(False, ttl_seconds=90)
    await writer.publish_budget_ratio(0.81234, ttl_seconds=180)
    await writer.publish_budget_ratio(-0.5)

    assert redis.calls == [
        (KEY_QUEUE_LAG, 45, "42.57"),
        (KEY_QUEUE_LAG, 30, "0.00"),
        (KEY_CIRCUIT_OPEN, 90, "1"),
        (KEY_CIRCUIT_OPEN, 90, "0"),
        (KEY_BUDGET_RATIO, 180, "0.8123"),
        (KEY_BUDGET_RATIO, 120, "0.0000"),
    ]


@pytest.mark.asyncio
async def test_signal_writer_swallows_redis_errors() -> None:
    redis = FakeSetexRedis(fail=True)
    writer = SignalWriter(redis)

    await writer.publish_queue_lag(15.0)
    await writer.publish_circuit_open(True)
    await writer.publish_budget_ratio(0.95)
    assert redis.calls == []


@pytest.mark.asyncio
async def test_circuit_tracker_opens_at_threshold_dedups_and_closes_on_success() -> None:
    redis = FakeSetexRedis()
    writer = SignalWriter(redis)
    tracker = GeminiCircuitTracker(writer, failure_threshold=3, cooldown_ttl_seconds=45)

    assert await tracker.record_failure() is False
    assert await tracker.record_failure() is False
    assert tracker.is_open is False
    assert redis.calls == []

    # 3rd failure opens circuit and emits once
    assert await tracker.record_failure() is True
    assert tracker.is_open is True
    assert redis.calls == [(KEY_CIRCUIT_OPEN, 45, "1")]

    # 4th consecutive failure stays open without duplicate setex
    assert await tracker.record_failure() is True
    assert len(redis.calls) == 1

    # Recovery closes circuit and resets state
    await tracker.record_success()
    assert tracker.is_open is False
    assert redis.calls == [
        (KEY_CIRCUIT_OPEN, 45, "1"),
        (KEY_CIRCUIT_OPEN, 45, "0"),
    ]

    # Repeated success while already closed emits nothing
    await tracker.record_success()
    assert len(redis.calls) == 2


@pytest.mark.asyncio
async def test_circuit_tracker_resets_partial_failures_and_handles_no_writer() -> None:
    redis = FakeSetexRedis()
    writer = SignalWriter(redis)
    tracker = GeminiCircuitTracker(writer, failure_threshold=3)

    assert await tracker.record_failure() is False
    assert await tracker.record_failure() is False
    await tracker.record_success()
    assert await tracker.record_failure() is False
    assert await tracker.record_failure() is False
    assert tracker.is_open is False
    assert redis.calls == []

    no_writer = GeminiCircuitTracker(writer=None, failure_threshold=0)
    assert await no_writer.record_failure() is True
    assert no_writer.is_open is True
    await no_writer.record_success()
    assert no_writer.is_open is False


@pytest.mark.asyncio
async def test_signal_cache_updates_prometheus_mode_gauge() -> None:
    redis = FakeSetexRedis()
    cache = SignalCache(SignalReader(redis))

    await cache.refresh()
    assert metrics.MODE._value.get() == 0.0

    redis.data[KEY_QUEUE_LAG] = "45.0"
    await cache.refresh()
    assert metrics.MODE._value.get() == 1.0

    redis.data[KEY_BUDGET_RATIO] = "1.0"
    await cache.refresh()
    assert metrics.MODE._value.get() == 2.0

    redis.data[KEY_CIRCUIT_OPEN] = "1"
    await cache.refresh()
    assert metrics.MODE._value.get() == 3.0


@pytest.mark.asyncio
async def test_signal_reader_handles_partial_key_failures() -> None:
    redis = FakeSetexRedis(
        data={
            KEY_QUEUE_LAG: "45.0",
            KEY_BUDGET_RATIO: "0.85",
            KEY_CIRCUIT_OPEN: "0",
        },
        fail_keys={KEY_QUEUE_LAG},
    )
    reader = SignalReader(redis)
    signals = await reader.fetch()

    assert signals.chat_queue_lag_seconds == 0.0
    assert signals.budget_used_ratio == pytest.approx(0.85)
    assert signals.gemini_circuit_open is False
