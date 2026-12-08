"""Unit tests cho auto signal producer (EV-164) va token budget theo su kien (EV-165)."""

from __future__ import annotations

import json
import time

from fastapi.testclient import TestClient
from prometheus_client import REGISTRY

from app import main as app_main
from app.consumers.chat import ChatConsumer
from app.gemini.client import Generation
from app.gemini.guarded import guarded_generate
from app.gemini.limiter import Permit
from app.pipeline import degradation
from app.pipeline.budget import EventTokenBudget
from app.pipeline.degradation import (
    KEY_BUDGET_RATIO,
    KEY_CIRCUIT_OPEN,
    KEY_QUEUE_LAG,
    GeminiCircuitTracker,
    Mode,
    SignalCache,
    SignalReader,
    SignalWriter,
)
from app.pipeline.faq import FaqMatcher


class _MemRedis:
    def __init__(self) -> None:
        self.kv: dict[str, str] = {}

    async def get(self, key: str) -> str | None:
        return self.kv.get(key)

    async def set(self, key: str, value: str, *, nx: bool = False) -> bool:
        if nx and key in self.kv:
            return False
        self.kv[key] = str(value)
        return True

    async def setex(self, key: str, _ttl: int, value: str) -> bool:
        self.kv[key] = str(value)
        return True

    async def incrby(self, key: str, amount: int) -> int:
        val = int(self.kv.get(key, "0")) + amount
        self.kv[key] = str(val)
        return val


class _AllowLimiter:
    async def acquire(self, est: int) -> Permit:
        return Permit(True, 0, est)

    async def refund(self, reserved: int, actual: int) -> None:
        pass


class _EmptyCache:
    async def get(self, event_id: str, question: str) -> str | None:
        return None

    async def put(self, event_id: str, question: str, answer: str) -> None:
        pass

    def key(self, event_id: str, question: str) -> str:
        return f"k:{event_id}"


class _NoFlight:
    async def acquire(self, key: str) -> bool:
        return True

    async def wait(self, key: str, timeout: float) -> str | None:
        return None

    async def publish(self, key: str, answer: str) -> None:
        pass

    async def release(self, key: str) -> None:
        pass


class _TrackingGemini:
    def __init__(self, *, total_tokens: int = 50, fail: bool = False) -> None:
        self.calls = 0
        self._total = total_tokens
        self._fail = fail

    async def build_prompt(self, job, tools) -> str:
        return "prompt"

    async def generate(self, prompt: str, *, max_output_tokens: int) -> Generation:
        self.calls += 1
        if self._fail:
            raise TimeoutError("gemini timeout")
        return Generation(text="Ban nen theo doi trang su kien nhe.", total_tokens=self._total, model="mock")


async def test_signal_writer_and_circuit_tracker_auto_open_close() -> None:
    r = _MemRedis()
    writer = SignalWriter(r)
    tracker = GeminiCircuitTracker(writer, failure_threshold=3)

    await writer.publish_queue_lag(45.5)
    assert r.kv[KEY_QUEUE_LAG] == "45.50"

    # 2 loi dau chua mo circuit
    assert await tracker.record_failure() is False
    assert await tracker.record_failure() is False
    assert KEY_CIRCUIT_OPEN not in r.kv

    # Loi thu 3 mo circuit -> tu dong ghi "1" len Redis
    assert await tracker.record_failure() is True
    assert r.kv[KEY_CIRCUIT_OPEN] == "1"

    # Goi thanh cong dong circuit -> "0"
    await tracker.record_success()
    assert tracker.is_open is False
    assert r.kv[KEY_CIRCUIT_OPEN] == "0"

    # SignalCache refresh cap nhat luon gauge ai_degradation_mode
    cache = SignalCache(SignalReader(r))
    await cache.refresh()
    assert degradation.decide(cache.current) == Mode.SAVING
    assert REGISTRY.get_sample_value("ai_degradation_mode") == 1.0


async def test_guarded_generate_wires_circuit_tracker() -> None:
    r = _MemRedis()
    tracker = GeminiCircuitTracker(SignalWriter(r), failure_threshold=2)
    lim = _AllowLimiter()

    for _ in range(2):
        try:
            await guarded_generate(lim, _TrackingGemini(fail=True), "hi", max_output_tokens=10, circuit_tracker=tracker)
        except TimeoutError:
            pass

    assert tracker.is_open is True
    assert r.kv[KEY_CIRCUIT_OPEN] == "1"

    await guarded_generate(lim, _TrackingGemini(fail=False), "hi", max_output_tokens=10, circuit_tracker=tracker)
    assert tracker.is_open is False
    assert r.kv[KEY_CIRCUIT_OPEN] == "0"


