from __future__ import annotations

from selenium.webdriver.common.by import By

from pages.base_page import BasePage, heading, xpath_literal


class OpsWarRoomPage(BasePage):
    """/ops/events -> /ops/events/[eventId] (war room cua van hanh)."""

    path = "/ops/events"
    CONTROLS = (By.XPATH, "//*[@aria-label='Điều khiển']")
    TABLE = (By.TAG_NAME, "table")

    def open_event(self, title: str) -> None:
        self.click((By.XPATH, f"//a[normalize-space(.)={xpath_literal(title)}]"), timeout=30)
        self.wait_for_path(r"^/ops/events/[^/]+/?$")
        self.visible(heading(1, title))
