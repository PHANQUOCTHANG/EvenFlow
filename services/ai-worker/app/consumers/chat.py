"""Consumer cho hang doi ai.chat.q -- tro ly phong cho.

Day la noi 7 lop giam tai trong docs/02 duoc lap rap lai. Thu tu cac lop la co
chu y: lop re nhat dat truoc, lop dat nhat dat sau, va moi lop deu co the tra
loi tron ven ma khong can lop sau.

  L2 FAQ          -> 0 token, ~40% cau hoi
  L3 cache        -> 0 token, ~45% phan con lai
  L4 singleflight -> gop cac cau y het dang cho
  L6 limiter      -> xin phep truoc khi cham Gemini
  L7 suy bien     -> luon con duong lui, khach khong bao gio thay loi
"""

from __future__ import annotations

import json
import logging
import time
from dataclasses import dataclass

from app import metrics
from app.gemini.client import RateLimited
from app.gemini.guarded import PermitDenied, guarded_generate
from app.gemini.limiter import GlobalRateLimiter, estimate_tokens
from app.mq.protocol import MAX_ATTEMPTS, PermanentError
from app.mq.runtime import Delivery
from app.pipeline import degradation, guardrails
from app.pipeline.faq import FaqMatcher
from app.pipeline.semantic_cache import SemanticCache
from app.pipeline.singleflight import SingleFlight

log = logging.getLogger(__name__)


@dataclass
class ChatJob:
    job_id: str
    event_id: str
    identity_id: str
    question: str
    queue_token: str
    enqueued_at: float


class Retry(Exception):
    """Bao cho consumer nack message va thu lai sau delay_ms."""

    def __init__(self, delay_ms: int) -> None:
        super().__init__(f"thu lai sau {delay_ms}ms")
        self.delay_ms = delay_ms


