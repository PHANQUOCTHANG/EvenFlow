"""Man hinh War room van hanh (/ops/events/[eventId])."""

from __future__ import annotations

import pytest

from pages import LoginPage, OpsWarRoomPage
from support.config import SETTINGS


@pytest.mark.real_stack
def test_UI_040_ops_war_room_opens_event(driver):
    """UI-040 - War room: tai khoan ops dang nhap -> /ops/events -> chon su kien demo -> trang
    chi tiet hien tieu de su kien, bang ton kho va khu "Dieu khien"."""
    LoginPage(driver).login_as_ops()
    ops = OpsWarRoomPage(driver).open()
    ops.open_event(SETTINGS.event_title)
    ops.visible(ops.TABLE, timeout=30)
    ops.visible(ops.CONTROLS)


@pytest.mark.real_stack
def test_UI_041_ops_route_blocks_anonymous(driver):
    """UI-041 - War room (EP khong dang nhap): mo /ops/events khi chua dang nhap -> hien form
    "Dang nhap", khong lo du lieu van hanh."""
    ops = OpsWarRoomPage(driver).open()
    ops.visible(("xpath", "//h1[normalize-space(.)='Đăng nhập']"), timeout=30)
    assert not ops.is_visible_now(ops.CONTROLS)
