from __future__ import annotations

import re

from selenium.webdriver.common.by import By

from pages.base_page import BasePage, button, heading, labelled, xpath_literal


class CheckoutPage(BasePage):
    """/checkout/[eventId] - chon ve va giu cho 10 phut (checkout-view.tsx, ticket-tier-card.tsx,
    order-summary.tsx, cancel-hold-dialog.tsx, ui/server-expiry-countdown.tsx)."""

    HEADING = heading(1, "Chọn vé")
    SUMMARY = labelled("Tóm tắt đơn hàng", "section")
    HOLD = button("Giữ vé và thanh toán")
    CONTINUE = button("Tiếp tục thanh toán")
    RESELECT = button("Chọn lại vé")
    CANCEL_HOLD = (By.XPATH, "//button[normalize-space(.)='Huỷ giữ vé' and not(ancestor::dialog)]")
    DIALOG = (By.XPATH, "//dialog[@role='alertdialog']")
    DIALOG_TITLE = (By.XPATH, "//dialog[@role='alertdialog']//h2[normalize-space(.)='Huỷ giữ vé?']")
    DIALOG_KEEP = (By.XPATH, "//dialog[@role='alertdialog']//button[normalize-space(.)='Giữ lại']")
    DIALOG_CONFIRM = (By.XPATH, "//dialog[@role='alertdialog']//button[normalize-space(.)='Huỷ giữ vé']")
    HOLD_COUNTDOWN = (
        By.XPATH,
        "//div[@data-state][.//span[normalize-space(.)='Thời gian giữ vé còn']]//span[contains(@class,'tabular-nums')]",
    )
    # Het han: dong ho (server-expiry-countdown) bi go, tom tat don hien Alert role=alert
    # "Da het thoi gian giu ve" (order-summary.tsx NOTICE.expired) -> chap nhan ca hai cach hien.
    HOLD_EXPIRED_LABEL = (
        By.XPATH,
        "//div[@data-state]//span[normalize-space(.)='Đã hết thời gian giữ vé']"
        " | //section[@aria-label='Tóm tắt đơn hàng']//*[@role='alert'][contains(normalize-space(.), 'Đã hết thời gian giữ vé')]",
    )
    CLOCK_RX = re.compile(r"^\d{2}:\d{2}$")

    def wait_loaded(self, timeout: int | None = None) -> None:
        self.visible(self.HEADING, timeout)

    # ------------------------------------------------------------ hang ve / so luong
    def increase(self, tier: str) -> None:
        self.click(button(f"Tăng số lượng {tier}"))

    def decrease(self, tier: str) -> None:
        self.click(button(f"Giảm số lượng {tier}"))

    def increase_button(self, tier: str):
        return self.visible(button(f"Tăng số lượng {tier}"))

    def decrease_button(self, tier: str):
        return self.visible(button(f"Giảm số lượng {tier}"))

    def quantity(self, tier: str) -> int:
        el = self.visible(labelled(f"Số lượng {tier}"))
        return int(el.text.strip())

    def wait_quantity(self, tier: str, value: int) -> None:
        self.wait().until(lambda d: self.quantity(tier) == value)

    def set_quantity(self, tier: str, value: int) -> None:
        """Dua so luong ve `value` bang nut +/- (checkout-view.tsx chon san hang ve dau tien x1)."""
        self.wait_hydrated(self.increase_button(tier))
        for _ in range(20):
            current = self.quantity(tier)
            if current == value:
                return
            (self.increase if current < value else self.decrease)(tier)
            self.wait_quantity(tier, current + (1 if current < value else -1))
        raise AssertionError(f"khong dua duoc so luong {tier} ve {value}")

    def max_per_order(self, tier: str) -> int:
        """Doc "Toi da N ve" trong the cua hang ve (gioi han do server tinh, BR-O4)."""
        inc = self.increase_button(tier)
        card = inc.find_element(
            By.XPATH, "ancestor::*[.//span[starts-with(normalize-space(.), 'Tối đa')]][1]"
        )
        text = card.find_element(By.XPATH, ".//span[starts-with(normalize-space(.), 'Tối đa')]").text
        m = re.search(r"(\d+)", text)
        assert m, f"khong doc duoc gioi han tu: {text!r}"
        return int(m.group(1))

    def summary_mentions(self, text: str) -> bool:
        loc = (By.XPATH, f"//section[@aria-label='Tóm tắt đơn hàng']//*[contains(normalize-space(.), {xpath_literal(text)})]")
        return self.is_visible_now(loc)

    # ------------------------------------------------------------ giu cho
    def hold(self) -> None:
        self.click(self.HOLD)

    def wait_hold_active(self, timeout: int | None = None) -> str:
        clock = self.visible(self.HOLD_COUNTDOWN, timeout or 30)
        self.wait().until(lambda d: self.CLOCK_RX.match(clock.text.strip()))
        self.visible(self.CONTINUE)
        return clock.text.strip()

    def countdown_seconds(self) -> int:
        mm, ss = self.visible(self.HOLD_COUNTDOWN).text.strip().split(":")
        return int(mm) * 60 + int(ss)

    def summary_alert(self, text: str):
        return (
            By.XPATH,
            f"//section[@aria-label='Tóm tắt đơn hàng']//*[@role='alert'][contains(normalize-space(.), {xpath_literal(text)})]",
        )

    def open_cancel_dialog(self) -> None:
        self.click(self.CANCEL_HOLD)
        self.visible(self.DIALOG_TITLE)

    def cancel_hold(self) -> None:
        self.open_cancel_dialog()
        self.click(self.DIALOG_CONFIRM)
        self.wait_gone(self.DIALOG)

    def continue_to_payment(self) -> None:
        self.click(self.CONTINUE)
        self.wait_for_path(r"^/checkout/[^/]+/payment/?$", timeout=30)
