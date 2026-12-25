from __future__ import annotations

from selenium.webdriver.common.by import By

from pages.base_page import BasePage, button, labelled, text_contains, xpath_literal
from support.config import SETTINGS


class WaitingRoomPage(BasePage):
    """/waiting/[eventId] (components/queue/waiting-room.tsx, queue-status-panel.tsx)."""

    POSITION_REGION = labelled("Thông tin vị trí hàng đợi", "section")
    RANK_LABEL = text_contains("Số thứ tự của bạn")
    ETA = text_contains("Thời gian ước tính")
    OPEN_ASSISTANT = button("Mở trợ lý ảo AI")
    ALERT = (By.XPATH, "//*[@role='alert']")

    def open_for(self, event_id: str | None = None) -> WaitingRoomPage:
        self.open(f"/waiting/{event_id or SETTINGS.event_id}")
        return self

    def wait_queued(self, timeout: int | None = None) -> None:
        self.visible(self.POSITION_REGION, timeout)
        self.visible(self.RANK_LABEL, timeout)

    def rank_shown(self, rank: int) -> bool:
        loc = (
            By.XPATH,
            f"//section[@aria-label='Thông tin vị trí hàng đợi']//*[normalize-space(text())={xpath_literal(str(rank))}]",
        )
        return self.is_visible_now(loc)

    def wait_rank(self, rank: int, timeout: int | None = None) -> None:
        self.wait(timeout).until(lambda d: self.rank_shown(rank))

    def status_title(self, title: str):
        """Tieu de h2 cua QueueStatusPanel (cac trang thai SOLD_OUT, EXPIRED...)."""
        return (By.XPATH, f"//section[@aria-label='Thông tin vị trí hàng đợi']//h2[normalize-space(.)={xpath_literal(title)}]")

    def alert_with(self, text: str):
        return (By.XPATH, f"//*[@role='alert'][contains(normalize-space(.), {xpath_literal(text)})]")

    def wait_admitted_redirect(self, timeout: int | None = None) -> None:
        self.wait_for_path(r"^/checkout/[^/]+/?$", timeout or SETTINGS.admit_timeout)

    def open_assistant(self) -> None:
        self.click(self.OPEN_ASSISTANT)
