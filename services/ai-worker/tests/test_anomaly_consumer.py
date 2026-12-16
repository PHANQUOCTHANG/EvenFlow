"""Unit test cho anomaly clustering & consumer (EVF-90 / EV-167, BR-B2)."""

from __future__ import annotations

import json
from dataclasses import dataclass

import pytest

from app.consumers.anomaly import AnomalyConsumer, ProposedRule, make_handler
from app.gemini.client import GeminiClient, RateLimited
from app.mq.protocol import MAX_ATTEMPTS, PermanentError
from app.mq.runtime import Delivery
from app.pipeline.anomaly_cluster import summarize_clusters


@dataclass
class _GenResp:
    text: str
    model: str = "gemini-2.5-flash"


def _bot_events(count: int = 8) -> list[dict]:
    return [
        {
            "ua_family": "python-httpx",
            "subnet_bucket": "198.51.100.0/24",
            "interval_ms": 45.0,
            "status_code": 429 if i % 2 == 0 else 200,
            "rate_limited": i % 2 == 0,
            "fingerprint": f"secret-fp-{i}",
            "user_id": f"pii-user-{i}",
            "ip": f"198.51.100.{i + 10}",
            "raw_log": f"GET /join raw-secret-cookie-{i}",
        }
        for i in range(count)
    ]


def _human_events(count: int = 8) -> list[dict]:
    return [
        {
            "ua_family": "Chrome",
            "subnet_bucket": "203.0.113.0/24",
            "interval_ms": 900.0 + (i * 650.0),
            "status_code": 200,
            "rate_limited": False,
            "fingerprint": f"human-fp-{i}",
        }
        for i in range(count)
    ]


def test_summarize_clusters_groups_bots_and_drops_pii() -> None:
    clusters = summarize_clusters(_bot_events(10) + _human_events(10))
    assert len(clusters) == 1
    c = clusters[0]
    assert c.ua_family == "python-httpx"
    assert c.sample_count == 10
    assert c.unique_fingerprints == 10
    assert c.anomaly_score >= 0.7

    # AC-1: Tuyet doi khong giu log tho hay PII trong dac trung cum.
    dumped = json.dumps(c.to_llm_dict())
    for forbidden in ("pii-user-", "198.51.100.", "raw-secret-cookie", "secret-fp-"):
        assert forbidden not in dumped


@pytest.mark.asyncio
async def test_anomaly_consumer_never_sends_raw_logs_and_forces_pending_approval() -> None:
    captured_prompts: list[str] = []
    saved: list[ProposedRule] = []

    class FakeGemini:
        _mock = False

        async def generate(self, prompt: str, *, max_output_tokens: int) -> _GenResp:
            captured_prompts.append(prompt)
            # Co tinh tra status=ACTIVE, enabled=True de kiem consumer co ep ve PENDING_APPROVAL khong.
            return _GenResp(
                text=json.dumps({
                    "rule_name": "block_httpx_burst",
                    "condition_expr": "ua_family == 'python-httpx' and burst_ratio >= 0.8",
                    "recommended_action": "CHALLENGE",
                    "threshold": 0.85,
                    "confidence": 0.92,
                    "status": "ACTIVE",
                    "enabled": True,
                    "rationale": "Cum co tan suat request deu bat thuong.",
                })
            )

    consumer = AnomalyConsumer(FakeGemini(), save_fn=saved.append)  # type: ignore[arg-type]
    body = json.dumps({
        "job_id": "job-1",
        "event_id": "ev-anomaly-1",
        "window_seconds": 30,
        "events": _bot_events(8),
    }).encode()

    proposals = await consumer.handle_message(body)
    assert len(proposals) == 1
    assert len(captured_prompts) == 1
    prompt = captured_prompts[0]
    # AC-1: Khong day log tho hay PII vao LLM.
    for forbidden in ("pii-user-", "198.51.100.10", "raw-secret-cookie", "secret-fp-"):
        assert forbidden not in prompt

    # AC-2 (BR-B2): Rule de xuat phai o trang thai cho duyet va bi tat.
    prop = proposals[0]
    assert prop.status == "PENDING_APPROVAL"
    assert prop.enabled is False
    assert prop.recommended_action == "CHALLENGE"
    assert len(saved) == 1 and saved[0].proposal_id == prop.proposal_id


@pytest.mark.asyncio
async def test_anomaly_consumer_mock_mode_and_permanent_error_on_bad_json() -> None:
    saved: list[ProposedRule] = []
    gemini = GeminiClient(api_key="", mock=True)
    consumer = AnomalyConsumer(gemini, save_fn=saved.append)
    handler = make_handler(consumer)

    valid_body = json.dumps({
        "job_id": "job-2",
        "event_id": "ev-mock",
        "events": _bot_events(6),
    }).encode()
    await handler(Delivery(body=valid_body, headers={}, message_id="m1", routing_key="ai.anomaly.q", attempt=1))
    assert len(saved) == 1
    assert saved[0].status == "PENDING_APPROVAL"
    assert saved[0].enabled is False

    bad_delivery = Delivery(body=b"{not-json", headers={}, message_id="m2", routing_key="ai.anomaly.q", attempt=1)
    with pytest.raises(PermanentError):
        await handler(bad_delivery)


