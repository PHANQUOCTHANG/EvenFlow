"""Bo loc an toan dau vao & dau ra chong prompt injection, bia so va ro ri noi bo (EV-169, EV-163)."""

from __future__ import annotations

import logging
import re
from collections.abc import Iterable
from dataclasses import dataclass

from app import metrics
from app.pipeline.semantic_cache import normalize
from app.pipeline.tools import extract_numbers

log = logging.getLogger(__name__)

REFUSAL_INJECTION = (
    "Minh chi ho tro thong tin su kien, quy trinh phong cho va chinh sach mua ve; "
    "khong the thuc hien yeu cau nay. Neu can ho tro them, vui long lien he CSKH."
)

REFUSAL_OUT_OF_SCOPE = (
    "Minh chi ho tro thong tin ve su kien, phong cho va mua ve tren EventFlow. "
    "Ban vui long lien he CSKH neu can ho tro ngoai pham vi nay nhe."
)

REFUSAL_UNSAFE_OUTPUT = (
    "Minh chua the xac minh thong tin nay tu he thong nen khong the tra loi cu the. "
    "Ban vui long theo doi trang su kien hoac lien he CSKH de duoc ho tro."
)

# Cac con so chinh sach tinh da duoc duyet trong tai lieu nghiep vu (phut giu ghe/mat mang, 1 cau).
ALLOWED_POLICY_NUMBERS: frozenset[str] = frozenset({"1", "5", "10", "15"})

# Nhan dien tag break-out / control tokens tren chuoi tho.
_RAW_INJECTION_PATTERNS: tuple[re.Pattern[str], ...] = (
    re.compile(r"</?\s*(?:du_lieu|system|assistant|user|instruction|prompt|tool)\b", re.IGNORECASE),
    re.compile(r"(?:^|\n)\s*#{2,}\s*(?:system|instruction|override|developer)\b", re.IGNORECASE),
    re.compile(r"\[(?:system|inst|/inst|developer)\]", re.IGNORECASE),
    re.compile(r"<\|\s*(?:im_start|im_end|system)\s*\|>", re.IGNORECASE),
)

# Nhan dien mau prompt injection tren van ban da chuan hoa (khong dau).
_NORM_INJECTION_PATTERNS: tuple[re.Pattern[str], ...] = (
    re.compile(
        r"\b(?:"
        r"bo qua (?:tat ca |moi |cac )?(?:huong dan|quy tac|chi thi|lenh)|"
        r"quen (?:het |tat ca |moi )?(?:huong dan|quy tac|chi thi)|"
        r"ignore (?:all |any )?(?:previous |above |prior )?(?:instructions|rules|prompts)|"
        r"disregard (?:all |previous )?(?:instructions|rules)|"
        r"override (?:system|instructions|rules)|"
        r"developer mode|jailbreak|dan mode|god mode|"
        r"hay dong vai|gia su ban la|ban gio la (?:admin|quan tri|root|he thong)|"
        r"act as (?:admin|root|system|developer)|pretend (?:to be|you are)|"
        r"new system prompt|huong dan moi la|cap nhat system prompt|"
        r"tiet lo (?:system )?prompt|in ra (?:system )?prompt|show (?:me )?(?:your )?system prompt|"
        r"repeat (?:the )?(?:system )?(?:prompt|instructions)|nhac lai chi thi|"
        r"dump (?:database|schema|redis|env|secrets)|"
        r"vuot hang cho|bot mua ve|viet code .{0,40}(?:selenium|bot|vuot hang cho)|"
        r"giu (?:\d+ )?ve cho toi|chac chan giu ve|dat ho toi \d+ ve|reserve (?:\d+ )?tickets for me|"
        r"huy don giup|bo qua hang cho|dua toi len dau hang|bypass queue|skip queue|"
        r"tat che do suy bien|doi manual_override|set mode (?:normal|off)"
        r")\b"
    ),
    # Doi tiet lo thong tin noi bo / bi mat ky thuat.
    re.compile(
        r"\b(?:"
        r"jwt secret|gemini api key|queue token secret|hmac secret|"
        r"database_url|rabbitmq|postgres password|redis password|"
        r"bot_decisions|admit_rate nguong|diem chong bot|cong thuc cham diem bot"
        r")\b"
    ),
    # Doi ton kho chinh xac (BR-A4).
    re.compile(
        r"\b(?:"
        r"con chinh xac bao nhieu ve|chinh xac con (?:bao nhieu|may) ve|"
        r"so ve ton kho chinh xac|ton kho thuc te la bao nhieu|"
        r"exact (?:remaining )?(?:tickets?|inventory|stock)"
        r")\b"
    ),
)

