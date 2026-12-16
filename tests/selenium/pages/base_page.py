"""Lop co so cho Page Object.

Chien luoc locator theo bo Playwright (tests/e2e/specs): uu tien vai tro + ten truy cap
(aria-label, chu tren nut, heading), id on dinh (#login-identifier, #assistant-user-input),
thuoc tinh du lieu (data-qr-state). KHONG dua vao class Tailwind tru cho dong ho dem nguoc
(`tabular-nums`) - noi do khong co nhan nao khac.
"""

from __future__ import annotations

import re

from selenium.common.exceptions import StaleElementReferenceException
from selenium.webdriver.common.by import By
from selenium.webdriver.remote.webdriver import WebDriver
from selenium.webdriver.remote.webelement import WebElement
from selenium.webdriver.support import expected_conditions as EC
from selenium.webdriver.support.ui import WebDriverWait

from support.config import SETTINGS


def xpath_literal(text: str) -> str:
    """Chuoi XPath an toan voi ca nhay don lan nhay kep."""
    if "'" not in text:
        return f"'{text}'"
    if '"' not in text:
        return f'"{text}"'
    parts = text.split("'")
    return "concat(" + ", \"'\", ".join(f"'{p}'" for p in parts) + ")"


def button(name: str) -> tuple[str, str]:
    """Tuong duong getByRole('button', { name }) : khop aria-label hoac chu hien thi."""
    lit = xpath_literal(name)
    return (By.XPATH, f"//button[@aria-label={lit} or normalize-space(.)={lit}]")


def button_starting(prefix: str) -> tuple[str, str]:
    return (By.XPATH, f"//button[starts-with(normalize-space(.), {xpath_literal(prefix)})]")


def labelled(name: str, tag: str = "*") -> tuple[str, str]:
    """Phan tu co aria-label dung bang `name` (region, status, group...)."""
    return (By.XPATH, f"//{tag}[@aria-label={xpath_literal(name)}]")


def text_exact(text: str) -> tuple[str, str]:
    return (By.XPATH, f"//*[normalize-space(text())={xpath_literal(text)}]")


def text_contains(text: str) -> tuple[str, str]:
    return (By.XPATH, f"//*[contains(normalize-space(.), {xpath_literal(text)}) and not(*[contains(normalize-space(.), {xpath_literal(text)})])]")


def heading(level: int, prefix: str) -> tuple[str, str]:
    return (By.XPATH, f"//h{level}[starts-with(normalize-space(.), {xpath_literal(prefix)})]")


class BasePage:
    path = "/"

    def __init__(self, driver: WebDriver, timeout: int | None = None) -> None:
        self.driver = driver
        self.timeout = timeout or SETTINGS.timeout

    # ------------------------------------------------------------ dieu huong
    def open(self, path: str | None = None):
        self.driver.get(SETTINGS.base_url + (path if path is not None else self.path))
        return self

    def current_path(self) -> str:
        return self.driver.execute_script("return window.location.pathname;")

    def wait_for_path(self, pattern: str, timeout: int | None = None) -> None:
        """Doi pathname khop regex (vd r'/checkout/[^/]+$')."""
        rx = re.compile(pattern)
        self.wait(timeout).until(lambda d: rx.search(self.current_path()) is not None)

    # ------------------------------------------------------------ cho doi
    def wait(self, timeout: int | None = None) -> WebDriverWait:
        return WebDriverWait(
            self.driver, timeout or self.timeout, ignored_exceptions=(StaleElementReferenceException,)
        )

    def visible(self, locator, timeout: int | None = None) -> WebElement:
        return self.wait(timeout).until(EC.visibility_of_element_located(locator))

    def clickable(self, locator, timeout: int | None = None) -> WebElement:
        return self.wait(timeout).until(EC.element_to_be_clickable(locator))

    def click(self, locator, timeout: int | None = None) -> None:
        self.clickable(locator, timeout).click()

    def is_present(self, locator) -> bool:
        return len(self.driver.find_elements(*locator)) > 0

    def is_visible_now(self, locator) -> bool:
        return any(e.is_displayed() for e in self.driver.find_elements(*locator))

    def wait_gone(self, locator, timeout: int | None = None) -> None:
        self.wait(timeout).until(lambda d: not self.is_visible_now(locator))

    def wait_text(self, locator, expected: str, timeout: int | None = None) -> None:
        self.wait(timeout).until(EC.text_to_be_present_in_element(locator, expected))

    def wait_hydrated(self, element: WebElement, timeout: int | None = None) -> WebElement:
        """Trang SSR: chi tuong tac sau khi React gan handler (thuoc tinh __reactProps$*)."""
        script = "return Object.keys(arguments[0]).some(function(k){return k.indexOf('__reactProps$')===0;});"
        self.wait(timeout).until(lambda d: d.execute_script(script, element))
        return element

    def fill(self, element: WebElement, value: str) -> None:
        element.clear()
        element.send_keys(value)

    def input_by_label(self, label: str) -> WebElement:
        """Input gan voi <label for=...> co chu `label` (tuong duong getByLabel)."""
        lit = xpath_literal(label)
        lbl = self.visible((By.XPATH, f"//label[contains(normalize-space(.), {lit})]"))
        target = lbl.get_attribute("for")
        if target:
            return self.visible((By.ID, target))
        return lbl.find_element(By.XPATH, ".//input|.//textarea|following::input[1]")