async def test_event_token_budget_alerts_80_and_locks_100() -> None:
    r = _MemRedis()
    writer = SignalWriter(r)
    budget = EventTokenBudget(r, default_limit=100, signal_writer=writer)
    await budget.set_limit("evt-rock", 100)

    before_80 = REGISTRY.get_sample_value("ai_budget_alerts_total", {"threshold": "80%"}) or 0.0
    before_100 = REGISTRY.get_sample_value("ai_budget_alerts_total", {"threshold": "100%"}) or 0.0

    st1 = await budget.record_usage("evt-rock", 50)
    assert st1.state == "NORMAL"
    assert st1.newly_alerted_80 is False

    # Cham 80% -> ban alert 80% dung mot lan
    st2 = await budget.record_usage("evt-rock", 30)
    assert st2.state == "WARNING_80"
    assert st2.alert_80 is True
    assert st2.newly_alerted_80 is True
    assert REGISTRY.get_sample_value("ai_budget_alerts_total", {"threshold": "80%"}) == before_80 + 1
    assert float(r.kv[KEY_BUDGET_RATIO]) >= 0.80

    # Tang tiep 85% -> khong spam lai alert 80%
    st3 = await budget.record_usage("evt-rock", 5)
    assert st3.newly_alerted_80 is False
    assert REGISTRY.get_sample_value("ai_budget_alerts_total", {"threshold": "80%"}) == before_80 + 1

    # Cham 100% -> khoa FAQ_ONLY va ban alert 100%
    st4 = await budget.record_usage("evt-rock", 20)
    assert st4.state == "EXHAUSTED_100"
    assert st4.exhausted_100 is True
    assert st4.newly_exhausted_100 is True
    assert REGISTRY.get_sample_value("ai_budget_alerts_total", {"threshold": "100%"}) == before_100 + 1


async def test_chat_consumer_locks_llm_when_event_budget_exhausted() -> None:
    r = _MemRedis()
    budget = EventTokenBudget(r, default_limit=100)
    await budget.set_limit("evt-budget", 100)

    emitted: list[dict] = []
    gemini = _TrackingGemini(total_tokens=100)

    async def publish(_job_id: str, data: dict) -> None:
        emitted.append(data)

    consumer = ChatConsumer(
        limiter=_AllowLimiter(),
        cache=_EmptyCache(),
        faq=FaqMatcher(),
        flight=_NoFlight(),
        gemini=gemini,
        tools=None,
        signals=lambda: degradation.Signals(0.0, 0.0, False),
        publish_result=publish,
        budget=budget,
    )

    job1 = {
        "job_id": "b-1",
        "event_id": "evt-budget",
        "identity_id": "u-1",
        "question": "Su kien co cho gui xe o to khong?",
        "queue_token": "t-1",
        "enqueued_at": time.time(),
    }
    await consumer.handle(json.dumps(job1).encode())
    assert gemini.calls == 1
    assert emitted[0]["mode"] == "NORMAL"

    # Lan sau, ngan sach da cham 100% -> tu dong chuyen FAQ_ONLY, KHONG goi Gemini nua.
    job2 = dict(job1, job_id="b-2")
    await consumer.handle(json.dumps(job2).encode())
    assert gemini.calls == 1
    assert emitted[1]["mode"] == "FAQ_ONLY"
    assert emitted[1]["source"] == "degraded"


def test_admin_budget_endpoints(monkeypatch) -> None:
    r = _MemRedis()
    tracker = EventTokenBudget(r, default_limit=5000)
    monkeypatch.setitem(app_main._state, "budget", tracker)
    client = TestClient(app_main.app)

    res_put = client.put("/admin/budget/evt-99", json={"limit_tokens": 2500})
    assert res_put.status_code == 200
    assert res_put.json()["limit_tokens"] == 2500

    res_get = client.get("/admin/budget/evt-99")
    assert res_get.status_code == 200
    assert res_get.json()["state"] == "NORMAL"
