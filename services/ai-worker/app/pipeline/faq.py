"""Tang FAQ -- tra loi khong ton mot token nao (L2).

Y tuong quan trong nhat o day khong phai la tiet kiem tien, ma la DO CHINH XAC.

Cac cau hoi pho bien nhat trong phong cho deu hoi ve SO LIEU DONG cua he thong:
vi tri cua toi, con bao lau, con ve khong. LLM khong biet nhung so do, va neu
duoc hoi no se doan -- tao ra cau tra loi nghe rat thuyet phuc nhung sai.

Nen: khop y dinh bang luat, lay so lieu bang tool-call vao he thong that, roi
dien vao template. Nhanh hon, re hon, va dung (BR-A5).
"""

from __future__ import annotations

import logging
import re
from collections.abc import Awaitable, Callable
from dataclasses import dataclass

from app.pipeline.semantic_cache import normalize

log = logging.getLogger(__name__)


@dataclass(frozen=True)
class Intent:
    name: str
    patterns: tuple[str, ...]
    needs_live_data: bool


# Tap y dinh. Rut ra tu log cau hoi that; bo sung sau moi dot mo ban.
INTENTS: tuple[Intent, ...] = (
    Intent("queue_position",
           ("toi dang o vi tri nao", "vi tri nao", "o vi tri nao", "thu tu cua toi", "so may",
            "vi tri cua toi", "bao gio toi luot", "con bao lau", "khi nao toi luot", "cho bao lau"),
           needs_live_data=True),
    Intent("ticket_availability",
           ("con ve khong", "con ve hang", "het ve chua", "con bao nhieu ve"),
           needs_live_data=True),
    Intent("lose_spot",
           ("tat trinh duyet", "mat cho khong", "thoat ra", "refresh", "f5",
            "dong tab", "mat mang", "rot mang"),
           needs_live_data=False),
    Intent("hold_duration",
           ("giu ghe bao lau", "bao nhieu phut de thanh toan", "het gio thanh toan",
            "dem nguoc"),
           needs_live_data=False),
    Intent("max_tickets",
           ("mua toi da", "mua duoc may ve", "gioi han ve"),
           needs_live_data=False),
    Intent("checkin_guide",
           ("check in", "quet ma qr", "vao cong", "giay to tuy than", "mang cccd",
            "kiem tra ve o cong", "mo cua luc may gio"),
           needs_live_data=False),
    Intent("refund_policy",
           ("hoan ve", "tra ve", "doi ve", "huy ve", "hoan tien"),
           needs_live_data=False),
    Intent("payment_failure",
           ("thanh toan that bai", "loi thanh toan", "thanh toan khong thanh cong",
            "bi tu choi the", "sao khong chuyen khoan duoc"),
           needs_live_data=False),
    Intent("payment_methods",
           ("thanh toan bang gi", "phuong thuc thanh toan", "the tin dung", "momo",
            "chuyen khoan"),
           needs_live_data=False),
    Intent("fairness",
           ("vao som co loi khong", "xep hang kieu gi", "co cong bang khong",
            "sao nguoi khac vao truoc"),
           needs_live_data=False),
    Intent("event_info",
           ("dien ra o dau", "dia diem su kien", "khi nao bat dau", "gio mo cua",
            "su kien o dau", "ngay to chuc", "dia chi su kien", "to chuc o dau"),
           needs_live_data=True),
    Intent("multiple_accounts",
           ("dung 2 tai khoan", "mua nhieu tai khoan", "ho nha toi mua", "chong toi mua",
            "2 nick", "nhieu tai khoan"),
           needs_live_data=False),
    Intent("ticket_delivery",
           ("nhan ve o dau", "ve dien tu", "ma qr o dau", "khong thay ve", "tai ve",
            "gui ve qua email", "xem ve da mua"),
           needs_live_data=False),
    Intent("ticket_transfer",
           ("doi ten ve", "nhuong ve", "tang ve", "chuyen ve cho nguoi khac",
            "doi thong tin nguoi mua"),
           needs_live_data=False),
    Intent("otp_issue",
           ("khong nhan duoc otp", "ma otp", "xac thuc otp", "gui lai otp", "otp het han"),
           needs_live_data=False),
)

