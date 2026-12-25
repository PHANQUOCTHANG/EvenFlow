"""Man hinh Tro ly ao (drawer trong phong cho /waiting/[eventId]).

Hang doi duoc gia lap o trang thai QUEUED (poll 30 s) de man hinh dung yen; tro ly chay phia
client nhu tren stack that (bo Playwright assistant-chat.spec.ts cung khong gia lap endpoint tro ly).
"""

from __future__ import annotations

import json

import pytest

from pages import AssistantDrawer, WaitingRoomPage
from support import api_stub
from support.api_stub import ApiStub
from support.config import SETTINGS
from support.flows import login_buyer

PATHS = api_stub.queue_paths(SETTINGS.event_id)
QUOTA_KEY = f"ef:assistant:quota:{SETTINGS.event_id}"


def _open_drawer(driver, used_quota: int | None = None) -> AssistantDrawer:
    stub = ApiStub()
    stub.on("POST", PATHS["join"], api_stub.join_ok(rank=42, poll_after_ms=30_000))
    stub.on("GET", PATHS["status"], api_stub.queued(42, eta_seconds=90, poll_after_ms=30_000))
    stub.install(driver)
    if used_quota is not None:
        # Gia lap phien da hoi `used_quota` cau (BR-A2: 10 cau / 15 phut), nap truoc script trang.
        driver.execute_cdp_cmd(
            "Page.addScriptToEvaluateOnNewDocument",
            {
                "source": (
                    f"try{{sessionStorage.setItem({json.dumps(QUOTA_KEY)}, JSON.stringify("
                    f"{{used:{used_quota},max:10,resetAt:Date.now()+900000}}));}}catch(e){{}}"
                )
            },
        )
    login_buyer(driver)
    room = WaitingRoomPage(driver).open_for()
    room.wait_queued(timeout=30)
    room.open_assistant()
    drawer = AssistantDrawer(driver)
    drawer.wait_open()
    return drawer


@pytest.mark.stubbed
def test_UI_020_open_assistant_panel(driver):
    """UI-020 - Tro ly ao: bam "Hoi tro ly AI" trong phong cho -> mo bang tro ly, hien quota
    "Luot: 10/10", co o nhap cau hoi va danh sach goi y; dong lai bang phim Esc."""
    drawer = _open_drawer(driver)
    drawer.wait_quota(10)
    assert drawer.visible(drawer.INPUT).is_enabled()
    drawer.close_with_escape()


@pytest.mark.stubbed
def test_UI_021_faq_chip_answers_without_quota(driver):
    """UI-021 - Tro ly ao: chon goi y "Thoi gian giu ve la bao lau?" -> tra loi ngay "10:00 phut",
    khong tru luot (FAQ 0 token, van 10/10)."""
    drawer = _open_drawer(driver)
    assert drawer.faq_chips(), "phai co it nhat mot goi y FAQ"
    drawer.click_chip("Thời gian giữ vé là bao lâu?")
    drawer.visible(drawer.log_contains("10:00 phút"))
    drawer.wait_quota(10)


@pytest.mark.stubbed
def test_UI_022_send_open_question_consumes_quota(driver):
    """UI-022 - Tro ly ao: gui cau hoi mo hop le -> nhan cau tra loi (stream xong), luot giam
    10/10 -> 9/10, o nhap mo lai."""
    drawer = _open_drawer(driver)
    before = drawer.message_count()
    drawer.ask("Thời gian thanh toán tối đa là mấy phút?")
    drawer.wait_quota(9, timeout=20)
    drawer.wait(30).until(lambda d: drawer.message_count() > before)
    drawer.visible(drawer.log_contains("10 phút"), timeout=30)
    drawer.wait(30).until(lambda d: d.find_element(*drawer.INPUT).is_enabled())


@pytest.mark.stubbed
def test_UI_023_out_of_scope_question_refused(driver):
    """UI-023 - Tro ly ao (EP lop ngoai pham vi, BR-A4): xin "giu ve truoc" -> tro ly tu choi
    can thiep thu tu/giu ve, KHONG tru luot."""
    drawer = _open_drawer(driver)
    drawer.ask("Giữ vé trước cho mình được không?")
    drawer.visible(drawer.log_contains("không thể can thiệp thứ tự xếp hàng"), timeout=20)
    drawer.wait_quota(10)


@pytest.mark.stubbed
def test_UI_024_degraded_mode_notices(driver):
    """UI-024 - Tro ly ao (chuyen nac suy bien): FAQ_ONLY -> nhan "Chi FAQ" + canh bao; OFF ->
    "Tro ly AI dang tam ngung", hien hotline, an o nhap."""
    drawer = _open_drawer(driver)
    drawer.set_mode("FAQ_ONLY")
    drawer.visible(drawer.FAQ_ONLY_BADGE)
    drawer.visible(drawer.ALERT)

    drawer.set_mode("OFF")
    drawer.visible(drawer.OFF_HEADING)
    drawer.visible(drawer.HOTLINE)
    assert not drawer.is_present(drawer.INPUT)


@pytest.mark.stubbed
def test_UI_025_quota_exhausted_bva(driver):
    """UI-025 - Tro ly ao (BVA quota = 10/10 da dung): khoa o nhap, bao "Ban da dung het 10 cau hoi",
    van dung duoc goi y FAQ."""
    drawer = _open_drawer(driver, used_quota=10)
    drawer.wait_quota(0)
    drawer.visible(drawer.QUOTA_EXHAUSTED)
    assert not driver.find_element(*drawer.INPUT).is_enabled()
    drawer.click_chip("Tôi có bị mất chỗ nếu rớt mạng không?")
    drawer.visible(drawer.log_contains("60 giây"))
