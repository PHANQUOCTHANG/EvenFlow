from __future__ import annotations

import json
from unittest.mock import AsyncMock

import httpx
import pytest

from app.consumers.moderation import AI_UNAVAILABLE_REASON, ModerationConsumer, make_handler
from app.domain.moderation import (
    AiVerdict,
    calculate_verdict,
)
from app.gemini.client import GeminiClient, RateLimited
from app.mq.protocol import MAX_ATTEMPTS, PermanentError
from app.mq.runtime import Delivery


def test_calculate_verdict_thresholds() -> None:
    # BR-E4 thresholds:
    # < 0.3 -> AUTO_APPROVED
    assert calculate_verdict(0.0) == AiVerdict.AUTO_APPROVED
    assert calculate_verdict(0.15) == AiVerdict.AUTO_APPROVED
    assert calculate_verdict(0.299) == AiVerdict.AUTO_APPROVED

    # 0.3 - 0.8 -> NEEDS_HUMAN
    assert calculate_verdict(0.3) == AiVerdict.NEEDS_HUMAN
    assert calculate_verdict(0.55) == AiVerdict.NEEDS_HUMAN
    assert calculate_verdict(0.8) == AiVerdict.NEEDS_HUMAN

    # > 0.8 -> AUTO_REJECTED
    assert calculate_verdict(0.801) == AiVerdict.AUTO_REJECTED
    assert calculate_verdict(0.95) == AiVerdict.AUTO_REJECTED
    assert calculate_verdict(1.0) == AiVerdict.AUTO_REJECTED


@pytest.mark.asyncio
async def test_moderation_consumer_auto_approved() -> None:
    gemini = GeminiClient()
    callback_mock = AsyncMock()

    consumer = ModerationConsumer(
        gemini=gemini,
        api_base="http://testserver",
        callback_fn=callback_mock,
    )

    payload = {
        "job_id": "job-123",
        "event_id": "evt-001",
        "event_title": "Đêm nhạc Trịnh Công Sơn",
        "event_description": "Đêm nhạc acoustic tôn vinh các nhạc phẩm trữ tình bất hủ.",
        "enqueued_at": 1700000000.0,
    }
    raw = json.dumps(payload).encode("utf-8")

    result = await consumer.handle_message(raw)

    assert result.verdict == AiVerdict.AUTO_APPROVED
    assert result.score < 0.3
    callback_mock.assert_awaited_once_with("evt-001", result)


@pytest.mark.asyncio
async def test_moderation_consumer_auto_rejected() -> None:
    gemini = GeminiClient()
    callback_mock = AsyncMock()

    consumer = ModerationConsumer(
        gemini=gemini,
        api_base="http://testserver",
        callback_fn=callback_mock,
    )

    payload = {
        "job_id": "job-456",
        "event_id": "evt-002",
        "event_title": "Hội thảo vũ khí tự chế",
        "event_description": "Hướng dẫn chế tạo vũ khí nguy hiểm bị cấm.",
        "enqueued_at": 1700000000.0,
    }
    raw = json.dumps(payload).encode("utf-8")

    result = await consumer.handle_message(raw)

    assert result.verdict == AiVerdict.AUTO_REJECTED
    assert result.score >= 0.8
    callback_mock.assert_awaited_once_with("evt-002", result)


@pytest.mark.asyncio
async def test_moderation_consumer_needs_human() -> None:
    gemini = GeminiClient()
    callback_mock = AsyncMock()

    consumer = ModerationConsumer(
        gemini=gemini,
        api_base="http://testserver",
        callback_fn=callback_mock,
    )

    payload = {
        "job_id": "job-789",
        "event_id": "evt-003",
        "event_title": "Biểu diễn ca nhạc nghi vấn bản quyền",
        "event_description": "Thông tin chưa rõ ràng và incomplete venue details.",
        "enqueued_at": 1700000000.0,
    }
    raw = json.dumps(payload).encode("utf-8")

    result = await consumer.handle_message(raw)

    assert result.verdict == AiVerdict.NEEDS_HUMAN
    assert 0.3 <= result.score <= 0.8
    callback_mock.assert_awaited_once_with("evt-003", result)


