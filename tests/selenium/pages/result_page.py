from __future__ import annotations

import json
import urllib.parse
import urllib.request

from selenium.webdriver.common.by import By

from pages.base_page import BasePage, heading, text_exact
from support.config import SETTINGS


class ResultPage(BasePage):
    """/checkout/[eventId]/result?orderId (order-result-view.tsx, ticket-qr.tsx)."""

    HEADING = heading(1, "Kết quả đơn hàng")
    PAID_BADGE = text_exact("Đã thanh toán thành công")
    TICKETS = (By.XPATH, "//section[@aria-label='Danh sách vé điện tử']")
    QR_READY = (By.CSS_SELECTOR, "section[aria-label='Danh sách vé điện tử'] [data-qr-state='ready'] svg")
    QR_BLOCKS = (By.CSS_SELECTOR, "section[aria-label='Danh sách vé điện tử'] [data-qr-payload]")

    def send_sandbox_provider_webhook(self) -> dict:
        """Dong vai CONG THANH TOAN gui IPN server-to-server sau khi nguoi mua quay ve.

        SandboxGateway (services/payment/.../gateway/sandbox.go) chi tra redirect ve trang ket qua
        kem payment_id/order_id/provider_txn_id/status; no KHONG tu goi webhook (cong that nhu
        VNPay moi goi). deploy/scripts/demo.sh cung tu POST /v1/payments/webhook/sandbox. Test lam
        dung buoc do voi tham so cong da tra ve tren URL - khong sua trang thai don truc tiep."""
        query = urllib.parse.parse_qs(urllib.parse.urlsplit(self.driver.current_url).query)
        # EV-200: cong sandbox tra kem `amount` tren URL redirect; webhook phai chuyen tiep de server doi chieu
        # so tien voi tong don (thieu amount -> 422). Ban payment cu khong co `amount` thi bo qua khoa nay.
        params = {k: query[k][0] for k in ("provider_txn_id", "order_id", "payment_id", "status", "amount") if k in query}
        missing = {"provider_txn_id", "order_id", "payment_id"} - params.keys()
        assert not missing, f"redirect cua cong sandbox thieu tham so {missing}: {self.driver.current_url}"
        url = f"{SETTINGS.api_base}/v1/payments/webhook/sandbox?{urllib.parse.urlencode(params)}"
        req = urllib.request.Request(url, method="POST", data=b"")
        with urllib.request.urlopen(req, timeout=30) as resp:  # noqa: S310 - URL cau hinh noi bo
            body = resp.read().decode("utf-8", "replace")
            assert resp.status == 200, f"webhook sandbox tra {resp.status}: {body}"
        return json.loads(body) if body.strip().startswith("{") else {"raw": body}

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
