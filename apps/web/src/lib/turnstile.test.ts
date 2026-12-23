import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  TURNSTILE_SCRIPT_URL,
  TURNSTILE_TOKEN_PREFIX,
  clearPendingTurnstileTokensForTests,
  consumePendingTurnstileToken,
  getTurnstileSiteKey,
  isTurnstileConfigured,
  loadTurnstileScript,
  resetTurnstileLoaderForTests,
  stashPendingTurnstileToken,
  type TurnstileApi,
} from "./turnstile";

describe("turnstile lib (EV-176)", () => {
  const originalSiteKey = process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY;

  beforeEach(() => {
    delete process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY;
    delete window.turnstile;
    document.head.querySelectorAll(`script[src="${TURNSTILE_SCRIPT_URL}"]`).forEach((el) => el.remove());
    window.sessionStorage.clear();
    resetTurnstileLoaderForTests();
    clearPendingTurnstileTokensForTests();
  });

  afterEach(() => {
    if (originalSiteKey === undefined) {
      delete process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY;
    } else {
      process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY = originalSiteKey;
    }
    vi.restoreAllMocks();
  });

  it("getTurnstileSiteKey and isTurnstileConfigured reflect trimmed env var", () => {
    expect(getTurnstileSiteKey()).toBeNull();
    expect(isTurnstileConfigured()).toBe(false);

    process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY = "   ";
    expect(getTurnstileSiteKey()).toBeNull();
    expect(isTurnstileConfigured()).toBe(false);

    process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY = " 0x4AAAAAAA-test ";
    expect(getTurnstileSiteKey()).toBe("0x4AAAAAAA-test");
    expect(isTurnstileConfigured()).toBe(true);
  });

  it("loadTurnstileScript returns window.turnstile immediately when already loaded", async () => {
    const api: TurnstileApi = {
      render: vi.fn(() => "w-1"),
      reset: vi.fn(),
      remove: vi.fn(),
    };
    window.turnstile = api;

    await expect(loadTurnstileScript()).resolves.toBe(api);
    expect(document.head.querySelectorAll(`script[src="${TURNSTILE_SCRIPT_URL}"]`)).toHaveLength(0);
  });

  it("loadTurnstileScript injects one script tag (singleflight) and resolves on load", async () => {
    const api: TurnstileApi = {
      render: vi.fn(() => "w-1"),
      reset: vi.fn(),
      remove: vi.fn(),
    };

    const p1 = loadTurnstileScript();
    const p2 = loadTurnstileScript();

    const scripts = document.head.querySelectorAll<HTMLScriptElement>(
      `script[src="${TURNSTILE_SCRIPT_URL}"]`,
    );
    expect(scripts).toHaveLength(1);
    expect(scripts[0].async).toBe(true);
    expect(scripts[0].defer).toBe(true);

    window.turnstile = api;
    scripts[0].dispatchEvent(new Event("load"));

    await expect(p1).resolves.toBe(api);
    await expect(p2).resolves.toBe(api);
  });

  it("loadTurnstileScript rejects on script error and allows retry", async () => {
    const p1 = loadTurnstileScript();
    const first = document.head.querySelector<HTMLScriptElement>(
      `script[src="${TURNSTILE_SCRIPT_URL}"]`,
    );
    expect(first).not.toBeNull();
    first?.dispatchEvent(new Event("error"));

    await expect(p1).rejects.toThrow(/Turnstile/i);
    expect(document.head.querySelectorAll(`script[src="${TURNSTILE_SCRIPT_URL}"]`)).toHaveLength(0);

    const api: TurnstileApi = {
      render: vi.fn(() => "w-2"),
      reset: vi.fn(),
      remove: vi.fn(),
    };
    const p2 = loadTurnstileScript();
    const second = document.head.querySelector<HTMLScriptElement>(
      `script[src="${TURNSTILE_SCRIPT_URL}"]`,
    );
    expect(second).not.toBeNull();
    window.turnstile = api;
    second?.dispatchEvent(new Event("load"));

    await expect(p2).resolves.toBe(api);
  });

  it("loadTurnstileScript rejects if script loads without defining window.turnstile", async () => {
    const p = loadTurnstileScript();
    const script = document.head.querySelector<HTMLScriptElement>(
      `script[src="${TURNSTILE_SCRIPT_URL}"]`,
    );
    script?.dispatchEvent(new Event("load"));
    await expect(p).rejects.toThrow(/unavailable/);
  });

  it("stashPendingTurnstileToken and consumePendingTurnstileToken are single-use and respect TTL", () => {
    stashPendingTurnstileToken("evt-1", "  tok-123  ", { nowMs: 1_000 });
    expect(window.sessionStorage.getItem(`${TURNSTILE_TOKEN_PREFIX}evt-1`)).not.toBeNull();

    // First consume returns trimmed token and deletes it
    expect(consumePendingTurnstileToken("evt-1", { nowMs: 5_000 })).toBe("tok-123");
    expect(consumePendingTurnstileToken("evt-1", { nowMs: 5_000 })).toBeNull();

    // Expired token (> 240s) is rejected
    stashPendingTurnstileToken("evt-exp", "old-tok", { nowMs: 1_000 });
    expect(consumePendingTurnstileToken("evt-exp", { nowMs: 242_000 })).toBeNull();

    // Blank token is ignored
    stashPendingTurnstileToken("evt-blank", "   ");
    expect(consumePendingTurnstileToken("evt-blank")).toBeNull();
    expect(consumePendingTurnstileToken("")).toBeNull();
  });

  it("handles corrupt or unavailable sessionStorage gracefully using in-memory fallback", () => {
    window.sessionStorage.setItem(`${TURNSTILE_TOKEN_PREFIX}evt-corrupt`, "{bad-json");
    expect(consumePendingTurnstileToken("evt-corrupt")).toBeNull();

    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("quota exceeded");
    });
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    vi.spyOn(Storage.prototype, "removeItem").mockImplementation(() => {
      throw new Error("blocked");
    });

    stashPendingTurnstileToken("evt-mem", "mem-tok", { nowMs: 10_000 });
    expect(consumePendingTurnstileToken("evt-mem", { nowMs: 12_000 })).toBe("mem-tok");
    expect(consumePendingTurnstileToken("evt-mem", { nowMs: 12_000 })).toBeNull();
  });
});
