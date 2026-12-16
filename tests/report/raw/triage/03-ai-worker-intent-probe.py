"""Probe: same inputs as the 3 failing tests, but Delivery built with attempt=1.
Run from services/ai-worker: .venv/Scripts/python.exe ../../tests/report/raw/triage/03-ai-worker-intent-probe.py"""
import asyncio, json, sys
from unittest.mock import AsyncMock
sys.path.insert(0, ".")
from app.consumers.anomaly import AnomalyConsumer, make_handler as mk_anom
from app.consumers.moderation import ModerationConsumer, make_handler as mk_mod
from app.consumers.report import ReportConsumer, make_handler as mk_rep
from app.gemini.client import GeminiClient
from app.mq.protocol import PermanentError
from app.mq.runtime import Delivery

async def check(name, fn, bodies, rk):
    for b in bodies:
        try:
            await fn(Delivery(body=b, headers={}, message_id="m", routing_key=rk, attempt=1))
            print(f"{name} {b[:30]!r}: NO ERROR (unexpected)")
        except PermanentError as e:
            print(f"{name} {b[:30]!r}: PermanentError OK ({e})")

async def main():
    await check("anomaly", mk_anom(AnomalyConsumer(GeminiClient(mock=True))),
                [b"[]", json.dumps({"event_id": "", "events": []}).encode(),
                 json.dumps({"event_id": "ev-1", "events": "not-a-list"}).encode()], "anomaly")
    await check("moderation", mk_mod(ModerationConsumer(gemini=GeminiClient(mock=True), api_base="http://testserver", callback_fn=AsyncMock())),
                [b"{bad-json", b"\xff\xfe"], "mod")
    await check("report", mk_rep(ReportConsumer(GeminiClient(mock=True), "http://event-svc:8084")),
                [b"{bad-json", b"[]", b"\xff\xfe"], "report")

asyncio.run(main())
