"""Vong doi ConsumerRuntime (start/stop/sampler), amqp_forwarder va cac nhanh phu cua process.

Dung connection/channel/queue gia: kiem tra cach cac pool duoc cach ly (channel rieng,
prefetch = concurrency), tat em cho viec dang chay toi da grace roi huy, va sampler bao
do sau hang doi / lag ma khong cham vao channel cua pool.
"""

from __future__ import annotations

import asyncio
from datetime import UTC, datetime
from types import SimpleNamespace
from typing import Any

import aio_pika
import pytest
from prometheus_client import REGISTRY

from app.mq.runtime import (
    DLQ,
    ConsumerRuntime,
    Delivery,
    PoolSpec,
    amqp_forwarder,
    process,
)


class Msg:
    def __init__(self, body: bytes = b"{}", headers: dict | None = None, timestamp: Any = None) -> None:
        self.body = body
        self.headers = headers or {}
        self.timestamp = timestamp
        self.message_id = "m-1"
        self.routing_key = "chat"
        self.content_type = "application/json"
        self.content_encoding = None
        self.priority = 3
        self.correlation_id = "c-1"
        self.reply_to = "rt"
        self.type = "t"
        self.app_id = "app"
        self.acked = False
        self.nacked: bool | None = None

    async def ack(self) -> None:
        self.acked = True

    async def nack(self, requeue: bool = True) -> None:
        self.nacked = requeue


class FQueue:
    def __init__(self, name: str, count: int = 0) -> None:
        self.name = name
        self.declaration_result = SimpleNamespace(message_count=count)
        self.callback: Any = None
        self.cancelled: list[str] = []
        self.cancel_error: Exception | None = None

    async def consume(self, callback: Any) -> str:
        self.callback = callback
        return f"tag-{self.name}"

    async def cancel(self, tag: str) -> None:
        if self.cancel_error:
            raise self.cancel_error
        self.cancelled.append(tag)


class FExchange:
    def __init__(self) -> None:
        self.published: list[tuple[aio_pika.Message, str, bool]] = []

    async def publish(self, message: aio_pika.Message, routing_key: str, mandatory: bool) -> None:
        self.published.append((message, routing_key, mandatory))


class FChannel:
    def __init__(self, queues: dict[str, FQueue], exchange: FExchange, kwargs: dict[str, Any]) -> None:
        self.queues = queues
        self.exchange = exchange
        self.kwargs = kwargs
        self.is_closed = False
        self.qos: int | None = None
        self.passive: list[tuple[str, bool]] = []
        self.exchanges: list[tuple[str, bool]] = []

    async def set_qos(self, prefetch_count: int) -> None:
        self.qos = prefetch_count

    async def declare_queue(self, name: str, passive: bool = False) -> FQueue:
        self.passive.append((name, passive))
        if name not in self.queues:
            raise RuntimeError(f"NOT_FOUND {name}")
        return self.queues[name]

    async def get_exchange(self, name: str, ensure: bool = True) -> FExchange:
        self.exchanges.append((name, ensure))
        return self.exchange

    async def close(self) -> None:
        self.is_closed = True


class FConn:
    def __init__(self, queues: dict[str, FQueue]) -> None:
        self.queues = queues
        self.exchange = FExchange()
        self.channels: list[FChannel] = []

    async def channel(self, **kwargs: Any) -> FChannel:
        ch = FChannel(self.queues, self.exchange, kwargs)
        self.channels.append(ch)
        return ch


def _gauge(name: str, queue: str | None = None) -> float | None:
    labels = {"queue": queue} if queue else {}
    return REGISTRY.get_sample_value(name, labels)


async def _ok(_d: Delivery) -> None:
    return None


async def _wait_for(cond, timeout: float = 2.0) -> None:
    async def poll() -> None:
        while not cond():
            await asyncio.sleep(0.005)

    await asyncio.wait_for(poll(), timeout)


# ---- amqp_forwarder ----


async def test_forwarder_giu_body_va_property_publish_mandatory() -> None:
    ch = FChannel({}, FExchange(), {})
    ts = datetime(2026, 1, 2, 3, 4, 5, tzinfo=UTC)
    msg = Msg(body=b'{"job_id":"j1"}', timestamp=ts)

    await amqp_forwarder(ch)(msg, "ai.retry", "chat", {"x-ef-attempt": 2})

    assert ch.exchanges == [("ai.retry", False)]
    copy, key, mandatory = ch.exchange.published[0]
    assert key == "chat"
    assert mandatory is True
    assert copy.body == b'{"job_id":"j1"}'
    assert copy.headers == {"x-ef-attempt": 2}
    assert copy.delivery_mode == aio_pika.DeliveryMode.PERSISTENT
    for attr in ("content_type", "priority", "correlation_id", "reply_to", "message_id", "type", "app_id"):
        assert getattr(copy, attr) == getattr(msg, attr), attr
    assert copy.timestamp == ts.replace(microsecond=0)


