from __future__ import annotations

from selenium.webdriver.common.by import By

from pages.base_page import BasePage, heading, xpath_literal


class OpsWarRoomPage(BasePage):
    """/ops/events -> /ops/events/[eventId] (war room cua van hanh)."""

    path = "/ops/events"
    # Tuong duong getByRole("region", { name: "Điều khiển" }): ten vung lay tu aria-labelledby -> h2
    # (ops-war-room.tsx), khong co aria-label truc tiep.
    CONTROLS = (
        By.XPATH,
        "//section[@aria-label='Điều khiển' or @aria-labelledby=//h2[normalize-space(.)='Điều khiển']/@id]",
    )
    TABLE = (By.TAG_NAME, "table")

    def open_event(self, title: str) -> None:
        # Ten link = tieu de + nhan trang thai ("Dang mo ban") -> khop span tieu de ben trong link.
        self.click((By.XPATH, f"//a[.//span[normalize-space(.)={xpath_literal(title)}]]"), timeout=30)
        self.wait_for_path(r"^/ops/events/[^/]+/?$")
        self.visible(heading(1, title))
