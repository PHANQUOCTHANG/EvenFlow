"""Unit tests cho ReportConsumer 6 phan (EV-168)."""

from __future__ import annotations

import json
from types import SimpleNamespace

import httpx
import pytest

from app.consumers.report import (
    REQUIRED_SECTIONS,
    ReportConsumer,
    make_handler,
    render_fallback_markdown,
)
from app.gemini.client import GeminiClient, RateLimited
from app.gemini.limiter import Permit
from app.mq.protocol import MAX_ATTEMPTS, PermanentError
from app.mq.runtime import Delivery


def _sample_metrics(event_id: str = "11111111-1111-4111-8111-111111111111") -> dict:
    return {
        "event_id": event_id,
        "title": "EvenFlow Live Concert",
        "venue": "My Dinh Stadium",
        "status": "CLOSED",
        "sale_start_at": "2026-12-08T10:00:00Z",
        "computed_at": "2026-12-08T12:00:00Z",
        "commerce": {
            "gross_revenue_cents": 450_000_000,
            "currency": "VND",
            "paid_orders": 150,
            "total_tickets_quota": 300,
            "tickets_sold": 300,
            "overall_fill_rate_percent": 100.0,
            "average_order_value_cents": 3_000_000,
            "sell_out_seconds": 360,
            "tiers": [
                {
                    "name": "VIP",
                    "price_cents": 2_000_000,
                    "currency": "VND",
                    "quota": 150,
                    "sold": 150,
                    "fill_rate_percent": 100.0,
                    "revenue_cents": 300_000_000,
                }
            ],
        },
        "funnel": {
            "lobby_count": 2000,
            "admitted_count": 1000,
            "hold_created_count": 400,
            "paid_orders_count": 150,
            "tickets_issued": 300,
            "admit_rate_percent": 50.0,
            "hold_rate_percent": 40.0,
            "pay_rate_percent": 37.5,
            "biggest_drop_stage": "hold_to_paid",
            "biggest_drop_rate_percent": 62.5,
        },
        "technical": {
            "has_telemetry": False,
            "load_shedding_count": 0,
            "incident_count": 0,
        },
        "fraud": {
            "total_evaluated": 500,
            "allowed_count": 440,
            "challenged_count": 30,
            "slow_lane_count": 10,
            "blocked_count": 20,
            "blocked_queue_sessions": 18,
            "top_fired_rules": [{"rule": "R2_RATE_BURST", "hits": 15}],
        },
        "experience": {
            "has_chat_telemetry": False,
            "total_questions": 0,
            "token_used": 0,
        },
    }


def test_render_fallback_markdown_du_6_phan_va_so_sql() -> None:
    md = render_fallback_markdown(_sample_metrics())
    for sec in REQUIRED_SECTIONS:
        assert sec in md
    assert "450,000,000 VND" in md
    assert "hold_to_paid" in md
    assert "R2_RATE_BURST" in md
    assert "Chua co du lieu telemetry" in md


def test_parse_report_job_validation() -> None:
    job = ReportConsumer.parse(json.dumps({"job_id": "j1", "event_id": "e1"}).encode())
    assert job.event_id == "e1"

    with pytest.raises(PermanentError):
        ReportConsumer.parse(json.dumps({"job_id": "j1"}).encode())


