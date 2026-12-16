"""AssistantQuota (BR-A2) va JobPublisher (EV-171) voi Redis/broker gia, khong can ha tang."""

from __future__ import annotations

import asyncio
import json
from typing import Any

import aio_pika
import pytest

from app.api.quota import QUOTA_LIMIT, QUOTA_WINDOW_MS, AssistantQuota, QuotaDecision, quota_key
from app.mq.publisher import AI_EXCHANGE, JobPublisher


class FakeRedis:
    def __init__(self, reply: tuple[Any, Any, Any] = (1, 1, 1000)) -> None:
        self.reply = reply
        self.script_loads: list[str] = []
        self.calls: list[tuple[Any, ...]] = []

    async def script_load(self, body: str) -> str:
        await asyncio.sleep(0)  # nhuong de cac task dong thoi cung vao
        self.script_loads.append(body)
        return "sha-1"

    async def evalsha(self, sha: str, numkeys: int, *args: Any) -> tuple[Any, Any, Any]:
        self.calls.append((sha, numkeys, *args))
        return self.reply


def test_quota_key_dung_hash_tag_theo_su_kien() -> None:
    assert quota_key("ev1", "user9") == "ai:quota:{ev1}:user9"


def test_gia_tri_mac_dinh_la_10_cau_trong_15_phut() -> None:
    assert QUOTA_LIMIT == 10
    assert QUOTA_WINDOW_MS == 15 * 60 * 1000


async def test_take_gui_dung_tham_so_cho_script() -> None:
    redis = FakeRedis(reply=(1, 3, 123456))
    quota = AssistantQuota(redis)  # type: ignore[arg-type]

    decision = await quota.take("ev1", "user9", "msg-1", now_ms=1000)

    assert decision == QuotaDecision(allowed=True, used=3, limit=10, reset_at_ms=123456)
    sha, numkeys, key, now_ms, window, limit, member = redis.calls[0]
    assert (sha, numkeys, key) == ("sha-1", 1, "ai:quota:{ev1}:user9")
    assert (now_ms, window, limit, member) == (1000, QUOTA_WINDOW_MS, 10, "msg-1")


async def test_take_bi_tu_choi_khi_script_tra_0() -> None:
    redis = FakeRedis(reply=(0, 10, 99))
    quota = AssistantQuota(redis, limit=10)  # type: ignore[arg-type]

    decision = await quota.take("ev1", "u", "m", now_ms=5)

    assert decision.allowed is False
    assert decision.used == 10
    assert decision.limit == 10
    assert decision.reset_at_ms == 99


async def test_take_chap_nhan_so_dang_bytes_hoac_chuoi_tu_redis() -> None:
    # redis-py co the tra int dang str/bytes tuy decode_responses.
    redis = FakeRedis(reply=(b"1", "4", b"777"))
    decision = await AssistantQuota(redis, limit=7).take("e", "u", "m", 1)  # type: ignore[arg-type]
    assert decision == QuotaDecision(True, 4, 7, 777)


async def test_cau_hinh_limit_va_window_duoc_dung() -> None:
    redis = FakeRedis()
    await AssistantQuota(redis, limit=3, window_ms=60_000).take("e", "u", "m", 1)  # type: ignore[arg-type]
    *_, window, limit, _member = redis.calls[0]
    assert (window, limit) == (60_000, 3)


async def test_script_chi_nap_mot_lan_du_nhieu_request_dong_thoi() -> None:
    redis = FakeRedis()
    quota = AssistantQuota(redis)  # type: ignore[arg-type]

    await asyncio.gather(*(quota.take("e", f"u{i}", f"m{i}", i) for i in range(20)))
    await quota.take("e", "u", "m", 1)

    assert len(redis.script_loads) == 1
    assert "redis.call" in redis.script_loads[0]  # nap dung than script quota.lua
    assert len(redis.calls) == 21


# --- JobPublisher ---


