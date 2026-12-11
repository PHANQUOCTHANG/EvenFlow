"""ai-worker: FastAPI (health + metric + dieu khien Ops) va 4 consumer RabbitMQ.

Tai sao gop HTTP va consumer vao mot process: Ops can mot cho de bat/tat che do
suy bien giua luc su co, va metric can duoc scrape tu chinh process dang chay
consumer. Tach ra se phai dong bo trang thai giua hai process — phuc tap hon ma
khong duoc gi.

Thu tu khoi dong la co y: Redis -> khai bao topology -> mo 4 pool. Buoc nao hong
thi process chet ngay (fail fast) thay vi chay "nua song nua chet" toi gio mo ban.
"""

from __future__ import annotations

import contextlib
import logging
import re
from collections.abc import AsyncIterator
from datetime import UTC, datetime
from typing import Any

import aio_pika
from fastapi import FastAPI, HTTPException, Request
from prometheus_client import CONTENT_TYPE_LATEST, generate_latest
from pydantic import BaseModel, Field
from redis.asyncio import Redis
from starlette.responses import JSONResponse, Response

from app import logx
from app.api.assistant import AssistantDeps
from app.api.assistant import router as assistant_router
from app.api.quota import AssistantQuota
from app.config import Settings, settings
from app.consumers import anomaly, chat, moderation, report, unsupported
from app.gemini.client import GeminiClient
from app.gemini.limiter import GlobalRateLimiter, LimiterConfig
from app.mq.publisher import JobPublisher
from app.mq.runtime import ConsumerRuntime, Handler, PoolSpec
from app.mq.topology import declare, load_ai_topology
from app.pipeline import budget, degradation
from app.pipeline.faq import FaqMatcher
from app.pipeline.results import RedisResultSink
from app.pipeline.semantic_cache import SemanticCache
from app.pipeline.singleflight import SingleFlight
from app.pipeline.tools import SystemTools

log = logging.getLogger("ai-worker")

_state: dict[str, Any] = {
    "redis": None,
    "limiter": None,
    "manual_override": None,
    "connection": None,
    "runtime": None,
}


def build_specs(
    s: Settings,
    *,
    chat: Handler,
    moderation: Handler,
    anomaly: Handler | None = None,
    report: Handler | None = None,
) -> list[PoolSpec]:
    """Moi hang doi mot pool rieng (BR-A3). Pool co concurrency 0 bi runtime bo qua."""
    return [
        PoolSpec("chat", s.chat_consumers, chat),
        PoolSpec("moderation", s.moderation_consumers, moderation),
        PoolSpec("anomaly", s.anomaly_consumers, anomaly or unsupported.make_handler("anomaly", "EV-167")),
        PoolSpec("report", s.report_consumers, report or unsupported.make_handler("report", "EV-168")),
    ]


