from __future__ import annotations

from selenium.webdriver.common.by import By
from selenium.webdriver.common.keys import Keys

from pages.base_page import BasePage, xpath_literal

_DRAWER = "//*[@role='region'][@aria-label='Bảng điều khiển trợ lý AI']"


class AssistantDrawer(BasePage):
    """Drawer tro ly ao trong phong cho (components/assistant/chat-panel.tsx, faq-chips.tsx)."""

    DRAWER = (By.XPATH, _DRAWER)
    LOG = (By.XPATH, _DRAWER + "//*[@role='log']")
    INPUT = (By.ID, "assistant-user-input")
    SEND = (By.XPATH, _DRAWER + "//button[normalize-space(.)='Gửi']")
    FAQ_GROUP = (By.XPATH, _DRAWER + "//*[@aria-label='Câu hỏi thường gặp']")
    ALERT = (By.XPATH, _DRAWER + "//*[@role='alert']")
    OFF_HEADING = (By.XPATH, _DRAWER + "//h3[normalize-space(.)='Trợ lý AI đang tạm ngưng']")
    FAQ_ONLY_BADGE = (By.XPATH, _DRAWER + "//*[normalize-space(text())='Chỉ FAQ']")
    HOTLINE = (By.XPATH, _DRAWER + "//*[contains(normalize-space(text()), '1900 6868')]")
    QUOTA_EXHAUSTED = (By.XPATH, _DRAWER + "//*[contains(normalize-space(.), 'Bạn đã dùng hết 10 câu hỏi')]")

    def wait_open(self) -> None:
        self.visible(self.DRAWER)

    def quota_locator(self, remaining: int, maximum: int = 10):
        return (By.XPATH, _DRAWER + f"//*[normalize-space(.)={xpath_literal(f'Lượt: {remaining}/{maximum}')}]")

    def wait_quota(self, remaining: int, maximum: int = 10, timeout: int | None = None) -> None:
        self.visible(self.quota_locator(remaining, maximum), timeout)

    def faq_chips(self) -> list[str]:
        chips = self.driver.find_elements(By.XPATH, _DRAWER + "//*[@aria-label='Danh sách gợi ý câu hỏi']//button")
        return [c.text.strip() for c in chips if c.text.strip()]

    def click_chip(self, question: str) -> None:
        self.click((By.XPATH, _DRAWER + f"//button[normalize-space(.)={xpath_literal(question)}]"))

    def log_contains(self, text: str):
        return (By.XPATH, _DRAWER + f"//*[@role='log']//*[contains(normalize-space(.), {xpath_literal(text)})]")

    def message_count(self) -> int:
        return len(self.driver.find_elements(By.XPATH, _DRAWER + "//*[@role='log']/*"))

    def ask(self, question: str) -> None:
        box = self.clickable(self.INPUT)
        self.fill(box, question)
        self.click(self.SEND)

    def set_mode(self, mode: str) -> None:
        self.click(
            (By.XPATH, _DRAWER + f"//*[@aria-label='Chọn nấc suy biến']//button[normalize-space(.)={xpath_literal(mode)}]")
        )

    def close_with_escape(self) -> None:
        self.driver.switch_to.active_element.send_keys(Keys.ESCAPE)
        self.wait_gone(self.DRAWER)
