"""Gia lap mot so endpoint API ngay trong trinh duyet (test double o bien trinh duyet).

Dung cho cac trang thai bien KHONG tai tao duoc on dinh tren stack that: het ve trong phong
cho, dong ho giu cho het han sau vai giay, hold tra 409... Cach lam tuong duong
`page.addInitScript` + `page.route` cua bo Playwright (tests/e2e/fixtures): mot script duoc
nap qua CDP `Page.addScriptToEvaluateOnNewDocument` TRUOC moi script cua trang, boc
`window.fetch`; request khop (method + regex URL) nhan phan hoi gia, moi request khac di
toi gateway that nhu binh thuong.

Chi chay tren Chrome/Chromium (CDP). Phai goi `install()` TRUOC lan dieu huong dau tien.
"""

from __future__ import annotations

import json
from dataclasses import dataclass, field
from typing import Any

_TEMPLATE = r"""
(() => {
  const stubs = __STUBS__;
  const counts = stubs.map(() => 0);
  window.__efStubCalls = [];
  const realFetch = window.fetch.bind(window);
  window.fetch = async (input, init) => {
    const url = typeof input === "string" ? input : (input instanceof URL ? input.href : input.url);
    const method = String((init && init.method) || (input && input.method) || "GET").toUpperCase();
    for (let i = 0; i < stubs.length; i++) {
      const s = stubs[i];
      if (s.method !== method || !new RegExp(s.pattern).test(url)) continue;
      const r = s.responses[Math.min(counts[i], s.responses.length - 1)];
      counts[i] += 1;
      window.__efStubCalls.push({ method, url });
      if (r.delayMs) await new Promise((ok) => setTimeout(ok, r.delayMs));
      const body = Object.assign({}, r.body);
      if (r.expiresInMs !== null && r.expiresInMs !== undefined) {
        const at = Date.now() + r.expiresInMs;
        body.expires_at = r.expiresAs === "ms" ? at : new Date(at).toISOString();
      }
      const headers = Object.assign(
        { "Content-Type": r.contentType || "application/json", "Date": new Date().toUTCString() },
        r.headers || {}
      );
      return new Response(r.status === 204 ? null : JSON.stringify(body), { status: r.status, headers });
    }
    return realFetch(input, init);
  };
})();
"""


@dataclass
class StubResponse:
    status: int = 200
    body: dict[str, Any] = field(default_factory=dict)
    headers: dict[str, str] = field(default_factory=dict)
    content_type: str = "application/json"
    delay_ms: int = 0
    # Neu dat: body.expires_at = now + expires_in_ms, tinh LUC NHAN request trong trinh duyet.
    expires_in_ms: int | None = None
    expires_as: str = "iso"  # "iso" (hold) | "ms" (queue status)

    def to_js(self) -> dict[str, Any]:
        return {
            "status": self.status,
            "body": self.body,
            "headers": self.headers,
            "contentType": self.content_type,
            "delayMs": self.delay_ms,
            "expiresInMs": self.expires_in_ms,
            "expiresAs": self.expires_as,
        }


class ApiStub:
    """Tap hop cac endpoint gia lap. Moi endpoint tra lan luot theo chuoi `responses`;
    het chuoi thi lap lai phan hoi cuoi (de mo phong polling)."""

    def __init__(self) -> None:
        self._stubs: list[dict[str, Any]] = []

    def on(self, method: str, pattern: str, *responses: StubResponse) -> ApiStub:
        if not responses:
            raise ValueError("can it nhat mot StubResponse")
        self._stubs.append(
            {"method": method.upper(), "pattern": pattern, "responses": [r.to_js() for r in responses]}
        )
        return self

    def script(self) -> str:
        return _TEMPLATE.replace("__STUBS__", json.dumps(self._stubs, ensure_ascii=False))

    def install(self, driver) -> None:
        driver.execute_cdp_cmd("Page.addScriptToEvaluateOnNewDocument", {"source": self.script()})


def stub_calls(driver) -> list[dict[str, str]]:
    """Cac request da bi gia lap trong tai lieu hien tai."""
    return driver.execute_script("return window.__efStubCalls || [];")


# ---------------------------------------------------------------- mau phan hoi dung chung

QUEUE_TOKEN = "qt-selenium-0001"


def queue_paths(event_id: str) -> dict[str, str]:
    base = rf"/v1/events/{event_id}"
    return {
        "join": base + r"/queue/join(\?|$)",
        "status": base + r"/queue/status(\?|$)",
        "holds": base + r"/holds(\?|$)",
    }


def queued(rank: int, eta_seconds: int | None = 90, poll_after_ms: int = 3500) -> StubResponse:
    # poll_after_ms >= 3000 de hook giu che do POLLING (khong nang len SSE), giong bo Playwright.
    return StubResponse(
        headers={"ETag": f'"pos-{rank}"'},
        body={"state": "QUEUED", "rank": rank, "eta_seconds": eta_seconds, "poll_after_ms": poll_after_ms},
    )


def join_ok(rank: int, poll_after_ms: int = 3500) -> StubResponse:
    return StubResponse(
        body={
            "state": "QUEUED",
            "queue_token": QUEUE_TOKEN,
            "rank": rank,
            "is_new": True,
            "poll_after_ms": poll_after_ms,
        }
    )


def admitted() -> StubResponse:
    return StubResponse(
        headers={"ETag": '"pos-admitted"'},
        body={"state": "ADMITTED", "rank": 0, "eta_seconds": 0, "poll_after_ms": 3500},
        expires_in_ms=15 * 60_000,
        expires_as="ms",
    )


def sold_out() -> StubResponse:
    return StubResponse(
        headers={"ETag": '"pos-soldout"'},
        body={"state": "SOLD_OUT", "rank": 0, "poll_after_ms": 30_000},
    )


def hold_created(expires_in_ms: int, order_id: str = "5b0e7c3a-91d4-4f62-a8e1-2c9d4b6f8a01") -> StubResponse:
    return StubResponse(
        body={"order_id": order_id, "hold_id": "9e4a1d72-06b3-4c85-b7f9-3a1c5e8d2b04"},
        expires_in_ms=expires_in_ms,
        expires_as="iso",
    )


def problem(status: int, title: str, detail: str) -> StubResponse:
    return StubResponse(
        status=status,
        body={"title": title, "status": status, "detail": detail},
    )