@contextlib.asynccontextmanager
async def lifespan(app: FastAPI) -> AsyncIterator[None]:
    logx.configure()
    async with contextlib.AsyncExitStack() as stack:
        redis = Redis.from_url(settings.redis_url)
        stack.push_async_callback(redis.aclose)
        await redis.ping()
        limiter = GlobalRateLimiter(redis, LimiterConfig(rpm=settings.gemini_rpm, tpm=settings.gemini_tpm))
        signal_writer = degradation.SignalWriter(redis)
        circuit_tracker = degradation.GeminiCircuitTracker(signal_writer)
        token_budget = budget.EventTokenBudget(
            redis,
            default_limit=settings.default_event_token_budget,
            signal_writer=signal_writer,
        )
        signal_reader = degradation.SignalReader(redis)
        signal_cache = degradation.SignalCache(signal_reader)
        await signal_cache.refresh(default_override=_state.get("manual_override"))
        signal_cache.start_background_refresh(
            interval_seconds=5.0,
            override_supplier=lambda: _state.get("manual_override"),
        )
        stack.push_async_callback(signal_cache.stop_background_refresh)
        _state.update(
            redis=redis,
            limiter=limiter,
            signal_cache=signal_cache,
            signal_writer=signal_writer,
            circuit_tracker=circuit_tracker,
            budget=token_budget,
        )

        connection = await aio_pika.connect_robust(settings.amqp_url)
        stack.push_async_callback(connection.close)
        async with connection.channel() as ch:
            await declare(ch, load_ai_topology(settings.ai_topology_file))
        _state["connection"] = connection

        gemini = GeminiClient(
            api_key=settings.gemini_api_key,
            model=settings.gemini_model_fast,
            mock=settings.gemini_mock,
            timeout_seconds=settings.gemini_timeout_seconds,
            embed_model=settings.gemini_embed_model,
        )
        tools = SystemTools(settings.internal_api_base)
        mod_consumer = moderation.ModerationConsumer(
            gemini,
            settings.moderation_base,
            limiter=limiter,
            circuit_tracker=circuit_tracker,
        )
        stack.push_async_callback(mod_consumer.aclose)
        report_consumer = report.ReportConsumer(
            gemini,
            settings.moderation_base,
            redis=redis,
            limiter=limiter,
            circuit_tracker=circuit_tracker,
        )
        stack.push_async_callback(report_consumer.aclose)
        anomaly_consumer = anomaly.AnomalyConsumer(
            gemini,
            redis=redis,
            limiter=limiter,
            circuit_tracker=circuit_tracker,
        )
        chat_consumer = chat.ChatConsumer(
            limiter=limiter,
            cache=SemanticCache(redis, gemini),
            faq=FaqMatcher(),
            flight=SingleFlight(redis),
            gemini=gemini,
            tools=tools,
            signals=_signals_now,
            publish_result=RedisResultSink(redis).publish,
            circuit_tracker=circuit_tracker,
            budget=token_budget,
        )

        async def _publish_chat_lag(queue: str, lag_seconds: float) -> None:
            if queue == "ai.chat.q":
                await signal_writer.publish_queue_lag(lag_seconds)

        runtime = ConsumerRuntime(
            connection,
            build_specs(
                settings,
                chat=chat.make_handler(chat_consumer),
                moderation=moderation.make_handler(mod_consumer),
                anomaly=anomaly.make_handler(anomaly_consumer),
                report=report.make_handler(report_consumer),
            ),
            grace_seconds=settings.shutdown_grace_seconds,
            on_queue_lag=_publish_chat_lag,
        )
        # Dang ky stop TRUOC start: pool thu hai mo loi thi worker cua pool dau van duoc don.
        stack.push_async_callback(runtime.stop)
        await runtime.start()
        _state["runtime"] = runtime

        # EV-171: API tro ly phia khach -- chi nhan va xep hang, khong goi Gemini.
        publisher = JobPublisher(connection)
        stack.push_async_callback(publisher.close)
        app.state.assistant = AssistantDeps(
            quota=AssistantQuota(redis),
            publish=publisher.publish,
            redis=redis,
            mode=lambda: degradation.decide(_signals_now()),
        )
        log.info("ai-worker san sang", extra={"gemini_mock": settings.gemini_mock, "pools": runtime.keys})

        try:
            yield
        finally:
            _state.update(
                runtime=None,
                connection=None,
                redis=None,
                limiter=None,
                signal_writer=None,
                circuit_tracker=None,
                budget=None,
            )
            log.info("ai-worker dang tat")


app = FastAPI(title="EventFlow AI Worker", version="0.1.0", lifespan=lifespan)
app.include_router(assistant_router)


@app.get("/healthz")
async def healthz() -> dict[str, str]:
    return {"status": "ok"}


@app.get("/readyz")
async def readyz() -> dict[str, str]:
    redis, connection = _state["redis"], _state["connection"]
    if redis is None or connection is None or _state["runtime"] is None:
        raise HTTPException(status_code=503, detail="chua khoi dong xong")
    if connection.is_closed:
        raise HTTPException(status_code=503, detail="mat ket noi rabbitmq")
    try:
        await redis.ping()
    except Exception as exc:
        raise HTTPException(status_code=503, detail="redis khong san sang") from exc
    return {"status": "ready"}


@app.get("/metrics")
async def metrics() -> Response:
    return Response(generate_latest(), media_type=CONTENT_TYPE_LATEST)


def _mode_view() -> tuple[degradation.Mode, dict[str, Any]]:
    """Mode + tin hieu dung chung cho /admin/mode va /v1/ops/ai/mode, de hai noi khong lech nhau."""
    signals = _signals_now()
    mode = degradation.decide(signals)
    return mode, {
        "mode": str(mode),
        "manual_override": str(_state["manual_override"]) if _state["manual_override"] else None,
        "signals": {
            "chat_queue_lag_seconds": signals.chat_queue_lag_seconds,
            "budget_used_ratio": signals.budget_used_ratio,
            "gemini_circuit_open": signals.gemini_circuit_open,
        },
    }


@app.get("/admin/mode")
async def get_mode() -> dict[str, Any]:
    """Nac suy bien hien tai va cac tin hieu dan toi no."""
    mode, view = _mode_view()
    return {**view, "policy": degradation.policy_for(mode).__dict__}