async def test_report_consumer_llm_6_sections_enriches_redis_and_posts() -> None:
    posted: list[dict] = []
    event_id = "11111111-1111-4111-8111-111111111111"

    def handler(req: httpx.Request) -> httpx.Response:
        if req.method == "GET" and req.url.path == f"/internal/v1/events/{event_id}/report-metrics":
            return httpx.Response(200, json=_sample_metrics(event_id))
        if req.method == "POST" and req.url.path == f"/internal/v1/events/{event_id}/sale-reports":
            posted.append(json.loads(req.content))
            return httpx.Response(201, json={"id": "rep-1"})
        return httpx.Response(404)

    fake_llm_md = (
        "## 1. Thuong mai: Doanh thu 450,000,000 VND.\n"
        "## 2. Pheu: Diem roi hold_to_paid.\n"
        "## 3. Ky thuat: Chua co du lieu.\n"
        "## 4. Gian lan: R2_RATE_BURST (15).\n"
        "## 5. Trai nghiem: 12,500 tokens.\n"
        "## 6. Khuyen nghi: Toi uu thanh toan."
    )

    class FakeModels:
        async def generate_content(self, *, model, contents, config):
            # Bao dam title su kien duoc boc trong <du_lieu> chong injection
            assert '<du_lieu nguon="ten_su_kien">' in contents
            assert '<du_lieu nguon="so_lieu_sql">' in contents
            return SimpleNamespace(text=fake_llm_md, usage_metadata=SimpleNamespace(total_token_count=320))

    class FakeRedis:
        async def get(self, key: str):
            assert key == f"ai:budget:{{{event_id}}}:used"
            return b"12500"

    class AllowLimiter:
        async def acquire(self, est: int) -> Permit:
            return Permit(True, 0, est)

        async def refund(self, reserved: int, actual: int) -> None:
            pass

    gemini = GeminiClient(api_key="k", model="gemini-2.0-flash", mock=False, sdk=SimpleNamespace(aio=SimpleNamespace(models=FakeModels())))
    consumer = ReportConsumer(
        gemini,
        "http://event-svc:8084",
        client=httpx.AsyncClient(transport=httpx.MockTransport(handler)),
        redis=FakeRedis(),
        limiter=AllowLimiter(),
    )

    res = await consumer.handle_message(json.dumps({"job_id": "j1", "event_id": event_id}).encode())
    assert res.model == "gemini-2.0-flash"
    assert res.metrics["experience"]["token_used"] == 12500
    assert len(posted) == 1
    assert "## 6. Khuyen nghi" in posted[0]["narrative"]


async def test_report_consumer_retry_and_final_fallback_on_429() -> None:
    posted: list[dict] = []
    event_id = "22222222-2222-4222-8222-222222222222"

    def handler(req: httpx.Request) -> httpx.Response:
        if req.method == "GET":
            return httpx.Response(200, json=_sample_metrics(event_id))
        posted.append(json.loads(req.content))
        return httpx.Response(201, json={"id": "rep-2"})

    class Always429Models:
        async def generate_content(self, *, model, contents, config):
            raise RateLimited("429")

    gemini = GeminiClient(api_key="k", model="gemini-test", mock=False, sdk=SimpleNamespace(aio=SimpleNamespace(models=Always429Models())))
    consumer = ReportConsumer(
        gemini,
        "http://event-svc:8084",
        client=httpx.AsyncClient(transport=httpx.MockTransport(handler)),
    )
    fn = make_handler(consumer)
    raw = json.dumps({"job_id": "j2", "event_id": event_id}).encode()

    # Lan thu 1 -> Retry qua ai.report.retry
    with pytest.raises(RateLimited):
        await fn(Delivery(body=raw, headers={}, message_id="m", routing_key="report", attempt=1))
    assert posted == []

    # Lan cuoi -> fallback SQL template van luu bao cao du 6 phan
    await fn(Delivery(body=raw, headers={}, message_id="m", routing_key="report", attempt=MAX_ATTEMPTS))
    assert len(posted) == 1
    assert posted[0]["model"] == "sql-fallback"
    for sec in REQUIRED_SECTIONS:
        assert sec in posted[0]["narrative"]


async def test_report_consumer_missing_event_is_permanent_error() -> None:
    def handler(req: httpx.Request) -> httpx.Response:
        return httpx.Response(404, json={"detail": "not found"})

    consumer = ReportConsumer(
        GeminiClient(mock=True),
        "http://event-svc:8084",
        client=httpx.AsyncClient(transport=httpx.MockTransport(handler)),
    )
    fn = make_handler(consumer)
    raw = json.dumps({"job_id": "j3", "event_id": "missing"}).encode()

    with pytest.raises(PermanentError):
        await fn(Delivery(body=raw, headers={}, message_id="m", routing_key="report", attempt=1))


