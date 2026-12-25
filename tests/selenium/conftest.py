"""Fixture chung cho bo Selenium WebDriver.

- `driver`: Chrome (headless mac dinh), MOI test mot phien moi -> test doc lap (localStorage,
  sessionStorage, script gia lap CDP khong ro ri sang test khac). Selenium Manager tu tai driver.
- Test that bai: chup man hinh vao report/screenshots/<ten-test>.png va dinh kem vao bao cao
  pytest-html (neu plugin co mat).
"""

from __future__ import annotations

import re
from datetime import datetime

import pytest
from selenium import webdriver

from support.config import SCREENSHOT_DIR, SETTINGS


@pytest.fixture(scope="session")
def settings():
    return SETTINGS


def _chrome_options() -> webdriver.ChromeOptions:
    opts = webdriver.ChromeOptions()
    if SETTINGS.headless:
        opts.add_argument("--headless=new")
    opts.add_argument("--window-size=1366,900")
    opts.add_argument("--lang=vi-VN")
    opts.add_argument("--disable-gpu")
    opts.add_argument("--no-sandbox")
    opts.add_argument("--disable-dev-shm-usage")
    opts.add_experimental_option("prefs", {"intl.accept_languages": "vi-VN,vi"})
    return opts


@pytest.fixture
def driver(request):
    drv = webdriver.Chrome(options=_chrome_options())
    drv.set_page_load_timeout(60)
    yield drv
    try:
        rep = getattr(request.node, "rep_call", None)
        if rep is not None and rep.failed:
            _save_screenshot(drv, request.node)
    finally:
        drv.quit()


def _save_screenshot(drv, node) -> None:
    SCREENSHOT_DIR.mkdir(parents=True, exist_ok=True)
    name = re.sub(r"[^A-Za-z0-9_.-]+", "_", node.nodeid.split("::", 1)[-1])
    path = SCREENSHOT_DIR / f"{name}-{datetime.now():%Y%m%d-%H%M%S}.png"
    drv.save_screenshot(str(path))
    node.user_properties.append(("screenshot", str(path)))
    try:
        import pytest_html
    except ImportError:
        return
    extras = getattr(node, "extras", [])
    extras.append(pytest_html.extras.png(drv.get_screenshot_as_base64()))
    node.extras = extras


@pytest.hookimpl(hookwrapper=True)
def pytest_runtest_makereport(item, call):
    outcome = yield
    rep = outcome.get_result()
    setattr(item, f"rep_{rep.when}", rep)
    if rep.when == "teardown":
        extras = getattr(item, "extras", None)
        if extras:
            rep.extras = getattr(rep, "extras", []) + extras