# ---- process: nhanh phu ----


async def test_process_timestamp_dang_so_va_on_queue_lag_duoc_goi() -> None:
    calls: list[tuple[str, float]] = []

    async def on_lag(queue: str, lag: float) -> None:
        calls.append((queue, lag))

    msg = Msg(timestamp=1.0)  # epoch 1s: lag rat lon, chac chan > 0
    out = await process(msg, PoolSpec("chat", 1, _ok), _noop_forward, lambda: False, on_queue_lag=on_lag)

    assert out == "ack"
    assert msg.acked
    assert calls and calls[0][0] == "ai.chat.q" and calls[0][1] > 1000
    assert _gauge("ai_queue_lag_seconds", "ai.chat.q") == calls[0][1]


async def test_process_timestamp_bool_hoac_am_bi_bo_qua() -> None:
    calls: list[float] = []

    async def on_lag(_q: str, lag: float) -> None:
        calls.append(lag)

    for bad in (True, -5, 0):
        await process(Msg(timestamp=bad), PoolSpec("chat", 1, _ok), _noop_forward, lambda: False, on_queue_lag=on_lag)
    assert calls == [], "timestamp khong hop le khong duoc coi la thoi diem vao hang"


async def _noop_forward(*_a: Any) -> None:
    return None


# ---- ConsumerRuntime ----


def _runtime(conn: FConn, concurrency: int = 2, **kw: Any) -> ConsumerRuntime:
    return ConsumerRuntime(conn, [PoolSpec("chat", concurrency, kw.pop("handler", _ok))], grace_seconds=kw.pop("grace", 1), **kw)


async def test_pool_concurrency_0_bi_bo_qua_va_keys() -> None:
    conn = FConn({})
    rt = ConsumerRuntime(
        conn, [PoolSpec("chat", 2, _ok), PoolSpec("report", 0, _ok)], grace_seconds=1
    )
    assert rt.keys == ["chat"]
    assert rt.in_flight("chat") == 0
    assert rt.in_flight("khong-co") == 0


async def test_start_mo_channel_rieng_prefetch_bang_concurrency_va_passive() -> None:
    q = FQueue("ai.chat.q")
    conn = FConn({"ai.chat.q": q})
    rt = _runtime(conn, concurrency=3)

    await rt.start()
    try:
        pool_ch = conn.channels[0]
        assert pool_ch.kwargs == {"publisher_confirms": True, "on_return_raises": True}
        assert pool_ch.qos == 3
        assert pool_ch.passive == [("ai.chat.q", True)], "queue phai co san (passive), khong tu tao"
        assert q.callback is not None
        assert len(rt._pools[0].workers) == 3
    finally:
        await rt.stop()


async def test_worker_xu_ly_message_va_dem_in_flight() -> None:
    q = FQueue("ai.chat.q")
    rt = _runtime(FConn({"ai.chat.q": q}), concurrency=1)
    gate = asyncio.Event()
    seen: list[int] = []

    async def handler(d: Delivery) -> None:
        seen.append(rt.in_flight("chat"))
        await gate.wait()

    rt._pools[0].spec = PoolSpec("chat", 1, handler)
    await rt.start()
    msg = Msg()
    await q.callback(msg)
    await _wait_for(lambda: seen)
    assert seen == [1], "trong luc handler chay, in_flight phai la 1"
    gate.set()
    await _wait_for(lambda: msg.acked)
    await _wait_for(lambda: rt.in_flight("chat") == 0)
    await rt.stop()


async def test_worker_song_sot_khi_ack_nem_loi() -> None:
    q = FQueue("ai.chat.q")
    rt = _runtime(FConn({"ai.chat.q": q}), concurrency=1)
    await rt.start()

    class BrokenAck(Msg):
        async def ack(self) -> None:
            raise ConnectionError("channel closed")

    bad, good = BrokenAck(), Msg()
    await q.callback(bad)
    await q.callback(good)
    await _wait_for(lambda: good.acked)  # worker van tiep tuc sau loi ack cua message truoc
    assert rt.in_flight("chat") == 0
    await rt.stop()


async def test_stop_huy_consumer_cho_worker_va_dong_channel() -> None:
    q = FQueue("ai.chat.q")
    conn = FConn({"ai.chat.q": q, DLQ: FQueue(DLQ)})
    rt = _runtime(conn, concurrency=2)
    await rt.start()
    await rt.sample_once()  # tao channel lay mau
    assert rt._sample_channel is not None

    await rt.stop()

    assert q.cancelled == ["tag-ai.chat.q"], "ngung nhan message moi truoc khi cho worker"
    assert all(ch.is_closed for ch in conn.channels)
    assert rt._sampler is not None and rt._sampler.done()