def _problem(status: int, type_: str, title: str, detail: str) -> JSONResponse:
    return JSONResponse(
        {"type": type_, "title": title, "status": status, "detail": detail},
        status_code=status,
        media_type="application/problem+json",
        headers={"Cache-Control": "no-store"},
    )


_UUID_RE = re.compile(r"[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}")


@app.get("/v1/ops/ai/mode")
async def get_ops_mode(request: Request) -> Response:
    """Ban doc cho war room Ops (contracts 5.1): giong /admin/mode, bo `policy`, kiem tra role.

    Gateway da chan role khac `ops`; kiem lai o day (phong thu hai lop) vi header do gateway tiem vao.
    """
    # Giong authx.PrincipalFromHeaders cua cac service Go (X-9): id phai la UUID, role so khop chinh xac
    # (khong strip).
    if not _UUID_RE.fullmatch(request.headers.get("x-identity-id", "")):
        return _problem(401, "/problems/unauthorized", "Unauthorized", "thieu danh tinh nguoi goi")
    if request.headers.get("x-identity-role", "") != "ops":
        return _problem(403, "/problems/forbidden", "Forbidden", "chi role ops duoc xem che do AI")
    _, view = _mode_view()
    view["generated_at"] = datetime.now(UTC).isoformat()
    return JSONResponse(view, headers={"Cache-Control": "no-store"})


@app.post("/admin/mode/{mode}")
async def set_mode(mode: str) -> dict[str, str]:
    """Ops ghi de nac suy bien giua luc su co.

    Ghi de thang moi tin hieu tu dong: nguoi truc thuong biet nhung dieu metric
    chua kip phan anh. Dat mode = AUTO de tra lai cho he thong tu quyet.
    """
    if mode.upper() == "AUTO":
        _state["manual_override"] = None
        if redis := _state.get("redis"):
            try:
                await redis.delete(degradation.KEY_MANUAL_OVERRIDE)
            except (RuntimeError, ConnectionError, OSError) as exc:
                log.warning("xoa manual_override tren redis that bai: %s", exc)
        if "signal_cache" in _state:
            await _state["signal_cache"].refresh(default_override=None)
        log.warning("Ops tra che do suy bien ve TU DONG")
        return {"manual_override": "AUTO"}

    try:
        chosen = degradation.Mode(mode.upper())
    except ValueError as exc:
        raise HTTPException(
            status_code=400,
            detail=f"nac khong hop le; chon mot trong {[m.value for m in degradation.Mode]} hoac AUTO",
        ) from exc

    _state["manual_override"] = chosen
    if redis := _state.get("redis"):
        try:
            await redis.set(degradation.KEY_MANUAL_OVERRIDE, str(chosen))
        except (RuntimeError, ConnectionError, OSError) as exc:
            log.warning("ghi manual_override len redis that bai: %s", exc)
    if "signal_cache" in _state:
        await _state["signal_cache"].refresh(default_override=chosen)
    log.warning("Ops ghi de nac suy bien thanh %s", chosen)
    return {"manual_override": str(chosen)}


class BudgetConfigBody(BaseModel):
    limit_tokens: int = Field(gt=0)


@app.get("/admin/budget/{event_id}")
async def get_event_budget(event_id: str) -> dict[str, Any]:
    """Xem trang thai ngan sach token theo su kien cho Ops (EV-165)."""
    tracker: budget.EventTokenBudget | None = _state.get("budget")
    if tracker is None:
        if (redis := _state.get("redis")) is None:
            raise HTTPException(status_code=503, detail="chua ket noi redis")
        tracker = budget.EventTokenBudget(redis, default_limit=settings.default_event_token_budget)
    st = await tracker.status(event_id)
    return st.to_dict()


@app.put("/admin/budget/{event_id}")
async def set_event_budget(event_id: str, body: BudgetConfigBody) -> dict[str, Any]:
    """Cau hinh han muc token cho mot su kien cu the (EV-165)."""
    tracker: budget.EventTokenBudget | None = _state.get("budget")
    if tracker is None:
        if (redis := _state.get("redis")) is None:
            raise HTTPException(status_code=503, detail="chua ket noi redis")
        tracker = budget.EventTokenBudget(redis, default_limit=settings.default_event_token_budget)
    await tracker.set_limit(event_id, body.limit_tokens)
    st = await tracker.status(event_id)
    return st.to_dict()


def _signals_now() -> degradation.Signals:
    if "signal_cache" in _state:
        return _state["signal_cache"].get_signals()
    return degradation.Signals(
        chat_queue_lag_seconds=0.0,
        budget_used_ratio=0.0,
        gemini_circuit_open=False,
        manual_override=_state.get("manual_override"),
    )
