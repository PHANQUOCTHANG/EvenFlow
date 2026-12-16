"""Hanh trinh dau-cuoi tren stack that: dang nhap -> phong cho -> duoc vao -> chon ve -> giu cho
-> thanh toan sandbox -> ve QR. Khong gia lap endpoint nao; chi dong vai cong thanh toan gui
webhook sandbox (cong sandbox khong tu goi IPN, giong deploy/scripts/demo.sh)."""

from __future__ import annotations

import pytest

from pages import (
    CheckoutPage,
    EventPage,
    LoginPage,
    PaymentPage,
    ResultPage,
    WaitingRoomPage,
)
from support.config import SETTINGS


@pytest.mark.e2e
@pytest.mark.real_stack
def test_UI_030_full_purchase_journey(driver):
    """UI-030 - E2E: dang nhap (demo@eventflow.local) -> trang su kien -> phong cho -> duoc admit
    -> chon 1 ve Standard -> giu cho 10 phut -> thanh toan sandbox -> trang ket qua "Da thanh toan
    thanh cong" co ve dien tu kem ma QR (data-qr-state=ready)."""
    # 1. Dang nhap
    LoginPage(driver).login_as_buyer()

    # 2. Phong cho
    EventPage(driver).open_event().join_waiting_room()
    room = WaitingRoomPage(driver)

    # 3. Duoc vao (ADMITTED) -> tu chuyen sang chon ve
    if room.current_path().startswith("/waiting/"):
        room.wait_admitted_redirect()
    checkout = CheckoutPage(driver)
    checkout.wait_loaded(timeout=30)

    # 4. Chon ve
    checkout.set_quantity(SETTINGS.tier_name, 1)

    # 5. Giu cho 10 phut
    checkout.hold()
    checkout.wait_hold_active()
    assert checkout.countdown_seconds() > 9 * 60
    checkout.continue_to_payment()
    query = driver.execute_script("return window.location.search;")
    assert "orderId=" in query and "holdId=" in query

    # 6. Thanh toan (cong sandbox tra redirect ve trang ket qua)
    payment = PaymentPage(driver)
    payment.wait_loaded()
    payment.fill_recipient("Nguyễn Văn Selenium", "selenium@example.com", "0901234567")
    assert payment.pay_button_text().startswith("Thanh toán ")
    payment.pay(timeout=SETTINGS.payment_timeout)

    # 7. Cong thanh toan gui IPN (sandbox khong tu gui -> test dong vai cong, xem ResultPage)
    result = ResultPage(driver)
    result.send_sandbox_provider_webhook()

    # 8. Ve QR
    result.wait_paid(timeout=SETTINGS.payment_timeout)
    count = result.wait_qr_ready(timeout=SETTINGS.payment_timeout)
    assert count >= 1, "phai co it nhat 1 ve QR"
    assert all(p for p in result.qr_payloads()), "moi ve phai co payload QR da ky tu server"
