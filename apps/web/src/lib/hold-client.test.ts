import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  clearActiveHold,
  generateIdempotencyKey,
  getActiveHold,
  requestHold,
  saveActiveHold,
  type HoldResult,
} from "./hold-client";

describe("hold-client (EVF-113, BR-O2, BR-O5)", () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    sessionStorage.clear();
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
    vi.restoreAllMocks();
  });

  describe("generateIdempotencyKey", () => {
    it("sinh chuỗi uuid hợp lệ", () => {
      const key1 = generateIdempotencyKey();
      const key2 = generateIdempotencyKey();
      expect(key1).toBeTruthy();
      expect(key2).toBeTruthy();
      expect(key1).not.toBe(key2);
      expect(key1).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i);
    });
  });

  describe("sessionStorage helpers", () => {
    const mockHold: HoldResult = {
      orderId: "ord-123",
      holdId: "hold-456",
      expiresAt: "2026-10-10T12:00:00Z",
      ticketTypeId: "tier-ga",
      quantity: 2,
    };

    it("lưu và đọc lại active hold theo eventId", () => {
      expect(getActiveHold("evt-1")).toBeNull();
      saveActiveHold("evt-1", mockHold);
      expect(getActiveHold("evt-1")).toEqual(mockHold);
    });

    it("xoá active hold theo eventId", () => {
      saveActiveHold("evt-1", mockHold);
      clearActiveHold("evt-1");
      expect(getActiveHold("evt-1")).toBeNull();
    });
  });

  describe("requestHold", () => {
    it("gửi đúng endpoint, headers Idempotency-Key, X-Queue-Token, và body", async () => {
      const mockFetch = vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => ({
          order_id: "ord-test",
          hold_id: "hold-test",
          expires_at: "2026-10-10T10:10:00Z",
        }),
      });
      globalThis.fetch = mockFetch;

      const result = await requestHold({
        eventId: "evt-grand-concert",
        ticketTypeId: "tier-vip",
        quantity: 3,
        queueToken: "token-secret-123",
        idempotencyKey: "fixed-uuid-key",
      });

      expect(mockFetch).toHaveBeenCalledTimes(1);
      const [url, init] = mockFetch.mock.calls[0];
      expect(url).toBe("/v1/events/evt-grand-concert/holds");
      expect(init.method).toBe("POST");
      // WP2: di qua apiFetch -> headers co the la Headers; AC-10: khong bao gio gui header danh tinh gia.
      const headers = new Headers(init.headers);
      expect(headers.get("Content-Type")).toBe("application/json");
      expect(headers.get("Idempotency-Key")).toBe("fixed-uuid-key");
      expect(headers.get("X-Queue-Token")).toBe("token-secret-123");
      expect(headers.has("X-Identity-Id")).toBe(false);
      expect(JSON.parse(init.body)).toEqual({
        ticket_type_id: "tier-vip",
        quantity: 3,
      });

      expect(result).toEqual({
        orderId: "ord-test",
        holdId: "hold-test",
        expiresAt: "2026-10-10T10:10:00Z",
        ticketTypeId: "tier-vip",
        quantity: 3,
      });
    });

    it("tự sinh Idempotency-Key nếu caller không truyền (BR-O5)", async () => {
      const mockFetch = vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => ({
          order_id: "ord-1",
          hold_id: "hold-1",
          expires_at: "2026-10-10T10:10:00Z",
        }),
      });
      globalThis.fetch = mockFetch;

      await requestHold({
        eventId: "evt-1",
        ticketTypeId: "tier-1",
        quantity: 1,
        queueToken: "token-1",
      });

      const init = mockFetch.mock.calls[0][1];
      const key = new Headers(init.headers).get("Idempotency-Key");
      expect(key).toBeTruthy();
      expect(key).toMatch(
        /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i,
      );
    });

    it("chuyển lỗi 403 thành NOT_ADMITTED", async () => {
      globalThis.fetch = vi.fn().mockResolvedValue({
        ok: false,
        status: 403,
      });

      await expect(
        requestHold({
          eventId: "evt-1",
          ticketTypeId: "tier-1",
          quantity: 1,
          queueToken: "token-invalid",
        }),
      ).rejects.toThrowError(
        expect.objectContaining({
          type: "NOT_ADMITTED",
          status: 403,
        }),
      );
    });

    it("chuyển lỗi 409 thành SOLD_OUT", async () => {
      globalThis.fetch = vi.fn().mockResolvedValue({
        ok: false,
        status: 409,
      });

      await expect(
        requestHold({
          eventId: "evt-1",
          ticketTypeId: "tier-1",
          quantity: 1,
          queueToken: "token-valid",
        }),
      ).rejects.toThrowError(
        expect.objectContaining({
          type: "SOLD_OUT",
          status: 409,
        }),
      );
    });

    it("409 do cùng Idempotency-Key đang xử lý là AMBIGUOUS, không phải SOLD_OUT (BR-O5)", async () => {
      // Moi lan gui lai la mot Response moi nhu fetch that: dung chung mot doi tuong thi o lan
      // gui lai body da bi danh dau la da doc (tai hien on dinh khi chay --coverage).
      globalThis.fetch = vi.fn().mockImplementation(async () =>
        new Response(
          JSON.stringify({ type: "urn:eventflow:problem:idempotency-in-progress", status: 409 }),
          { status: 409, headers: { "Content-Type": "application/problem+json" } },
        ),
      );

      await expect(
        requestHold({
          eventId: "evt-1",
          ticketTypeId: "tier-1",
          quantity: 1,
          queueToken: "token-valid",
        }),
      ).rejects.toThrowError(
        expect.objectContaining({ type: "AMBIGUOUS", status: 409 }),
      );
    });

    it("409 hết vé có body problem+json khác vẫn là SOLD_OUT", async () => {
      globalThis.fetch = vi.fn().mockResolvedValue({
        ok: false,
        status: 409,
        json: async () => ({ type: "about:blank", status: 409 }),
      });

      await expect(
        requestHold({
          eventId: "evt-1",
          ticketTypeId: "tier-1",
          quantity: 1,
          queueToken: "token-valid",
        }),
      ).rejects.toThrowError(
        expect.objectContaining({ type: "SOLD_OUT", status: 409 }),
      );
    });

    it("422 không có problem type nhận diện được vẫn là LIMIT_EXCEEDED (PER_IDENTITY_LIMIT / QUANTITY_NOT_ALLOWED tách riêng theo type, xem hold-client.contract.test)", async () => {
      globalThis.fetch = vi.fn().mockResolvedValue({
        ok: false,
        status: 422,
      });

      await expect(
        requestHold({
          eventId: "evt-1",
          ticketTypeId: "tier-1",
          quantity: 10,
          queueToken: "token-valid",
        }),
      ).rejects.toThrowError(
        expect.objectContaining({
          type: "LIMIT_EXCEEDED",
          status: 422,
        }),
      );
    });

    it("chuyển lỗi mạng hoặc 503 thành AMBIGUOUS (BR-O5)", async () => {
      globalThis.fetch = vi.fn().mockRejectedValue(new Error("Network connection dropped"));

      await expect(
        requestHold({
          eventId: "evt-1",
          ticketTypeId: "tier-1",
          quantity: 1,
          queueToken: "token-valid",
        }),
      ).rejects.toThrowError(
        expect.objectContaining({
          type: "AMBIGUOUS",
        }),
      );
    });
  });
});