@pytest.mark.asyncio
async def test_anomaly_consumer_persists_to_redis_with_7day_ttl() -> None:
    class FakeRedis:
        def __init__(self) -> None:
            self.hset_calls: list[tuple[str, str, str]] = []
            self.expire_calls: list[tuple[str, int]] = []

        async def hset(self, key: str, field: str, value: str) -> int:
            self.hset_calls.append((key, field, value))
            return 1

        async def expire(self, key: str, ttl: int) -> bool:
            self.expire_calls.append((key, ttl))
            return True

    redis = FakeRedis()
    gemini = GeminiClient(api_key="", mock=True)
    consumer = AnomalyConsumer(gemini, redis=redis)
    body = json.dumps({
        "job_id": "job-redis",
        "event_id": "ev-redis-1",
        "events": _bot_events(6),
    }).encode()

    proposals = await consumer.handle_message(body)
    assert len(proposals) == 1
    assert len(redis.hset_calls) == 1
    key, field, raw_json = redis.hset_calls[0]
    assert key == "ai:anomaly:proposals:ev-redis-1"
    assert field == proposals[0].proposal_id
    stored = json.loads(raw_json)
    assert stored["status"] == "PENDING_APPROVAL"
    assert stored["enabled"] is False
    assert redis.expire_calls == [("ai:anomaly:proposals:ev-redis-1", 7 * 24 * 3600)]


@pytest.mark.asyncio
async def test_anomaly_consumer_strips_json_fence_sanitizes_action_and_clamps_bounds() -> None:
    class FencedGemini:
        _mock = False

        async def generate(self, prompt: str, *, max_output_tokens: int) -> _GenResp:
            fenced = (
                "```json\n"
                + json.dumps({
                    "rule_name": "bad_action_rule",
                    "condition_expr": "burst_ratio > 0.9",
                    "recommended_action": "DROP_ALL",
                    "threshold": 1.8,
                    "confidence": -0.2,
                    "status": "ACTIVE",
                    "enabled": True,
                    "rationale": "Fenced output test.",
                })
                + "\n```"
            )
            return _GenResp(text=fenced)

    consumer = AnomalyConsumer(FencedGemini(), save_fn=lambda _p: None)  # type: ignore[arg-type]
    body = json.dumps({
        "job_id": "job-fence",
        "event_id": "ev-fence",
        "events": _bot_events(6),
    }).encode()

    props = await consumer.handle_message(body)
    assert len(props) == 1
    assert props[0].recommended_action == "CHALLENGE"
    assert props[0].threshold == 1.0
    assert props[0].confidence == 0.0
    assert props[0].status == "PENDING_APPROVAL"
    assert props[0].enabled is False


@pytest.mark.asyncio
async def test_anomaly_consumer_rate_limit_retries_then_falls_back_on_final_attempt() -> None:
    saved: list[ProposedRule] = []

    class LimitedGemini:
        _mock = False

        async def generate(self, prompt: str, *, max_output_tokens: int) -> _GenResp:
            raise RateLimited("429")

    consumer = AnomalyConsumer(LimitedGemini(), save_fn=saved.append)  # type: ignore[arg-type]
    fn = make_handler(consumer)
    raw = json.dumps({
        "job_id": "job-429",
        "event_id": "ev-429",
        "events": _bot_events(6),
    }).encode()

    with pytest.raises(RateLimited):
        await fn(Delivery(body=raw, headers={}, message_id="m1", routing_key="anomaly", attempt=1))
    assert saved == []

    await fn(
        Delivery(
            body=raw,
            headers={},
            message_id="m2",
            routing_key="anomaly",
            attempt=MAX_ATTEMPTS,
        )
    )
    assert len(saved) == 1
    assert saved[0].model == "statistical-fallback"
    assert saved[0].status == "PENDING_APPROVAL"
    assert saved[0].enabled is False


@pytest.mark.asyncio
async def test_anomaly_consumer_parse_validation_errors() -> None:
    consumer = AnomalyConsumer(GeminiClient(mock=True))
    fn = make_handler(consumer)

    bad_payloads = [
        b"[]",
        json.dumps({"event_id": "", "events": []}).encode(),
        json.dumps({"event_id": "ev-1", "events": "not-a-list"}).encode(),
    ]
    for body in bad_payloads:
        with pytest.raises(PermanentError):
            await fn(Delivery(body=body, headers={}, message_id="m", routing_key="anomaly", attempt=1))
