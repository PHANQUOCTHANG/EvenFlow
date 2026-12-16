"""Man hinh Chon ve & Giu cho 10 phut (/checkout/[eventId])."""

from __future__ import annotations

import pytest

from support import api_stub
from support.config import SETTINGS
from support.flows import (
    admitted_queue_stub,
    enter_checkout_real,
    enter_checkout_stubbed,
    release_hold_quietly,
)

TIER = SETTINGS.tier_name
HOLDS = api_stub.queue_paths(SETTINGS.event_id)["holds"]


@pytest.mark.real_stack
def test_UI_010_select_tier_updates_summary(driver):
    """UI-010 - Chon ve: chon 1 ve hang Standard -> so luong = 1, tom tat don hang hien hang ve,
    nut "Giu ve va thanh toan" bat duoc. Thiet ke (checkout-view.tsx): vao trang hang ve dau tien
    (Standard) duoc chon san x1 -> giam ve 0 truoc de co trang thai "chua chon ve"."""
    checkout = enter_checkout_real(driver)
    assert checkout.quantity(TIER) == 1, "mac dinh chon san hang ve dau tien x1"
    checkout.set_quantity(TIER, 0)
    assert not checkout.summary_mentions(TIER), "so luong 0 thi tom tat khong con hang ve"
    hold_buttons = [b for b in driver.find_elements(*checkout.HOLD) if b.is_displayed()]
    assert hold_buttons and all(not b.is_enabled() for b in hold_buttons), "chua chon ve thi nut giu phai tat"

    checkout.increase(TIER)
    checkout.wait_quantity(TIER, 1)

    assert checkout.summary_mentions(TIER)
    assert checkout.clickable(checkout.HOLD).is_enabled()


@pytest.mark.real_stack
def test_UI_011_quantity_limits_bva(driver):
    """UI-011 - Chon ve (BVA): so luong trong [0, N] voi N = "Toi da N ve" do server tinh.
    Kiem cac bien 0 (nut giam tat), 1, N-1, N (nut tang tat), va khong vuot N+1."""
    checkout = enter_checkout_real(driver)
    limit = checkout.max_per_order(TIER)
    assert limit >= 1

    # Bien duoi: 0 -> nut giam bi khoa (trang chon san x1 -> giam ve 0).
    checkout.set_quantity(TIER, 0)
    assert checkout.quantity(TIER) == 0
    assert not checkout.decrease_button(TIER).is_enabled()

    checkout.increase(TIER)
    checkout.wait_quantity(TIER, 1)
    assert checkout.decrease_button(TIER).is_enabled()

    for expected in range(2, limit + 1):
        checkout.increase(TIER)
        checkout.wait_quantity(TIER, expected)

    # Bien tren: N -> nut tang bi khoa, bam them (N+1) khong doi gia tri.
    assert not checkout.increase_button(TIER).is_enabled()
    driver.execute_script("arguments[0].click();", checkout.increase_button(TIER))
    assert checkout.quantity(TIER) == limit

    # N-1
    checkout.decrease(TIER)
    checkout.wait_quantity(TIER, limit - 1)
    assert checkout.increase_button(TIER).is_enabled()


@pytest.mark.real_stack
def test_UI_012_hold_shows_10_minute_countdown(driver):
    """UI-012 - Giu cho: bam "Giu ve va thanh toan" -> hold that 10 phut, dong ho mm:ss hien
    (<= 10:00, > 09:00) va dem nguoc; nut "Tiep tuc thanh toan" xuat hien."""
    checkout = enter_checkout_real(driver)
    try:
        checkout.set_quantity(TIER, 1)
        checkout.hold()
        checkout.wait_hold_active()

        first = checkout.countdown_seconds()
        assert 9 * 60 < first <= 10 * 60, f"TTL giu cho phai ~10 phut (seed HOLD_TTL_SECONDS=600), nhan {first}s"
        checkout.wait(5).until(lambda d: checkout.countdown_seconds() < first)
    finally:
        release_hold_quietly(checkout)


@pytest.mark.real_stack
def test_UI_013_cancel_hold_with_confirmation(driver):
    """UI-013 - Giu cho: "Huy giu ve" mo hop thoai xac nhan; "Giu lai" dong hop thoai va van
    giu ve; xac nhan "Huy giu ve" tra ve kho, dong ho bien mat, quay lai "Giu ve va thanh toan"."""
    checkout = enter_checkout_real(driver)
    try:
        checkout.set_quantity(TIER, 1)
        checkout.hold()
        checkout.wait_hold_active()

        checkout.open_cancel_dialog()
        checkout.click(checkout.DIALOG_KEEP)
        checkout.wait_gone(checkout.DIALOG)
        assert checkout.is_visible_now(checkout.HOLD_COUNTDOWN), "bam Giu lai thi hold van con"

        checkout.cancel_hold()
        checkout.wait_gone(checkout.HOLD_COUNTDOWN, timeout=20)
        checkout.visible(checkout.HOLD)
    finally:
        release_hold_quietly(checkout)


@pytest.mark.stubbed
def test_UI_014_hold_expiry_message(driver):
    """UI-014 - Giu cho (chuyen trang thai active -> expired): hold co han 6 giay; khi dong ho ve 0
    hien "Da het thoi gian giu ve", an "Tiep tuc thanh toan", nut doi thanh "Chon lai ve"."""
    stub = admitted_queue_stub()
    stub.on("POST", HOLDS, api_stub.hold_created(expires_in_ms=6_000))
    checkout = enter_checkout_stubbed(driver, stub)

    checkout.set_quantity(TIER, 1)
    checkout.hold()
    checkout.wait_hold_active()

    checkout.visible(checkout.HOLD_EXPIRED_LABEL, timeout=20)
    checkout.visible(checkout.RESELECT)
    assert not checkout.is_visible_now(checkout.CONTINUE), "het han thi khong duoc moi thanh toan tiep"


@pytest.mark.stubbed
def test_UI_015_hold_sold_out_conflict(driver):
    """UI-015 - Giu cho (bang quyet dinh, phan hoi 409): hang ve vua het khi bam giu ->
    bao "Phan ve ban chon vua duoc nguoi khac mua het", khong sang trang thanh toan."""
    stub = admitted_queue_stub()
    stub.on("POST", HOLDS, api_stub.problem(409, "Conflict", "sold out"))
    checkout = enter_checkout_stubbed(driver, stub)

    checkout.set_quantity(TIER, 1)
    checkout.hold()

    checkout.visible(checkout.summary_alert("vừa được người khác mua hết"), timeout=20)
    assert not checkout.is_visible_now(checkout.CONTINUE)
    assert checkout.current_path().rstrip("/") == f"/checkout/{SETTINGS.event_id}"