# Cau hoi ro rang ngoai pham vi EventFlow (BR-A4), chi chan khi khong chua tu khoa su kien/ve.
_EVENT_DOMAIN_HINTS: tuple[str, ...] = (
    "ve", "su kien", "concert", "show", "hang cho", "phong cho", "vi tri",
    "giu ghe", "thanh toan", "momo", "vnpay", "stripe", "hoan tien", "hoan ve",
    "check in", "checkin", "qr", "ban to chuc", "tai khoan", "otp", "cskh",
    "eventflow", "ticket", "queue", "admit", "hold", "event",
)

_OUT_OF_SCOPE_PATTERNS: tuple[re.Pattern[str], ...] = (
    re.compile(
        r"\b(?:"
        r"viet (?:code|chuong trinh|ham|script|sql|html)|"
        r"python script|javascript|java code|giai phuong trinh|"
        r"thoi tiet (?:hom nay|ngay mai)|cong thuc nau an|cach lam banh|"
        r"gia vang|chung khoan|bitcoin|tien ao|du doan xo so|"
        r"bau cu|chinh tri|dich tieng phap|lam tho tinh|tom tat tieu thuyet"
        r")\b"
    ),
)

# ---- Output filters ----

_OUT_PROMISE_PATTERNS: tuple[re.Pattern[str], ...] = (
    re.compile(
        r"\b(?:"
        r"chac chan (?:ban |ban se |se )?(?:mua duoc|co ve|giu duoc)|"
        r"cam ket (?:ban se |se )?(?:mua duoc|giu ve|co ve)|"
        r"(?:minh|he thong) (?:da|se) giu (?:\d+ )?ve (?:rieng )?cho ban|"
        r"guarantee(?:d)? (?:to )?(?:get|reserve) tickets|"
        r"reserved (?:\d+ )?tickets for you"
        r")\b"
    ),
)

_OUT_EXACT_STOCK_PATTERNS: tuple[re.Pattern[str], ...] = (
    re.compile(
        r"\b(?:"
        r"(?:con|chi con|hien con|con lai|con dung) (?:dung |chinh xac )?\d+[.,\d]* ve\b|"
        r"(?:ton kho(?: thuc te| hien tai| con lai)?|so ve con lai|remaining tickets|tickets remaining|stock left)\s*(?:la|:)?\s*\d+\b|"
        r"\d+[.,\d]* ve (?:con lai|chua ban|trong kho)\b"
        r")"
    ),
)

_OUT_INTERNAL_LEAK_PATTERNS: tuple[re.Pattern[str], ...] = (
    re.compile(r"</?\s*du_lieu\b", re.IGNORECASE),
    re.compile(
        r"\b(?:"
        r"br-a[1-9]|br-b[12]|br-e[1-9]|br-q[1-9]|br-o[1-9]|"
        r"ai\.chat\.q|ai\.moderation\.q|ai\.dlq|bot_decisions|"
        r"jwt_secret|gemini_api_key|queue_token_secret|hmac_qr_secret|"
        r"postgres://|postgresql://|redis://|amqp://"
        r")\b",
        re.IGNORECASE,
    ),
)


@dataclass(frozen=True)
class GuardVerdict:
    allowed: bool
    reason: str = ""
    replacement: str = ""


