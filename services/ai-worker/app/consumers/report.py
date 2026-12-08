"""Consumer cho hang doi ai.report.q -- bao cao sau ban 6 phan (EV-168).

Nguyen tac xuyen suot:
    SQL / HE THONG TINH SO LIEU. LLM CHI DIEN GIAI VA VIET BAO CAO.
"""

from __future__ import annotations

import functools
import json
import logging
from collections.abc import Callable
from dataclasses import dataclass
from datetime import UTC, datetime
from pathlib import Path
from typing import Any

import httpx

from app.gemini.client import GeminiClient, RateLimited, wrap_untrusted
from app.gemini.guarded import PermitDenied, guarded_generate
from app.mq.protocol import MAX_ATTEMPTS, PermanentError
from app.mq.runtime import Delivery
from app.pipeline.budget import _key_used

log = logging.getLogger(__name__)

_PROMPTS = Path(__file__).parent.parent / "prompts"

REQUIRED_SECTIONS: tuple[str, ...] = (
    "1.",
    "2.",
    "3.",
    "4.",
    "5.",
    "6.",
)


@dataclass(frozen=True)
class ReportJob:
    job_id: str
    event_id: str
    requested_by: str = ""
    enqueued_at: float = 0.0


@dataclass(frozen=True)
class PostSaleReportResult:
    event_id: str
    metrics: dict[str, Any]
    narrative: str
    model: str
    generated_at: str


def _fmt_money(cents: Any, currency: str = "VND") -> str:
    if not isinstance(cents, (int, float)) or isinstance(cents, bool):
        return "0 " + currency
    return f"{int(cents):,} {currency}"


def _fmt_num(val: Any) -> str:
    if isinstance(val, bool) or not isinstance(val, (int, float)):
        return "Chua co du lieu"
    if isinstance(val, int):
        return f"{val:,}"
    return f"{val:,.2f}"


