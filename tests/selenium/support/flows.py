"""Buoc dung chung giua cac test (tien dieu kien). Moi test tu goi -> doc lap voi nhau."""

from __future__ import annotations

from pages import CheckoutPage, EventPage, LoginPage, WaitingRoomPage
from support import api_stub
from support.api_stub import ApiStub
from support.config import SETTINGS


def login_buyer(driver) -> None:
    LoginPage(driver).login_as_buyer()


def enter_checkout_real(driver) -> CheckoutPage:
    """Stack that: dang nhap -> trang su kien -> vao phong cho -> doi ADMITTED -> /checkout."""
    login_buyer(driver)
    EventPage(driver).open_event().join_waiting_room()
    room = WaitingRoomPage(driver)
    if room.current_path().startswith("/waiting/"):
        room.wait_admitted_redirect()
    checkout = CheckoutPage(driver)
    checkout.wait_loaded(timeout=30)
    return checkout


def admitted_queue_stub(stub: ApiStub | None = None, polls_before_admit: int = 1) -> ApiStub:
    """Hang doi gia: join QUEUED -> status QUEUED x n -> ADMITTED. Dung cho test chi quan tam
    man hinh chon ve (khong phu thuoc toc do admit cua stack that)."""
    stub = stub or ApiStub()
    paths = api_stub.queue_paths(SETTINGS.event_id)
    stub.on("POST", paths["join"], api_stub.join_ok(rank=3))
    statuses = [api_stub.queued(3, eta_seconds=10)] * polls_before_admit + [api_stub.admitted()]
    stub.on("GET", paths["status"], *statuses)
    return stub


def enter_checkout_stubbed(driver, stub: ApiStub) -> CheckoutPage:
    """Cai stub (phai truoc moi dieu huong), dang nhap, mo phong cho -> duoc admit gia -> /checkout."""
    stub.install(driver)
    login_buyer(driver)
    room = WaitingRoomPage(driver).open_for()
    room.wait_admitted_redirect(timeout=30)
    checkout = CheckoutPage(driver)
    checkout.wait_loaded(timeout=30)
    return checkout


def release_hold_quietly(checkout: CheckoutPage) -> None:
    """Don dep: tra hold that ve kho de test sau khong bi anh huong. Bo qua moi loi."""
    try:
        if checkout.is_visible_now(checkout.CANCEL_HOLD):
            checkout.cancel_hold()
    except Exception:  # noqa: BLE001, S110 - don dep, khong duoc che loi cua test
        pass