async def test_report_consumer_falls_back_when_llm_missing_sections() -> None:
    saved: list = []
    event_id = "33333333-3333-4333-8333-333333333333"

    def handler(req: httpx.Request) -> httpx.Response:
        return httpx.Response(200, json=_sample_metrics(event_id))

    class ShortModels:
        async def generate_content(self, *, model, contents, config):
            return SimpleNamespace(
                text="## 1. Thuong mai\nChi co 2 muc.\n## 2. Pheu",
                usage_metadata=SimpleNamespace(total_token_count=40),
            )

    gemini = GeminiClient(
        api_key="k",
        model="gemini-test",
        mock=False,
        sdk=SimpleNamespace(aio=SimpleNamespace(models=ShortModels())),
    )
    consumer = ReportConsumer(
        gemini,
        "http://event-svc:8084",
        client=httpx.AsyncClient(transport=httpx.MockTransport(handler)),
        save_fn=saved.append,
    )

    res = await consumer.generate_report(event_id)
    assert res.model == "gemini-test+sql-template"
    for sec in REQUIRED_SECTIONS:
        assert sec in res.narrative
    assert len(saved) == 1


async def test_report_consumer_falls_back_when_llm_leaks_untrusted_tag() -> None:
    event_id = "44444444-4444-4444-8444-444444444444"

    def handler(req: httpx.Request) -> httpx.Response:
        return httpx.Response(200, json=_sample_metrics(event_id))

    leaked = "\n".join([f"## {i}. Muc {i}" for i in range(1, 7)]) + '\n<du_lieu nguon="leak">'

    class LeakModels:
        async def generate_content(self, *, model, contents, config):
            return SimpleNamespace(text=leaked, usage_metadata=SimpleNamespace(total_token_count=90))

    gemini = GeminiClient(
        api_key="k",
        model="gemini-test",
        mock=False,
        sdk=SimpleNamespace(aio=SimpleNamespace(models=LeakModels())),
    )
    consumer = ReportConsumer(
        gemini,
        "http://event-svc:8084",
        client=httpx.AsyncClient(transport=httpx.MockTransport(handler)),
        save_fn=lambda _r: None,
    )

    res = await consumer.generate_report(event_id)
    assert res.model == "gemini-test+sql-template"
    assert "<du_lieu" not in res.narrative
    for sec in REQUIRED_SECTIONS:
        assert sec in res.narrative


async def test_report_consumer_deliver_4xx_permanent_and_5xx_retryable() -> None:
    event_id = "55555555-5555-4555-8555-555555555555"

    def make_transport(save_status: int):
        def handler(req: httpx.Request) -> httpx.Response:
            if req.method == "GET":
                return httpx.Response(200, json=_sample_metrics(event_id))
            return httpx.Response(save_status, json={"detail": "error"})

        return httpx.MockTransport(handler)

    c422 = ReportConsumer(
        GeminiClient(mock=True),
        "http://event-svc:8084",
        client=httpx.AsyncClient(transport=make_transport(422)),
    )
    with pytest.raises(PermanentError):
        await c422.generate_report(event_id)

    c503 = ReportConsumer(
        GeminiClient(mock=True),
        "http://event-svc:8084",
        client=httpx.AsyncClient(transport=make_transport(503)),
    )
    with pytest.raises(httpx.HTTPStatusError):
        await c503.generate_report(event_id)


async def test_report_handler_invalid_json_payload_is_permanent_error() -> None:
    consumer = ReportConsumer(GeminiClient(mock=True), "http://event-svc:8084")
    fn = make_handler(consumer)

    for bad_body in (b"{bad-json", b"[]", b"\xff\xfe"):
        with pytest.raises(PermanentError):
            await fn(Delivery(body=bad_body, headers={}, message_id="m", routing_key="report", attempt=1))
