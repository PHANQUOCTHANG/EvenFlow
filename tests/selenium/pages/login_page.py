from __future__ import annotations

from selenium.webdriver.common.by import By

from pages.base_page import BasePage, button
from support.config import SETTINGS


class LoginPage(BasePage):
    """/auth/sign-in (components/auth/LoginForm.tsx)."""

    path = "/auth/sign-in"
    IDENTIFIER = (By.ID, "login-identifier")
    PASSWORD = (By.ID, "login-password")
    SUBMIT = (By.XPATH, "//form//button[@type='submit'][normalize-space(.)='Đăng nhập']")

    def login(self, email: str, password: str, expect_path: str = r"^/events/?$") -> None:
        self.open()
        identifier = self.wait_hydrated(self.visible(self.IDENTIFIER))
        self.fill(identifier, email)
        self.fill(self.visible(self.PASSWORD), password)
        submit = self.driver.find_elements(*self.SUBMIT)
        (submit[0] if submit else self.clickable(button("Đăng nhập"))).click()
        self.wait_for_path(expect_path, timeout=max(self.timeout, 30))

    def login_as_buyer(self) -> None:
        self.login(SETTINGS.buyer_email, SETTINGS.password)

    def login_as_ops(self) -> None:
        self.login(SETTINGS.ops_email, SETTINGS.password, expect_path=r"^/(events|ops)")
