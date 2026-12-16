from __future__ import annotations

from selenium.webdriver.common.by import By

from pages.base_page import BasePage, heading, text_exact


class ResultPage(BasePage):
    """/checkout/[eventId]/result?orderId (order-result-view.tsx, ticket-qr.tsx)."""

    HEADING = heading(1, "Kết quả đơn hàng")
    PAID_BADGE = text_exact("Đã thanh toán thành công")
    TICKETS = (By.XPATH, "//section[@aria-label='Danh sách vé điện tử']")
    QR_READY = (By.CSS_SELECTOR, "section[aria-label='Danh sách vé điện tử'] [data-qr-state='ready'] svg")
    QR_BLOCKS = (By.CSS_SELECTOR, "section[aria-label='Danh sách vé điện tử'] [data-qr-payload]")

    def wait_paid(self, timeout: int) -> None:
        self.visible(self.HEADING, timeout=30)
        # Webhook sandbox -> outbox -> trang thai PAID la bat dong bo; trang tu poll.
        self.visible(self.PAID_BADGE, timeout=timeout)

    def wait_qr_ready(self, timeout: int) -> int:
        self.visible(self.TICKETS, timeout=timeout)
        self.visible(self.QR_READY, timeout=timeout)
        return len(self.driver.find_elements(*self.QR_READY))

    def qr_payloads(self) -> list[str]:
        return [e.get_attribute("data-qr-payload") or "" for e in self.driver.find_elements(*self.QR_BLOCKS)]