class ChatConsumer:
    def __init__(
        self,
        limiter: GlobalRateLimiter,
        cache: SemanticCache,
        faq: FaqMatcher,
        flight: SingleFlight,
        gemini,        # app.gemini.client.GeminiClient
        tools,         # app.pipeline.tools.SystemTools
        signals,       # callable -> degradation.Signals
        publish_result,  # callable(job_id, payload) -> None
        circuit_tracker=None,
        budget=None,
    ) -> None:
        self._limiter = limiter
        self._cache = cache
        self._faq = faq
        self._flight = flight
        self._gemini = gemini
        self._tools = tools
        self._signals = signals
        self._publish = publish_result
        self._circuit_tracker = circuit_tracker
        self._budget = budget

    async def handle(self, raw: bytes) -> str | None:
        """Xu ly mot job. Tra ve "expired" khi bo job qua han, None khi da tra loi.

        Nem Retry khi can thu lai (limiter chua cho phep, Gemini 429), PermanentError
        khi body hong -- thu lai bao nhieu lan cung khong doc duoc.
        """
        try:
            job = ChatJob(**json.loads(raw))
        except (ValueError, TypeError, UnicodeDecodeError) as exc:
            raise PermanentError(f"job chat hong: {type(exc).__name__}") from exc

        # Message qua han bi bo, CO Y (BR-A3). Cau tra loi den sau khi khach da
        # duoc admit vao mua ve la vo gia tri -- giu lai chi ton quota va lam
        # nhung nguoi con dang cho phai doi lau hon.
        age = time.time() - job.enqueued_at
        if age > 60:
            log.info("bo job qua han", extra={"age_s": round(age, 1)})
            return "expired"

        base_signals = self._signals()
        if self._budget is not None:
            bstatus = await self._budget.status(job.event_id)
            effective_signals = degradation.Signals(
                chat_queue_lag_seconds=base_signals.chat_queue_lag_seconds,
                budget_used_ratio=max(base_signals.budget_used_ratio, bstatus.ratio),
                gemini_circuit_open=base_signals.gemini_circuit_open,
                manual_override=base_signals.manual_override,
            )
        else:
            effective_signals = base_signals

        mode = degradation.decide(effective_signals)
        metrics.MODE.set(degradation.mode_value(mode))
        policy = degradation.policy_for(mode)

        # ---- Tang bao ve dau vao: chan prompt injection / ngoai pham vi (EV-169) ----
        verdict = guardrails.check_input(job.question)
        if not verdict.allowed:
            await self._emit(job, verdict.replacement, source="guardrail", mode=mode)
            return None

        # ---- L2: FAQ, khong ton token ----
        # Tra loi FAQ duoc dien so lieu THAT tu he thong (BR-A5), khong phai so
        # do mo hinh tu nghi ra.
        if (answer := await self._faq.match(job.question, job.event_id, job.queue_token, self._tools)):
            await self._emit(job, answer, source="faq", mode=mode)
            return

        if not policy.call_llm or not policy.allow_open_questions:
            await self._emit(job, self._faq.fallback(policy.user_notice), source="degraded", mode=mode)
            return

        # ---- L3: cache ngu nghia ----
        if (hit := await self._cache.get(job.event_id, job.question)):
            await self._emit(job, hit, source="cache", mode=mode)
            return

        # ---- L4: singleflight ----
        # 1.000 nguoi hoi cung mot cau trong cung mot giay chi tao ra DUNG MOT
        # lan goi Gemini. Nhung nguoi con lai doi ket qua cua lan goi do.
        key = self._cache.key(job.event_id, job.question)
        leader = await self._flight.acquire(key)
        # `and` doan mach: chi doi khi KHONG phai nguoi dan dau.
        if not leader and (shared := await self._flight.wait(key, timeout=8.0)):
            await self._emit(job, shared, source="singleflight", mode=mode)
            return
        # Nguoi dan dau that bai hoac qua lau -> tu minh lam tiep.

        try:
            answer, safe, tokens_used = await self._call_gemini(job, policy)
        except Retry:
            raise
        except Exception:
            # Gemini hong -> van tra loi duoc bang FAQ. Khach khong bao gio thay
            # loi ky thuat (BR-A1).
            log.exception("goi gemini that bai")
            await self._emit(job, self._faq.fallback(None), source="fallback", mode=mode)
            return None
        finally:
            await self._flight.release(key)

        if self._budget is not None and tokens_used > 0:
            await self._budget.record_usage(job.event_id, tokens_used)

        if safe:
            await self._cache.put(job.event_id, job.question, answer)
            await self._flight.publish(key, answer)
        await self._emit(job, answer, source="llm" if safe else "guardrail", mode=mode)
        return None

    async def _call_gemini(self, job: ChatJob, policy: degradation.Policy) -> tuple[str, bool, int]:
        # ---- L6: xin phep TRUOC khi goi ----
        grounded_numbers: frozenset[str] = frozenset()
        if hasattr(self._tools, "gather_grounded_context"):
            grounded = await self._tools.gather_grounded_context(job.event_id, job.queue_token)
            grounded_numbers = grounded.grounded_numbers

        prompt = await self._gemini.build_prompt(job, self._tools)
        try:
            result = await guarded_generate(
                self._limiter,
                self._gemini,
                prompt,
                max_output_tokens=policy.max_output_tokens,
                circuit_tracker=self._circuit_tracker,
            )
        except PermitDenied as exc:
            # KHONG sleep o day. Dua ve hang tre de consumer nay ranh tay xu ly job
            # khac (co the la job tra duoc tu cache).
            raise Retry(exc.wait_ms) from exc
        except RateLimited as exc:
            # Thu lai qua hang tre thay vi tra loi du phong: limiter dung thi 429 la su
            # co hiem, khong phai tai.
            raise Retry(0) from exc

        tokens_used = (
            result.total_tokens
            if result.total_tokens is not None
            else estimate_tokens(prompt, policy.max_output_tokens)
        )
        out_verdict = guardrails.filter_output(result.text, grounded_numbers=grounded_numbers)
        if not out_verdict.allowed:
            return out_verdict.replacement, False, tokens_used
        return result.text, True, tokens_used

    async def give_up(self, raw: bytes) -> None:
        """Het luot thu: tra loi du phong thay vi im lang (goi sau khi handle da doc duoc job)."""
        job = ChatJob(**json.loads(raw))
        mode = degradation.decide(self._signals())
        notice = degradation.policy_for(mode).user_notice
        await self._emit(job, self._faq.fallback(notice), source="fallback", mode=mode)

    async def _emit(self, job: ChatJob, answer: str, *, source: str, mode: str) -> None:
        await self._publish(job.job_id, {
            "job_id": job.job_id,
            "answer": answer,
            "source": source,       # de do ti le cache hit va hieu qua tung lop
            "mode": str(mode),
            "latency_ms": int((time.time() - job.enqueued_at) * 1000),
        })


def make_handler(consumer: ChatConsumer):
    """Noi ChatConsumer vao runtime. Retry (limiter, 429) la loi tam -> di ai.chat.retry (5s).

    Lan thu cuoi van Retry thi KHONG de job vao DLQ: luc mo ban limiter tu choi la chuyen
    binh thuong, va job vao DLQ nghia la khach doi mai khong co cau tra loi (BR-A1).
    """

    async def handler(delivery: Delivery) -> str | None:
        try:
            return await consumer.handle(delivery.body)
        except Retry:
            if delivery.attempt < MAX_ATTEMPTS:
                raise
            await consumer.give_up(delivery.body)
            return "fallback"

    return handler