class FakeExchange:
    def __init__(self) -> None:
        self.published: list[tuple[aio_pika.Message, str, bool]] = []

    async def publish(self, message: aio_pika.Message, routing_key: str, mandatory: bool) -> None:
        self.published.append((message, routing_key, mandatory))


class FakeChannel:
    def __init__(self, exchange: FakeExchange) -> None:
        self.exchange = exchange
        self.is_closed = False
        self.closed_calls = 0
        self.exchange_requests: list[tuple[str, bool]] = []

    async def get_exchange(self, name: str, ensure: bool = True) -> FakeExchange:
        self.exchange_requests.append((name, ensure))
        return self.exchange

    async def close(self) -> None:
        self.closed_calls += 1
        self.is_closed = True


class FakeConnection:
    def __init__(self) -> None:
        self.exchange = FakeExchange()
        self.channels: list[FakeChannel] = []
        self.channel_kwargs: list[dict[str, Any]] = []

    async def channel(self, **kwargs: Any) -> FakeChannel:
        await asyncio.sleep(0)
        self.channel_kwargs.append(kwargs)
        ch = FakeChannel(self.exchange)
        self.channels.append(ch)
        return ch


async def test_publish_bat_confirm_mandatory_va_persistent() -> None:
    conn = FakeConnection()
    pub = JobPublisher(conn)

    await pub.publish("chat.ask", {"text": "xin chào"}, message_id="job-1")

    assert conn.channel_kwargs == [{"publisher_confirms": True, "on_return_raises": True}]
    assert conn.channels[0].exchange_requests == [(AI_EXCHANGE, False)]
    msg, key, mandatory = conn.exchange.published[0]
    assert key == "chat.ask"
    assert mandatory is True, "mandatory: khong co queue nhan thi phai bao loi, khong mat im lang"
    assert msg.delivery_mode == aio_pika.DeliveryMode.PERSISTENT
    assert msg.message_id == "job-1"
    assert msg.content_type == "application/json"
    assert msg.timestamp is not None, "ai_queue_lag_seconds do tu timestamp nay"
    assert json.loads(msg.body) == {"text": "xin chào"}
    assert "xin chào".encode() in msg.body, "giu nguyen ky tu unicode, khong escape"


async def test_publish_tai_su_dung_channel() -> None:
    conn = FakeConnection()
    pub = JobPublisher(conn)
    await asyncio.gather(*(pub.publish("k", {"i": i}, message_id=str(i)) for i in range(5)))
    assert len(conn.channels) == 1
    assert len(conn.exchange.published) == 5


async def test_publish_mo_lai_channel_khi_channel_cu_da_dong() -> None:
    conn = FakeConnection()
    pub = JobPublisher(conn)
    await pub.publish("k", {}, message_id="a")
    conn.channels[0].is_closed = True

    await pub.publish("k", {}, message_id="b")

    assert len(conn.channels) == 2


async def test_exchange_tuy_chinh() -> None:
    conn = FakeConnection()
    await JobPublisher(conn, exchange="other.ex").publish("k", {}, message_id="a")
    assert conn.channels[0].exchange_requests == [("other.ex", False)]


async def test_close_dong_channel_dang_mo_va_bo_qua_khi_chua_mo() -> None:
    conn = FakeConnection()
    pub = JobPublisher(conn)
    await pub.close()  # chua mo channel: khong loi
    await pub.publish("k", {}, message_id="a")

    await pub.close()
    await pub.close()  # da dong: khong dong lan nua

    assert conn.channels[0].closed_calls == 1


async def test_loi_tu_broker_duoc_day_len_cho_nguoi_goi() -> None:
    conn = FakeConnection()

    async def boom(*_a: Any, **_k: Any) -> None:
        raise aio_pika.exceptions.DeliveryError(None, None)  # type: ignore[arg-type]

    conn.exchange.publish = boom  # type: ignore[method-assign]
    with pytest.raises(aio_pika.exceptions.DeliveryError):
        await JobPublisher(conn).publish("k", {}, message_id="a")
