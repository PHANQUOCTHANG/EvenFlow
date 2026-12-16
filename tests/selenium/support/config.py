"""Cau hinh chung doc tu bien moi truong (hoac tests/selenium/.env).

Gia tri mac dinh khop du lieu cua deploy/scripts/seed.sh: su kien demo ON_SALE
"EventFlow Demo Concert" (slug demo-11111111), hai hang ve Standard / VIP, tai khoan
demo@eventflow.local (buyer) va ops@eventflow.local (ops), mat khau chung Demo@123456.
"""

from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path

try:
    from dotenv import load_dotenv

    load_dotenv(Path(__file__).resolve().parent.parent / ".env")
except ImportError:  # python-dotenv la tuy chon
    pass


def _env(name: str, default: str) -> str:
    value = os.environ.get(name, "").strip()
    return value or default


@dataclass(frozen=True)
class Settings:
    base_url: str = _env("BASE_URL", "http://localhost:3000").rstrip("/")
    api_base: str = _env("API_BASE", "http://localhost:8080").rstrip("/")
    headless: bool = _env("HEADLESS", "1") != "0"
    timeout: int = int(_env("TIMEOUT", "15"))
    admit_timeout: int = int(_env("ADMIT_TIMEOUT", "120"))
    payment_timeout: int = int(_env("PAYMENT_TIMEOUT", "90"))

    event_id: str = _env("EVENT_ID", "11111111-1111-4111-8111-111111111111")
    event_slug: str = _env("EVENT_SLUG", "demo-11111111")
    event_title: str = _env("EVENT_TITLE", "EventFlow Demo Concert")
    tier_name: str = _env("TIER_NAME", "Standard")

    buyer_email: str = _env("BUYER_EMAIL", "demo@eventflow.local")
    ops_email: str = _env("OPS_EMAIL", "ops@eventflow.local")
    password: str = _env("DEMO_PASSWORD", "Demo@123456")


SETTINGS = Settings()
SELENIUM_ROOT = Path(__file__).resolve().parent.parent
SCREENSHOT_DIR = SELENIUM_ROOT / "report" / "screenshots"