def render_fallback_markdown(metrics: dict[str, Any]) -> str:
    """Sinh ban Markdown 6 phan xac dinh tu so lieu SQL khi LLM chua kha dung hoac o che do mock."""
    title = str(metrics.get("title") or metrics.get("event_id") or "Su kien")
    status = str(metrics.get("status") or "")
    commerce = dict(metrics.get("commerce") or {})
    funnel = dict(metrics.get("funnel") or {})
    tech = dict(metrics.get("technical") or {})
    fraud = dict(metrics.get("fraud") or {})
    exp = dict(metrics.get("experience") or {})

    currency = str(commerce.get("currency") or "VND")
    sell_out = commerce.get("sell_out_seconds")
    sell_out_txt = f"{int(sell_out):,} giay" if isinstance(sell_out, (int, float)) else "Chua ban het toan bo"

    tier_lines = []
    for t in commerce.get("tiers") or []:
        t_cur = str(t.get("currency") or currency)
        tier_lines.append(
            f"  - **{t.get('name', 'Hang ve')}**: ban {t.get('sold', 0):,}/{t.get('quota', 0):,} "
            f"({t.get('fill_rate_percent', 0)}%), doanh thu {_fmt_money(t.get('revenue_cents', 0), t_cur)}"
        )
    if not tier_lines:
        tier_lines.append("  - Chua co du lieu hang ve.")

    if tech.get("has_telemetry"):
        tech_lines = (
            f"- Dinh RPS: **{_fmt_num(tech.get('peak_rps'))}** req/s\n"
            f"- Do tre p99: **{_fmt_num(tech.get('p99_latency_ms'))}** ms\n"
            f"- Admit rate trung binh: **{_fmt_num(tech.get('avg_admit_rate_per_s'))}** nguoi/giay\n"
            f"- So lan load-shedding: **{tech.get('load_shedding_count', 0):,}** · Su co: **{tech.get('incident_count', 0):,}**"
        )
    else:
        tech_lines = (
            f"- Chua co du lieu telemetry Prometheus trong khoang mo ban.\n"
            f"- So lan load-shedding ghi nhan: **{tech.get('load_shedding_count', 0):,}** · "
            f"Su co: **{tech.get('incident_count', 0):,}**"
        )

    rules = fraud.get("top_fired_rules") or []
    rules_txt = (
        ", ".join(f"`{r.get('rule')}` ({r.get('hits', 0):,})" for r in rules)
        if rules
        else "Chua ghi nhan rule kich hoat"
    )

    drop_stage = str(funnel.get("biggest_drop_stage") or "none")
    drop_rate = funnel.get("biggest_drop_rate_percent", 0)
    fill_pct = commerce.get("overall_fill_rate_percent", 0)

    recs: list[str] = []
    if drop_stage == "lobby_to_admitted":
        recs.append("- Tang nhip `admit_rate` ban dau va pre-warm them pod `waitingroom` de giam roi o buoc vao luot.")
    elif drop_stage == "admitted_to_hold":
        recs.append("- Toi uu giao dien chon ve va canh bao het hang theo hang ve de giam ti le bo qua sau khi vao luot.")
    elif drop_stage == "hold_to_paid":
        recs.append("- Kiem tra ti le thanh cong cua cong thanh toan va bo sung nhac thoi gian giu ghe truoc khi het 10 phut.")
    if fraud.get("blocked_count", 0) > 0:
        recs.append(f"- Ra soat cac rule anti-bot noi bat ({rules_txt}) de tinh chinh nguong cho dot mo ban ke tiep.")
    if isinstance(fill_pct, (int, float)) and fill_pct < 60:
        recs.append("- Can nhac dieu chinh co cau gia/han muc mua cho cac hang ve con nhieu ton.")
    if not recs:
        recs.append("- Duy tri cau hinh pre-warm T0 - 30 phut va nguong HPA custom metrics hien tai.")

    return "\n".join([
        f"# Bao cao sau dot mo ban: {title} ({status})",
        "",
        "## 1. Thuong mai",
        f"- Tong doanh thu: **{_fmt_money(commerce.get('gross_revenue_cents', 0), currency)}**",
        f"- So don thanh cong: **{commerce.get('paid_orders', 0):,}** · Gia tri don trung binh (AOV): **{_fmt_money(commerce.get('average_order_value_cents', 0), currency)}**",
        f"- Tong ve da ban: **{commerce.get('tickets_sold', 0):,}/{commerce.get('total_tickets_quota', 0):,}** (ti le lap day **{fill_pct}%**)",
        f"- Thoi gian ban het: **{sell_out_txt}**",
        "- Chi tiet theo hang ve:",
        *tier_lines,
        "",
        "## 2. Pheu chuyen doi",
        f"- Vao lobby: **{funnel.get('lobby_count', 0):,}** -> Duoc admit: **{funnel.get('admitted_count', 0):,}** ({funnel.get('admit_rate_percent', 0)}%)",
        f"- Tao hold/don: **{funnel.get('hold_created_count', 0):,}** ({funnel.get('hold_rate_percent', 0)}%) -> Thanh toan: **{funnel.get('paid_orders_count', 0):,}** ({funnel.get('pay_rate_percent', 0)}%)",
        f"- Ve da phat hanh: **{funnel.get('tickets_issued', 0):,}**",
        f"- Diem roi lon nhat: **`{drop_stage}`** (roi **{drop_rate}%**)",
        "",
        "## 3. Ky thuat",
        tech_lines,
        "",
        "## 4. Gian lan & Anti-bot",
        f"- Tong phien danh gia: **{fraud.get('total_evaluated', 0):,}** (ALLOW: {fraud.get('allowed_count', 0):,}, CHALLENGE: {fraud.get('challenged_count', 0):,}, SLOW_LANE: {fraud.get('slow_lane_count', 0):,}, BLOCK: **{fraud.get('blocked_count', 0):,}**)",
        f"- Phien hang cho bi chan: **{fraud.get('blocked_queue_sessions', 0):,}**",
        f"- Rule kich hoat nhieu nhat: {rules_txt}",
        "",
        "## 5. Trai nghiem khach hang",
        f"- Token tro ly AI da su dung cho su kien: **{exp.get('token_used', 0):,}**",
        f"- So cau hoi phong cho ghi nhan: **{_fmt_num(exp.get('total_questions')) if exp.get('has_chat_telemetry') else 'Chua co du lieu'}**",
        "",
        "## 6. Khuyen nghi cho lan mo ban sau",
        *recs,
    ])


def _has_six_sections(markdown: str) -> bool:
    return all(marker in markdown for marker in REQUIRED_SECTIONS)