# Template tinh. Nhung cau nay duoc bien tap boi con nguoi va da duyet -- khong
# de LLM viet lai, vi chung la cam ket cua nen tang voi khach.
STATIC_ANSWERS: dict[str, str] = {
    "lose_spot":
        "Ban khong mat cho. Vi tri cua ban gan voi tai khoan chu khong phai voi "
        "tab trinh duyet. Neu mat mang, he thong van giu cho ban trong 5 phut. "
        "Chi can mo lai trang la thay dung vi tri cu.",
    "hold_duration":
        "Sau khi chon ve, ban co 10 phut de hoan tat thanh toan. Dong ho dem "
        "nguoc lay theo gio may chu, nen ban khong can lo lech gio thiet bi.",
    "max_tickets":
        "Moi tai khoan mua toi da {max_per_identity} ve cho su kien nay. "
        "Gioi han nay tinh gop tren tat ca cac don ban da dat.",
    "refund_policy":
        "Ve da thanh toan khong hoan lai, tru truong hop ban to chuc huy su kien. "
        "Khi do toan bo ve se duoc hoan tu dong ve phuong thuc thanh toan goc.",
    "payment_methods":
        "Ban co the thanh toan bang the noi dia, the quoc te, vi dien tu hoac "
        "chuyen khoan ngan hang.",
    "fairness":
        "Vao som khong co loi the. Tat ca nhung ai vao truoc gio mo ban deu duoc "
        "xao tron ngau nhien tai dung thoi diem mo ban, roi moi cap so thu tu. "
        "Nguoi vao truoc 2 tieng va nguoi vao truoc 2 giay co co hoi nhu nhau.",
    "payment_failure":
        "Neu thanh toan that bai, don hang se duoc giu trong 10 phut de ban thu lai. "
        "Vui long kiem tra han muc the, so du vi hoac doi sang phuong thuc thanh toan khac.",
    "multiple_accounts":
        "He thong gioi han so ve tren moi ca nhan de dam bao cong bang. "
        "Viec dung nhieu tai khoan de gom ve vuot han muc co the bi he thong phat hien "
        "va huy ve theo dieu khoan su dung.",
    "ticket_delivery":
        "Ngay sau khi thanh toan thanh cong, ve dien tu kem ma QR se hien trong muc "
        "Ve cua toi va duoc gui qua email da dang ky.",
    "checkin_guide":
        "Khi toi su kien, ban chi can mo ma QR ve dien tu trong ung dung hoac email "
        "de nhan vien quet check-in. Moi ma QR chi dung duoc mot lan.",
    "ticket_transfer":
        "Ve gan dinh danh nguoi mua de han che phe ve, vi vay he thong khong ho tro "
        "doi ten hoac chuyen nhuong truc tiep. Can ho tro dac biet vui long lien he CSKH.",
    "otp_issue":
        "Neu chua nhan duoc ma OTP qua SMS/email, ban hay cho 60 giay roi bam gui lai, "
        "dong thoi kiem tra muc Spam/Quang cao trong hop thu.",
}

FALLBACK = (
    "Minh chua tra loi duoc cau nay. Ban co the xem thong tin chi tiet o trang "
    "su kien, hoac lien he CSKH de duoc ho tro truc tiep."
)


class FaqMatcher:
    def __init__(self, tools_fetcher: Callable[..., Awaitable[dict]] | None = None) -> None:
        self._compiled = {
            intent.name: re.compile("|".join(re.escape(p) for p in intent.patterns))
            for intent in INTENTS
        }
        self._intents = {i.name: i for i in INTENTS}
        self._tools_fetcher = tools_fetcher

    def detect(self, question: str) -> Intent | None:
        norm = normalize(question)
        for name, rx in self._compiled.items():
            if rx.search(norm):
                return self._intents[name]
        return None

    async def match(self, question: str, event_id: str, queue_token: str, tools) -> str | None:
        """Tra ve cau tra loi FAQ, hoac None de chuyen tiep len LLM."""
        intent = self.detect(question)
        if intent is None:
            return None

        if not intent.needs_live_data:
            template = STATIC_ANSWERS.get(intent.name)
            if template is None:
                return None
            if "{" in template:
                try:
                    cfg = await tools.event_config(event_id)
                    return template.format(**cfg)
                except (KeyError, ValueError, TypeError, AttributeError, RuntimeError) as exc:
                    log.warning("dinh dang template faq that bai: %s", exc)
                    return template
            return template

        # Cau hoi ve so lieu dong -> lay tu he thong that, khong doan (BR-A5).
        if intent.name == "queue_position":
            try:
                pos = await tools.queue_position(event_id, queue_token)
                if pos["state"] == "ADMITTED":
                    return "Da toi luot ban. Hay quay lai tab dat ve de chon ve ngay."
                if pos["state"] == "LOBBY":
                    return ("Ban da o trong phong cho. So thu tu se duoc cap ngau nhien "
                            "dung thoi diem mo ban, nen ban khong can lam gi them.")
                if pos.get("eta_seconds") and pos["eta_seconds"] > 0:
                    return (f"Ban dang o vi tri {pos['rank']:,}. Uoc tinh khoang "
                            f"{pos['eta_seconds'] // 60} phut nua toi luot ban.")
                return (f"Ban dang o vi tri {pos['rank']:,}. He thong chua uoc tinh duoc "
                        f"thoi gian cho, minh se cap nhat ngay khi co.")
            except (RuntimeError, KeyError, ValueError, TypeError) as exc:
                log.warning("goi queue_position that bai: %s", exc)
                return FALLBACK

        if intent.name == "ticket_availability":
            # CO Y khong noi con chinh xac bao nhieu ve (BR-A4): con so chinh xac
            # vua tao tam ly hoang loan, vua giup bot do duoc toc do ban.
            try:
                avail = await tools.availability_bucket(event_id)
                return {
                    "MANY": "Cac hang ve van con nhieu. Ban cu binh tinh cho toi luot.",
                    "FEW": "Mot so hang ve sap het. Khi toi luot, ban nen chon nhanh.",
                    "SOLD_OUT": "Rat tiec, ve da ban het. Ban co the dang ky nhan thong bao "
                                "neu co ve duoc tra lai.",
                }.get(avail, FALLBACK)
            except (RuntimeError, KeyError, ValueError, TypeError) as exc:
                log.warning("goi availability_bucket that bai: %s", exc)
                return FALLBACK

        if intent.name == "event_info":
            try:
                context = await tools.event_context(event_id)
                if context:
                    return f"Thong tin su kien:\n{context}"
                return FALLBACK
            except (RuntimeError, KeyError, ValueError, TypeError) as exc:
                log.warning("goi event_context that bai: %s", exc)
                return FALLBACK

        return None

    def fallback(self, notice: str | None) -> str:
        return f"{FALLBACK}\n\n{notice}" if notice else FALLBACK
