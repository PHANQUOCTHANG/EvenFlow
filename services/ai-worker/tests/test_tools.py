"""Unit tests for SystemTools and ToolError (EV-163)."""

from __future__ import annotations

import httpx
import pytest

from app.pipeline.faq import FALLBACK, FaqMatcher
from app.pipeline.tools import SystemTools, ToolError


@pytest.mark.asyncio
async def test_tools_queue_position_success():
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.url.path == "/v1/events/evt-1/queue/status"
        assert request.headers["X-Queue-Token"] == "tok-abc-123"
        return httpx.Response(200, json={"state": "WAITING", "rank": 1500, "eta_seconds": 300})

    transport = httpx.MockTransport(handler)
    client = httpx.AsyncClient(transport=transport)
    tools = SystemTools("http://backend-api", client=client)

    res = await tools.queue_position("evt-1", "tok-abc-123")
    assert res["state"] == "WAITING"
    assert res["rank"] == 1500
    assert res["eta_seconds"] == 300


@pytest.mark.asyncio
async def test_tools_availability_bucket():
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.url.path.endswith("/availability")
        if "few" in str(request.url):
            return httpx.Response(200, json={"bucket": "FEW"})
        return httpx.Response(200, json={})

    transport = httpx.MockTransport(handler)
    client = httpx.AsyncClient(transport=transport)
    tools = SystemTools("http://backend-api", client=client)

    assert await tools.availability_bucket("event-few") == "FEW"
    assert await tools.availability_bucket("event-default") == "MANY"


@pytest.mark.asyncio
async def test_tools_event_config_uses_api_prefix():
    seen_paths: list[str] = []

    def handler(request: httpx.Request) -> httpx.Response:
        seen_paths.append(request.url.path)
        return httpx.Response(200, json={"max_per_identity": 2, "hold_ttl_seconds": 300})

    transport = httpx.MockTransport(handler)
    client = httpx.AsyncClient(transport=transport)
    tools = SystemTools("http://backend-api", client=client)

    cfg = await tools.event_config("evt-test")
    assert seen_paths == ["/api/v1/events/evt-test"]
    assert cfg["max_per_identity"] == 2
    assert cfg["hold_minutes"] == 5


@pytest.mark.asyncio
async def test_tools_event_context_uses_api_prefix():
    seen_paths: list[str] = []

    def handler(request: httpx.Request) -> httpx.Response:
        seen_paths.append(request.url.path)
        return httpx.Response(
            200,
            json={
                "title": "Concert 2026",
                "venue": "My Dinh Stadium",
                "starts_at": "2026-11-01T19:00:00Z",
                "sale_start_at": "2026-10-20T10:00:00Z",
                "description": "Live music concert",
            },
        )

    transport = httpx.MockTransport(handler)
    client = httpx.AsyncClient(transport=transport)
    tools = SystemTools("http://backend-api", client=client)

    ctx = await tools.event_context("evt-test")
    assert seen_paths == ["/api/v1/events/evt-test"]
    assert "title: Concert 2026" in ctx
    assert "venue: My Dinh Stadium" in ctx
    assert "Live music concert" in ctx


@pytest.mark.asyncio
async def test_gather_grounded_context_collects_numbers_without_exact_stock():
    def handler(request: httpx.Request) -> httpx.Response:
        p = request.url.path
        if p == "/api/v1/events/evt-1":
            return httpx.Response(
                200,
                json={
                    "title": "Rock Night 2026",
                    "venue": "My Dinh",
                    "starts_at": "2026-12-20T20:00:00Z",
                    "sale_start_at": "2026-12-10T10:00:00Z",
                    "description": "Giam gia 0",
                    "max_per_identity": 4,
                    "hold_ttl_seconds": 600,
                    "remaining_exact_secret_count": 9999,
                },
            )
        if p == "/v1/events/evt-1/availability":
            return httpx.Response(200, json={"bucket": "FEW", "available": 9999})
        if p == "/v1/events/evt-1/queue/status":
            return httpx.Response(200, json={"state": "WAITING", "rank": 4200, "eta_seconds": 480})
        return httpx.Response(404)

    tools = SystemTools("http://backend-api", client=httpx.AsyncClient(transport=httpx.MockTransport(handler)))
    grounded = await tools.gather_grounded_context("evt-1", "tok-1")

    assert "availability_bucket: FEW" in grounded.summary_text
    assert "9999" not in grounded.summary_text
    assert "9999" not in grounded.grounded_numbers
    assert "4200" in grounded.grounded_numbers
    assert "8" in grounded.grounded_numbers
    assert "4" in grounded.grounded_numbers
    assert "10" in grounded.grounded_numbers


@pytest.mark.asyncio
async def test_tools_http_errors_raise_tool_error():
    def handler(request: httpx.Request) -> httpx.Response:
        if "404" in str(request.url):
            return httpx.Response(404, json={"error": "Not Found"})
        if "500" in str(request.url):
            return httpx.Response(500, json={"error": "Server Error"})
        raise httpx.ConnectTimeout("Connection timed out")

    transport = httpx.MockTransport(handler)
    client = httpx.AsyncClient(transport=transport)
    tools = SystemTools("http://backend-api", client=client)

    with pytest.raises(ToolError, match="404"):
        await tools.queue_position("evt-404", "tok")

    with pytest.raises(ToolError, match="500"):
        await tools.availability_bucket("evt-500")

    with pytest.raises(ToolError, match="Connection timed out"):
        await tools.event_config("evt-timeout")


@pytest.mark.asyncio
async def test_faq_matcher_catches_tool_error():
    def handler(request: httpx.Request) -> httpx.Response:
        return httpx.Response(503, json={"error": "Service Unavailable"})

    transport = httpx.MockTransport(handler)
    client = httpx.AsyncClient(transport=transport)
    tools = SystemTools("http://backend-api", client=client)
    faq = FaqMatcher()

    ans = await faq.match("toi dang o vi tri nao", "evt-1", "tok-1", tools)
    assert ans == FALLBACK

    ans2 = await faq.match("con ve khong", "evt-1", "tok-1", tools)
    assert ans2 == FALLBACK

    ans3 = await faq.match("dien ra o dau", "evt-1", "tok-1", tools)
    assert ans3 == FALLBACK
