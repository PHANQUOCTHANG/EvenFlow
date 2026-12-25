import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  forgetKey,
  isDefinitiveStatus,
  newIdempotencyKey,
  retryAfterMs,
  sleep,
  stableKey,
} from "./idempotency";

describe("idempotency helpers", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    vi.restoreAllMocks();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("generates UUID v4 keys via crypto.randomUUID and fallback when unavailable", () => {
    const k1 = newIdempotencyKey();
    expect(k1).toMatch(/^[0-9a-f-]{36}$/i);

    const origDesc = Object.getOwnPropertyDescriptor(globalThis, "crypto");
    Object.defineProperty(globalThis, "crypto", {
      value: {},
      configurable: true,
    });
    try {
      const k2 = newIdempotencyKey();
      expect(k2).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    } finally {
      if (origDesc) {
        Object.defineProperty(globalThis, "crypto", origDesc);
      }
    }
  });

  it("persists stableKey in sessionStorage, resets with forgetKey, and handles storage errors", () => {
    const a = stableKey("ef:idem:hold");
    const b = stableKey("ef:idem:hold");
    expect(a).toBe(b);

    forgetKey("ef:idem:hold");
    const c = stableKey("ef:idem:hold");
    expect(c).not.toBe(a);

    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("storage blocked");
    });
    vi.spyOn(Storage.prototype, "removeItem").mockImplementation(() => {
      throw new Error("storage blocked");
    });
    expect(stableKey("ef:idem:hold").length).toBeGreaterThanOrEqual(32);
    expect(() => forgetKey("ef:idem:hold")).not.toThrow();
  });

  it("parses Retry-After header safely and caps at 5000ms", () => {
    expect(retryAfterMs(new Response(null, { headers: { "Retry-After": "2" } }))).toBe(2000);
    expect(retryAfterMs(new Response(null, { headers: { "Retry-After": "12" } }))).toBe(5000);
    expect(retryAfterMs(new Response(null, { headers: { "Retry-After": "-1" } }))).toBe(1000);
    expect(retryAfterMs(new Response(null, { headers: { "Retry-After": "not-a-num" } }))).toBe(1000);
    expect(retryAfterMs(new Response(null))).toBe(1000);
  });

  it("resolves sleep and classifies definitive 4xx statuses", async () => {
    await expect(sleep(0)).resolves.toBeUndefined();
    expect(isDefinitiveStatus(400)).toBe(true);
    expect(isDefinitiveStatus(404)).toBe(true);
    expect(isDefinitiveStatus(422)).toBe(true);
    expect(isDefinitiveStatus(408)).toBe(false);
    expect(isDefinitiveStatus(429)).toBe(false);
    expect(isDefinitiveStatus(500)).toBe(false);
    expect(isDefinitiveStatus(200)).toBe(false);
  });
});
