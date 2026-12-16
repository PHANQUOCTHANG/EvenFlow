from __future__ import annotations

from selenium.webdriver.common.by import By

from pages.base_page import BasePage, button_starting, heading


class PaymentPage(BasePage):
    """/checkout/[eventId]/payment?orderId&holdId (payment-handoff-view.tsx) - cong sandbox."""

    HEADING = heading(1, "Thanh toán đơn hàng")
    FORM = (By.ID, "payment-form")
    PAY = (By.XPATH, "//button[starts-with(normalize-space(.), 'Thanh toán ') and not(ancestor::h1)]")

    def wait_loaded(self) -> None:
        self.visible(self.HEADING, timeout=30)
        self.wait_hydrated(self.visible(self.FORM))

    def fill_recipient(self, name: str, email: str, phone: str) -> None:
        self.fill(self.input_by_label("Họ và tên người nhận"), name)
        self.fill(self.input_by_label("Email nhận vé điện tử"), email)
        self.fill(self.input_by_label("Số điện thoại liên hệ"), phone)

    def pay_button_text(self) -> str:
        return self.visible(button_starting("Thanh toán ")).text.strip()

    def pay(self, timeout: int = 60) -> None:
        self.click(self.PAY)
        self.wait_for_path(r"^/checkout/[^/]+/result/?$", timeout=timeout)
