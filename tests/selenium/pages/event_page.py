from __future__ import annotations

from pages.base_page import BasePage, button
from support.config import SETTINGS


class EventPage(BasePage):
    """/events/[slug] - trang chi tiet su kien (SSR), nut vao phong cho."""

    JOIN = button("Vào phòng chờ mua vé")

    def open_event(self, slug: str | None = None) -> EventPage:
        self.open(f"/events/{slug or SETTINGS.event_slug}")
        return self

    def join_waiting_room(self) -> None:
        btn = self.wait_hydrated(self.visible(self.JOIN, timeout=30))
        btn.click()
        # Trang su kien co jitter 0..5 s truoc khi chuyen (chong don cuc) -> cho rong tay.
        self.wait_for_path(r"^/(waiting|checkout)/", timeout=30)