/** EV-198 B2: requestHold khong truyen apiBaseUrl phai goi `${NEXT_PUBLIC_API_BASE}/v1/...`
 *  (giong join/status), khong goi URL tuong doi vao chinh server web.
 *  Nap lai module sau khi stub env de khong phu thuoc env duoc doc luc goi hay luc nap module. */
describe("hold-client — mặc định apiBaseUrl theo NEXT_PUBLIC_API_BASE (EV-198, B2)", () => {
  const originalFetch = globalThis.fetch;

  function okFetch() {
    return vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({
        order_id: "ord-b2",
        hold_id: "hold-b2",
        expires_at: "2026-10-13T10:10:00Z",
      }),
    });
  }

  afterEach(() => {
    globalThis.fetch = originalFetch;
    vi.unstubAllEnvs();
    vi.resetModules();
    vi.restoreAllMocks();
  });

  it("requestHold không truyền apiBaseUrl gọi ${NEXT_PUBLIC_API_BASE}/v1/events/{id}/holds", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_BASE", "http://localhost:8080");
    vi.resetModules();
    const { requestHold: requestHoldFresh } = await import("./hold-client");

    const mockFetch = okFetch();
    globalThis.fetch = mockFetch;

    await requestHoldFresh({
      eventId: "evt-tech-summit-2026",
      ticketTypeId: "tier-all-access",
      quantity: 2,
      queueToken: "tok-b2",
    });

    expect(mockFetch).toHaveBeenCalledTimes(1);
    expect(mockFetch.mock.calls[0][0]).toBe(
      "http://localhost:8080/v1/events/evt-tech-summit-2026/holds",
    );
  });

  it("WP2: tham số apiBaseUrl đã bỏ — gốc API luôn lấy từ NEXT_PUBLIC_API_BASE qua apiFetch", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_BASE", "http://localhost:8080");
    vi.resetModules();
    const { requestHold: requestHoldFresh } = await import("./hold-client");

    const mockFetch = okFetch();
    globalThis.fetch = mockFetch;

    await requestHoldFresh({
      eventId: "evt-1",
      ticketTypeId: "tier-1",
      quantity: 1,
      queueToken: "tok",
      // Caller cu van truyen: phai bi bo qua, khong doi URL.
      apiBaseUrl: "https://explicit.example",
    } as never);

    expect(mockFetch.mock.calls[0][0]).toBe("http://localhost:8080/v1/events/evt-1/holds");
  });

  it("không đặt NEXT_PUBLIC_API_BASE thì vẫn gọi URL tương đối như cũ", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_BASE", undefined);
    vi.resetModules();
    const { requestHold: requestHoldFresh } = await import("./hold-client");

    const mockFetch = okFetch();
    globalThis.fetch = mockFetch;

    await requestHoldFresh({
      eventId: "evt-1",
      ticketTypeId: "tier-1",
      quantity: 1,
      queueToken: "tok",
    });

    expect(mockFetch.mock.calls[0][0]).toBe("/v1/events/evt-1/holds");
  });
});