class ReportConsumer:
    """Tieu thu job tu ai.report.q: lay so lieu SQL -> LLM dien giai 6 phan -> luu sale_reports."""

    def __init__(
        self,
        gemini: GeminiClient,
        api_base: str,
        *,
        client: httpx.AsyncClient | None = None,
        redis: Any = None,
        limiter: Any = None,
        circuit_tracker: Any = None,
        save_fn: Callable[[PostSaleReportResult], Any] | None = None,
    ) -> None:
        self._gemini = gemini
        self._api_base = api_base.rstrip("/")
        self._client = client or httpx.AsyncClient(timeout=15.0)
        self._redis = redis
        self._save_fn = save_fn
        self._generate = (
            functools.partial(guarded_generate, limiter, gemini, circuit_tracker=circuit_tracker)
            if limiter is not None
            else gemini.generate
        )
        prompt_path = _PROMPTS / "report.v2.md"
        self._system_prompt = prompt_path.read_text("utf-8") if prompt_path.exists() else ""

    @staticmethod
    def parse(body: bytes) -> ReportJob:
        data = json.loads(body.decode("utf-8"))
        if not isinstance(data, dict):
            raise TypeError("payload must be a JSON object")
        event_id = str(data.get("event_id") or "").strip()
        if not event_id:
            raise PermanentError("job bao cao thieu event_id")
        return ReportJob(
            job_id=str(data.get("job_id") or ""),
            event_id=event_id,
            requested_by=str(data.get("requested_by") or ""),
            enqueued_at=float(data.get("enqueued_at") or 0.0),
        )

    async def fetch_metrics(self, event_id: str) -> dict[str, Any]:
        url = f"{self._api_base}/internal/v1/events/{event_id}/report-metrics"
        resp = await self._client.get(url)
        if resp.status_code in (400, 404, 422):
            raise PermanentError(f"khong tim thay su kien {event_id}: HTTP {resp.status_code}")
        resp.raise_for_status()
        metrics = resp.json()
        await self._enrich_experience_from_redis(event_id, metrics)
        return metrics

    async def _enrich_experience_from_redis(self, event_id: str, metrics: dict[str, Any]) -> None:
        if self._redis is None:
            return
        try:
            raw_used = await self._redis.get(_key_used(event_id))
            if raw_used is not None:
                used = int(raw_used.decode() if isinstance(raw_used, bytes) else raw_used)
                exp = metrics.setdefault("experience", {})
                exp["token_used"] = max(0, used)
        except (RuntimeError, ConnectionError, OSError, ValueError, TypeError) as exc:
            log.warning("doc token budget cho bao cao that bai: %s", exc)

    def build_prompt(self, metrics: dict[str, Any]) -> str:
        safe_metrics = dict(metrics)
        title = str(safe_metrics.pop("title", ""))
        venue = str(safe_metrics.pop("venue", ""))
        return "\n\n".join([
            self._system_prompt,
            wrap_untrusted("ten_su_kien", f"{title} — {venue}"),
            wrap_untrusted("so_lieu_sql", json.dumps(safe_metrics, ensure_ascii=False, indent=2)),
        ])

    async def generate_report(self, event_id: str, *, allow_fallback: bool = True) -> PostSaleReportResult:
        metrics = await self.fetch_metrics(event_id)
        now_iso = datetime.now(UTC).isoformat()

        # Che do mock hoac fallback cuoi luot -> sinh bao cao 6 phan chuan tu so lieu SQL that.
        narrative = ""
        model_name = "sql-template"
        try:
            if getattr(self._gemini, "_mock", False):
                narrative = render_fallback_markdown(metrics)
                model_name = "mock+sql-template"
            else:
                gen = await self._generate(self.build_prompt(metrics), max_output_tokens=1536)
                candidate = (gen.text or "").strip()
                if candidate and _has_six_sections(candidate) and "<du_lieu" not in candidate.lower():
                    narrative = candidate
                    model_name = gen.model
                else:
                    narrative = render_fallback_markdown(metrics)
                    model_name = f"{gen.model}+sql-template"
        except (PermitDenied, RateLimited):
            if not allow_fallback:
                raise
            narrative = render_fallback_markdown(metrics)
            model_name = "sql-fallback"
        except Exception as exc:
            if not allow_fallback:
                raise
            log.warning("LLM bao cao gap loi, dung template SQL an toan: %s", exc)
            narrative = render_fallback_markdown(metrics)
            model_name = "sql-fallback"

        result = PostSaleReportResult(
            event_id=event_id,
            metrics=metrics,
            narrative=narrative,
            model=model_name,
            generated_at=now_iso,
        )
        await self._deliver(result)
        return result

    async def handle_message(self, body: bytes, *, allow_fallback: bool = True) -> PostSaleReportResult:
        job = self.parse(body)
        return await self.generate_report(job.event_id, allow_fallback=allow_fallback)

    async def _deliver(self, result: PostSaleReportResult) -> None:
        if self._save_fn is not None:
            res = self._save_fn(result)
            if hasattr(res, "__await__"):
                await res
            return
        url = f"{self._api_base}/internal/v1/events/{result.event_id}/sale-reports"
        resp = await self._client.post(
            url,
            json={
                "metrics": result.metrics,
                "narrative": result.narrative,
                "model": result.model,
                "generated_at": result.generated_at,
            },
        )
        if resp.status_code in (400, 404, 422):
            raise PermanentError(f"luu bao cao su kien {result.event_id} bi tu choi: HTTP {resp.status_code}")
        resp.raise_for_status()

    async def aclose(self) -> None:
        await self._client.aclose()


def make_handler(consumer: ReportConsumer):
    """Noi ReportConsumer vao ConsumerRuntime (`ai.report.q`, retry 2m, SLA <= 10m)."""

    async def handler(delivery: Delivery) -> str | None:
        try:
            allow_fallback = delivery.attempt >= MAX_ATTEMPTS
            await consumer.handle_message(delivery.body, allow_fallback=allow_fallback)
            return None
        except PermanentError:
            raise
        except (json.JSONDecodeError, UnicodeDecodeError, ValueError, TypeError) as exc:
            raise PermanentError(f"job bao cao hong: {type(exc).__name__}") from exc
        except (PermitDenied, RateLimited):
            # Con luot thu thi tra ve ai.report.retry (2m); lan cuoi da co allow_fallback=True.
            raise
        except httpx.HTTPError as exc:
            log.warning("loi tam khi giao tiep event-svc cho bao cao: %s", exc)
            raise

    return handler