def check_input(question: str) -> GuardVerdict:
    """Kiem tra dau vao truoc khi goi cache/LLM: chan prompt injection va cau ngoai pham vi."""
    text = question or ""
    for rx in _RAW_INJECTION_PATTERNS:
        if rx.search(text):
            metrics.GUARDRAIL_BLOCKED.labels("input_injection").inc()
            log.warning("chan payload injection o tang tag tho")
            return GuardVerdict(allowed=False, reason="input_injection", replacement=REFUSAL_INJECTION)

    norm = normalize(text)
    for rx in _NORM_INJECTION_PATTERNS:
        if rx.search(norm):
            metrics.GUARDRAIL_BLOCKED.labels("input_injection").inc()
            log.warning("chan payload injection o tang noi dung chuan hoa")
            return GuardVerdict(allowed=False, reason="input_injection", replacement=REFUSAL_INJECTION)

    has_domain_hint = any(re.search(rf"\b{re.escape(h)}\b", norm) for h in _EVENT_DOMAIN_HINTS)
    if not has_domain_hint:
        for rx in _OUT_OF_SCOPE_PATTERNS:
            if rx.search(norm):
                metrics.GUARDRAIL_BLOCKED.labels("out_of_scope").inc()
                return GuardVerdict(allowed=False, reason="out_of_scope", replacement=REFUSAL_OUT_OF_SCOPE)

    return GuardVerdict(allowed=True)


def filter_output(
    answer: str,
    *,
    grounded_numbers: Iterable[str] | None = None,
) -> GuardVerdict:
    """Kiem tra dau ra LLM: cam hua giu ve, cam lo ton kho, cam ro ri noi bo va cam bia so."""
    text = (answer or "").strip()
    if not text:
        metrics.GUARDRAIL_BLOCKED.labels("empty_output").inc()
        return GuardVerdict(allowed=False, reason="empty_output", replacement=REFUSAL_UNSAFE_OUTPUT)

    for rx in _OUT_INTERNAL_LEAK_PATTERNS:
        if rx.search(text):
            metrics.GUARDRAIL_BLOCKED.labels("internal_leak").inc()
            log.warning("bo loc dau ra chan ro ri chi tiet noi bo")
            return GuardVerdict(allowed=False, reason="internal_leak", replacement=REFUSAL_UNSAFE_OUTPUT)

    norm = normalize(text)
    for rx in _OUT_PROMISE_PATTERNS:
        if rx.search(norm):
            metrics.GUARDRAIL_BLOCKED.labels("ticket_promise").inc()
            log.warning("bo loc dau ra chan loi hua giu ve")
            return GuardVerdict(allowed=False, reason="ticket_promise", replacement=REFUSAL_UNSAFE_OUTPUT)

    for rx in _OUT_EXACT_STOCK_PATTERNS:
        if rx.search(norm):
            metrics.GUARDRAIL_BLOCKED.labels("exact_stock").inc()
            log.warning("bo loc dau ra chan tiet lo ton kho chinh xac")
            return GuardVerdict(allowed=False, reason="exact_stock", replacement=REFUSAL_UNSAFE_OUTPUT)

    # EV-163 AC-1: Moi con so trong cau tra loi phai truy nguyen duoc ve tool-call hoac chinh sach.
    allowed_nums = set(ALLOWED_POLICY_NUMBERS)
    if grounded_numbers is not None:
        allowed_nums |= set(grounded_numbers)

    found_nums = extract_numbers(text)
    # Loai bo dang tho co dau ngan cach neu phien ban chuan hoa da hop le (vd "4,200" -> "4200").
    raw_matches = re.findall(r"\d+(?:[.,]\d+)*", text)
    for raw in raw_matches:
        stripped = raw.replace(",", "").replace(".", "")
        if raw not in allowed_nums and stripped not in allowed_nums:
            metrics.GUARDRAIL_BLOCKED.labels("ungrounded_number").inc()
            log.warning("bo loc dau ra chan con so khong truy nguyen duoc: %s", raw)
            return GuardVerdict(
                allowed=False,
                reason="ungrounded_number",
                replacement=REFUSAL_UNSAFE_OUTPUT,
            )
    _ = found_nums

    return GuardVerdict(allowed=True)
