"""Unit tests for FastAPI health, metrics, admin mode, and admin budget endpoints (EV-165)."""

from __future__ import annotations

import pytest
from fastapi.testclient import TestClient

from app import main
from app.pipeline.budget import EventTokenBudget, _key_used
from app.pipeline.degradation import KEY_MANUAL_OVERRIDE, SignalCache, SignalReader


class FakeAdminRedis:
    """In-memory async Redis double for FastAPI admin and readiness endpoints."""

    def __init__(self, *, fail_ping: bool = False, fail_write: bool = False) -> None:
        self.data: dict[str, str | bytes] = {}
        self.fail_ping = fail_ping
        self.fail_write = fail_write

    async def ping(self) -> bool:
        if self.fail_ping:
            raise ConnectionError("redis ping failed")
        return True

    async def get(self, key: str) -> str | bytes | None:
        return self.data.get(key)

    async def set(self, key: str, value: str, nx: bool = False) -> bool:
        if self.fail_write:
            raise ConnectionError("redis write failed")
        if nx and key in self.data:
            return False
        self.data[key] = value
        return True

    async def delete(self, *keys: str) -> int:
        if self.fail_write:
            raise ConnectionError("redis delete failed")
        removed = 0
        for key in keys:
            if key in self.data:
                del self.data[key]
                removed += 1
        return removed

    async def incrby(self, key: str, delta: int) -> int:
        raw = self.data.get(key, "0")
        current = int(raw.decode() if isinstance(raw, bytes) else raw)
        updated = current + delta
        self.data[key] = str(updated)
        return updated


class FakeConnection:
    """Minimal RabbitMQ connection stub exposing `is_closed`."""

    def __init__(self, *, is_closed: bool = False) -> None:
        self.is_closed = is_closed


@pytest.fixture(autouse=True)
def _restore_main_state():
    snapshot = dict(main._state)
    try:
        yield
    finally:
        main._state.clear()
        main._state.update(snapshot)


client = TestClient(main.app)


def test_healthz_and_metrics() -> None:
    health = client.get("/healthz")
    assert health.status_code == 200
    assert health.json() == {"status": "ok"}

    prom = client.get("/metrics")
    assert prom.status_code == 200
    assert "text/plain" in prom.headers["content-type"]
    assert "ai_degradation_mode" in prom.text


def test_readyz_states() -> None:
    main._state["redis"] = None
    main._state["connection"] = None
    main._state["runtime"] = None
    not_started = client.get("/readyz")
    assert not_started.status_code == 503

    redis = FakeAdminRedis()
    main._state["redis"] = redis
    main._state["connection"] = FakeConnection(is_closed=True)
    main._state["runtime"] = object()
    closed_mq = client.get("/readyz")
    assert closed_mq.status_code == 503

    main._state["redis"] = FakeAdminRedis(fail_ping=True)
    main._state["connection"] = FakeConnection(is_closed=False)
    broken_redis = client.get("/readyz")
    assert broken_redis.status_code == 503

    main._state["redis"] = FakeAdminRedis()
    ready = client.get("/readyz")
    assert ready.status_code == 200
    assert ready.json() == {"status": "ready"}


def test_admin_mode_override_auto_and_invalid() -> None:
    redis = FakeAdminRedis()
    main._state["redis"] = redis
    main._state["signal_cache"] = SignalCache(SignalReader(redis))

    res_saving = client.post("/admin/mode/saving")
    assert res_saving.status_code == 200
    assert res_saving.json() == {"manual_override": "SAVING"}
    assert redis.data[KEY_MANUAL_OVERRIDE] == "SAVING"

    mode_saving = client.get("/admin/mode").json()
    assert mode_saving["mode"] == "SAVING"
    assert mode_saving["manual_override"] == "SAVING"
    assert mode_saving["policy"]["max_output_tokens"] == 192

    res_off = client.post("/admin/mode/OFF")
    assert res_off.status_code == 200
    assert res_off.json() == {"manual_override": "OFF"}
    mode_off = client.get("/admin/mode").json()
    assert mode_off["mode"] == "OFF"
    assert mode_off["policy"]["call_llm"] is False

    res_auto = client.post("/admin/mode/AUTO")
    assert res_auto.status_code == 200
    assert res_auto.json() == {"manual_override": "AUTO"}
    assert KEY_MANUAL_OVERRIDE not in redis.data
    mode_auto = client.get("/admin/mode").json()
    assert mode_auto["mode"] == "NORMAL"
    assert mode_auto["manual_override"] is None

    res_invalid = client.post("/admin/mode/TURBO")
    assert res_invalid.status_code == 400
    assert "nac khong hop le" in res_invalid.json()["detail"]


def test_admin_mode_redis_write_error_still_updates_memory() -> None:
    main._state["redis"] = FakeAdminRedis(fail_write=True)
    main._state.pop("signal_cache", None)

    res_faq = client.post("/admin/mode/FAQ_ONLY")
    assert res_faq.status_code == 200
    assert res_faq.json() == {"manual_override": "FAQ_ONLY"}
    assert client.get("/admin/mode").json()["mode"] == "FAQ_ONLY"

    res_auto = client.post("/admin/mode/AUTO")
    assert res_auto.status_code == 200
    assert res_auto.json() == {"manual_override": "AUTO"}
    assert client.get("/admin/mode").json()["mode"] == "NORMAL"


def test_admin_budget_503_without_redis() -> None:
    main._state["budget"] = None
    main._state["redis"] = None

    assert client.get("/admin/budget/ev-1").status_code == 503
    assert client.put("/admin/budget/ev-1", json={"limit_tokens": 1000}).status_code == 503


def test_admin_budget_get_put_and_validation() -> None:
    main._state["budget"] = None
    main._state["redis"] = FakeAdminRedis()

    res_get = client.get("/admin/budget/ev-42")
    assert res_get.status_code == 200
    body_get = res_get.json()
    assert body_get["event_id"] == "ev-42"
    assert body_get["used_tokens"] == 0
    assert body_get["state"] == "NORMAL"

    res_put = client.put("/admin/budget/ev-42", json={"limit_tokens": 5000})
    assert res_put.status_code == 200
    body_put = res_put.json()
    assert body_put["event_id"] == "ev-42"
    assert body_put["limit_tokens"] == 5000
    assert body_put["used_tokens"] == 0
    assert body_put["state"] == "NORMAL"

    assert client.put("/admin/budget/ev-42", json={"limit_tokens": 0}).status_code == 422
    assert client.put("/admin/budget/ev-42", json={"limit_tokens": -10}).status_code == 422


def test_admin_budget_uses_injected_tracker_with_usage() -> None:
    redis = FakeAdminRedis()
    redis.data[_key_used("ev-99")] = "850"
    main._state["redis"] = redis
    main._state["budget"] = EventTokenBudget(redis, default_limit=1000)

    res = client.get("/admin/budget/ev-99")
    assert res.status_code == 200
    assert res.json() == {
        "event_id": "ev-99",
        "used_tokens": 850,
        "limit_tokens": 1000,
        "ratio": 0.85,
        "alert_80": True,
        "exhausted_100": False,
        "state": "WARNING_80",
    }