async def test_stop_huy_viec_qua_grace_va_message_khong_bi_ack() -> None:
    q = FQueue("ai.chat.q")
    started = asyncio.Event()

    async def stuck(_d: Delivery) -> None:
        started.set()
        await asyncio.sleep(60)

    rt = _runtime(FConn({"ai.chat.q": q}), concurrency=1, handler=stuck, grace=0.05)
    await rt.start()
    msg = Msg()
    await q.callback(msg)
    await asyncio.wait_for(started.wait(), 2)

    await asyncio.wait_for(rt.stop(), 2)

    assert not msg.acked, "viec bi huy thi message chua ack de broker giao lai"


async def test_stop_nuot_loi_khi_cancel_consumer_that_bai() -> None:
    q = FQueue("ai.chat.q")
    q.cancel_error = ConnectionError("gone")
    rt = _runtime(FConn({"ai.chat.q": q}), concurrency=1)
    await rt.start()
    await asyncio.wait_for(rt.stop(), 2)  # khong duoc nem loi


async def test_stop_khi_chua_start_khong_loi() -> None:
    rt = _runtime(FConn({}), concurrency=1)
    await rt.stop()


async def test_message_toi_luc_dang_tat_duoc_tra_lai_hang() -> None:
    q = FQueue("ai.chat.q")
    rt = _runtime(FConn({"ai.chat.q": q}), concurrency=1)
    await rt.start()
    rt._stopping = True
    msg = Msg()
    await q.callback(msg)
    await _wait_for(lambda: msg.nacked is not None)
    assert msg.nacked is True and not msg.acked
    rt._stopping = False
    await rt.stop()


# ---- sampler ----


async def test_sample_do_sau_hang_doi_va_dlq() -> None:
    chat, dlq = FQueue("ai.chat.q", count=7), FQueue(DLQ, count=4)
    rt = _runtime(FConn({"ai.chat.q": chat, DLQ: dlq}), concurrency=1)

    await rt.sample_once()

    assert _gauge("ai_queue_depth", "ai.chat.q") == 7
    assert _gauge("ai_dlq_depth") == 4


async def test_sample_hang_trong_khong_viec_thi_lag_ve_0_va_bao_callback() -> None:
    calls: list[tuple[str, float]] = []

    async def on_lag(q: str, lag: float) -> None:
        calls.append((q, lag))

    chat = FQueue("ai.chat.q", count=0)
    rt = _runtime(FConn({"ai.chat.q": chat, DLQ: FQueue(DLQ)}), concurrency=1, on_queue_lag=on_lag)
    await rt.sample_once()
    assert calls == [("ai.chat.q", 0.0)]
    assert _gauge("ai_queue_lag_seconds", "ai.chat.q") == 0


async def test_sample_hang_con_viec_dang_chay_khong_reset_lag() -> None:
    calls: list[Any] = []

    async def on_lag(q: str, lag: float) -> None:
        calls.append((q, lag))

    rt = _runtime(FConn({"ai.chat.q": FQueue("ai.chat.q", 0), DLQ: FQueue(DLQ)}), concurrency=1, on_queue_lag=on_lag)
    rt._pools[0].in_flight = 1  # dang co viec chay: hang trong khong co nghia la het tre
    await rt.sample_once()
    assert calls == []

    rt._pools[0].in_flight = 0
    rt._pools[0].buffer.put_nowait(object())  # con message trong bo dem noi bo
    await rt.sample_once()
    assert calls == []


async def test_sample_dlq_khong_doc_duoc_thi_chi_canh_bao_va_mo_lai_channel() -> None:
    conn = FConn({"ai.chat.q": FQueue("ai.chat.q")})  # khong co ai.dlq -> NOT_FOUND
    rt = _runtime(conn, concurrency=1)

    await rt.sample_once()
    assert rt._sample_channel is None, "channel nghi la da hong: lan sau phai mo lai"
    await rt.sample_once()
    assert len(conn.channels) >= 2


async def test_sample_loop_chay_dinh_ky(monkeypatch: pytest.MonkeyPatch) -> None:
    from app.mq import runtime

    monkeypatch.setattr(runtime, "SAMPLE_INTERVAL_SECONDS", 0.01)
    rt = _runtime(FConn({"ai.chat.q": FQueue("ai.chat.q", 5), DLQ: FQueue(DLQ, 2)}), concurrency=1)
    await rt.start()
    try:
        await _wait_for(lambda: _gauge("ai_queue_depth", "ai.chat.q") == 5)
    finally:
        await rt.stop()
