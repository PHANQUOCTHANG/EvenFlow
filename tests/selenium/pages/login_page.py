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
    # lib/device.ts: dinh danh thiet bi ngau nhien luu o localStorage["ef:device-id"]. Moi test mo
    # mot profile Chrome moi -> moi lan dang nhap la "thiet bi moi"; identity gioi han 5 thiet bi
    # (domain.MaxDevicesPerIdentity, EV-113) -> tu lan thu 6 bi 429 too-many-devices. Ghim mot id
    # co dinh cho ca bo Selenium = mot "may" (nhu nguoi dung dang nhap lai tren cung trinh duyet).
    DEVICE_KEY = "ef:device-id"
    DEVICE_ID = "selenium-ui-suite-device-0001"

    def login(self, email: str, password: str, expect_path: str = r"^/events/?$") -> None:
        self.open()
        identifier = self.wait_hydrated(self.visible(self.IDENTIFIER))
        self.driver.execute_script(
            "window.localStorage.setItem(arguments[0], arguments[1]);", self.DEVICE_KEY, self.DEVICE_ID
        )
        self.fill(identifier, email)
        self.fill(self.visible(self.PASSWORD), password)
        submit = self.driver.find_elements(*self.SUBMIT)
        (submit[0] if submit else self.clickable(button("Đăng nhập"))).click()
        self.wait_for_path(expect_path, timeout=max(self.timeout, 30))

    def login_as_buyer(self) -> None:
        self.login(SETTINGS.buyer_email, SETTINGS.password)

    def login_as_ops(self) -> None:
        self.login(SETTINGS.ops_email, SETTINGS.password, expect_path=r"^/(events|ops)")