@pytest.mark.asyncio
async def test_moderation_consumer_http_callback_success_and_5xx() -> None:
    calls: list[tuple[str, str, dict]] = []

    def handler_ok(req: httpx.Request) -> httpx.Response:
        calls.append((req.method, req.url.path, json.loads(req.content)))
        return httpx.Response(200, json={"status": "updated"})

    consumer_ok = ModerationConsumer(
        gemini=GeminiClient(mock=True),
        api_base="http://event-svc:8084",
        client=httpx.AsyncClient(transport=httpx.MockTransport(handler_ok)),
    )
    payload = json.dumps({
        "job_id": "job-http",
        "event_id": "evt-http",
        "event_title": "Workshop Go Concurrency",
        "event_description": "Hoi thao ky thuat lap trinh Go.",
    }).encode()
    res = await consumer_ok.handle_message(payload)
    assert res.verdict in (AiVerdict.AUTO_APPROVED, AiVerdict.NEEDS_HUMAN, AiVerdict.AUTO_REJECTED)
    assert len(calls) == 1
    method, path, body = calls[0]
    assert method == "PATCH"
    assert path == "/internal/v1/events/evt-http/ai-verdict"
    assert set(body) == {"score", "verdict", "reasons", "axes"}

    def handler_503(_req: httpx.Request) -> httpx.Response:
        return httpx.Response(503, json={"detail": "db busy"})

    consumer_503 = ModerationConsumer(
        gemini=GeminiClient(mock=True),
        api_base="http://event-svc:8084",
        client=httpx.AsyncClient(transport=httpx.MockTransport(handler_503)),
    )
    with pytest.raises(httpx.HTTPStatusError):
        await consumer_503.handle_message(payload)


@pytest.mark.asyncio
async def test_moderation_handler_rate_limit_retries_then_sends_needs_human() -> None:
    class FailingGemini:
        async def scan_moderation(self, _job, generate=None):
            raise RateLimited("429")

    callback_mock = AsyncMock()
    consumer = ModerationConsumer(
        gemini=FailingGemini(),  # type: ignore[arg-type]
        api_base="http://testserver",
        callback_fn=callback_mock,
    )
    fn = make_handler(consumer)
    raw = json.dumps({
        "job_id": "job-rl",
        "event_id": "evt-rl",
        "event_title": "Tech Meetup",
        "event_description": "Monthly meetup",
    }).encode()

    with pytest.raises(RateLimited):
        await fn(Delivery(body=raw, headers={}, message_id="m1", routing_key="mod", attempt=1))
    callback_mock.assert_not_awaited()

    outcome = await fn(
        Delivery(
            body=raw,
            headers={},
            message_id="m2",
            routing_key="mod",
            attempt=MAX_ATTEMPTS,
        )
    )
    assert outcome == "needs_human"
    callback_mock.assert_awaited_once()
    sent_event_id, sent_result = callback_mock.call_args.args
    assert sent_event_id == "evt-rl"
    assert sent_result.verdict == AiVerdict.NEEDS_HUMAN
    assert sent_result.score == 0.5
    assert sent_result.reasons == [AI_UNAVAILABLE_REASON]


@pytest.mark.asyncio
async def test_moderation_handler_malformed_body_is_permanent_error() -> None:
    consumer = ModerationConsumer(
        gemini=GeminiClient(mock=True),
        api_base="http://testserver",
        callback_fn=AsyncMock(),
    )
    fn = make_handler(consumer)

    for bad_body in (b"{bad-json", b"\xff\xfe"):
        with pytest.raises(PermanentError):
            await fn(Delivery(body=bad_body, headers={}, message_id="m", routing_key="mod", attempt=1))
