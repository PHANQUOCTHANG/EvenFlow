"""Man hinh Phong cho ao (/waiting/[eventId])."""

from __future__ import annotations

import pytest

from pages import EventPage, WaitingRoomPage
from support import api_stub
from support.api_stub import ApiStub, stub_calls
from support.config import SETTINGS
from support.flows import admitted_queue_stub, login_buyer

PATHS = api_stub.queue_paths(SETTINGS.event_id)


@pytest.mark.real_stack
def test_UI_001_join_waiting_room_from_event_page(driver):
    """UI-001 - Phong cho ao: nguoi mua da dang nhap bam "Vao phong cho mua ve" tren trang su kien
    -> duoc dua vao phong cho, thay so thu tu (hoac duoc admit ngay sang trang chon ve)."""
    login_buyer(driver)
    EventPage(driver).open_event().join_waiting_room()
    room = WaitingRoomPage(driver)

    room.wait(SETTINGS.admit_timeout).until(
        lambda d: room.current_path().startswith("/checkout/") or room.is_visible_now(room.RANK_LABEL)
    )
    if room.current_path().startswith("/waiting/"):
        assert room.is_visible_now(room.POSITION_REGION)
        assert not room.is_visible_now(room.alert_with("Không thể vào phòng chờ"))


@pytest.mark.real_stack
def test_UI_002_waiting_room_requires_sign_in(driver):
    """UI-002 - Phong cho ao: chua dang nhap mo thang /waiting/{id} -> bao can dang nhap,
    co lien ket Dang nhap, khong cap so thu tu (lop tuong duong khong hop le)."""
    room = WaitingRoomPage(driver).open_for()
    room.visible(room.alert_with("Bạn cần đăng nhập"), timeout=30)
    assert room.is_visible_now(
        ("xpath", "//*[@role='alert']//a[@href='/auth/sign-in']")
    ), "phai co lien ket toi trang dang nhap"
    assert not room.is_visible_now(room.RANK_LABEL)


@pytest.mark.stubbed
def test_UI_003_position_and_eta_shown(driver):
    """UI-003 - Phong cho ao: trang thai QUEUED hien "So thu tu cua ban" = 42 va thoi gian uoc
    tinh do server cung cap (khong tu suy ra tu rank)."""
    stub = ApiStub()
    stub.on("POST", PATHS["join"], api_stub.join_ok(rank=42, poll_after_ms=30_000))
    stub.on("GET", PATHS["status"], api_stub.queued(42, eta_seconds=90, poll_after_ms=30_000))
    stub.install(driver)
    login_buyer(driver)

    room = WaitingRoomPage(driver).open_for()
    room.wait_queued(timeout=30)
    room.wait_rank(42)
    eta = room.visible(room.ETA).text
    assert "Thời gian ước tính: ~" in eta, f"ETA phai la con so tu server, nhan: {eta!r}"


@pytest.mark.stubbed
def test_UI_004_polling_updates_position(driver):
    """UI-004 - Phong cho ao: trang tu poll /queue/status theo poll_after_ms (3,5 s), so thu tu
    cap nhat 42 -> 7 ma khong can tai lai trang."""
    stub = ApiStub()
    stub.on("POST", PATHS["join"], api_stub.join_ok(rank=42))
    stub.on("GET", PATHS["status"], api_stub.queued(42, eta_seconds=90), api_stub.queued(7, eta_seconds=20))
    stub.install(driver)
    login_buyer(driver)

    room = WaitingRoomPage(driver).open_for()
    room.wait_rank(42, timeout=30)
    nav_marker = driver.execute_script("window.__noReload = 1; return window.__noReload;")
    room.wait_rank(7, timeout=20)

    assert driver.execute_script("return window.__noReload;") == nav_marker, "trang khong duoc tai lai"
    polls = [c for c in stub_calls(driver) if "/queue/status" in c["url"]]
    assert len(polls) >= 2, f"phai poll it nhat 2 lan, thuc te {len(polls)}"


@pytest.mark.stubbed
def test_UI_005_admitted_redirects_to_checkout(driver):
    """UI-005 - Phong cho ao: chuyen trang thai QUEUED -> ADMITTED thi tu dong chuyen sang
    trang Chon ve /checkout/{eventId} (khong can bam gi)."""
    admitted_queue_stub(polls_before_admit=1).install(driver)
    login_buyer(driver)

    room = WaitingRoomPage(driver).open_for()
    room.wait_admitted_redirect(timeout=30)
    assert room.current_path().rstrip("/") == f"/checkout/{SETTINGS.event_id}"


@pytest.mark.stubbed
def test_UI_006_sold_out_message(driver):
    """UI-006 - Phong cho ao: server bao SOLD_OUT -> hien "Da het ve", khong chuyen sang
    trang thanh toan (BR-Q6)."""
    stub = ApiStub()
    stub.on("POST", PATHS["join"], api_stub.join_ok(rank=42))
    stub.on("GET", PATHS["status"], api_stub.sold_out())
    stub.install(driver)
    login_buyer(driver)

    room = WaitingRoomPage(driver).open_for()
    room.visible(room.status_title("Đã hết vé"), timeout=30)
    room.visible(("xpath", "//*[contains(normalize-space(.), 'Không còn ai được đưa vào thanh toán')]"))
    assert room.current_path().startswith("/waiting/"), "het ve thi khong duoc vao checkout"
