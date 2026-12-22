import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { fnv1a64Hex, verifySignalHash, type ClientSignals } from "@/lib/fingerprint";
import { requestHold } from "@/lib/hold-client";
import type { EventDetailSnapshot } from "@/lib/types/event";
import { CheckoutView } from "./checkout-view";

vi.mock("@/hooks/use-server-time-sync", () => ({
  useServerTimeSync: () => ({
    offsetMs: 0,
    synced: true,
    isLoading: false,
    error: null,
    getServerNow: () => Date.now(),
  }),
}));

const mockEvent: EventDetailSnapshot = {
  id: "evt-hold-sig",
  slug: "evt-hold-sig",
  title: "Signal Hold Concert",
  description: "Test signals on hold",
  venue: "My Dinh",
  startsAt: "2026-12-25T19:00:00+07:00",
  saleStartAt: "2026-12-01T10:00:00+07:00",
  state: "ON_SALE",
  maxPerOrder: 4,
  tiers: [
    {
      id: "tier-ga",
      name: "GA",
      price: 500000,
      currency: "VND",
      availability: "AVAILABLE",
    },
    {
      id: "tier-vip",
      name: "VIP",
      price: 1500000,
      currency: "VND",
      availability: "FEW_LEFT",
    },
  ],
};

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("CheckoutView & hold-client behavioral signals (EV-173)", () => {
  beforeEach(() => {
    window.localStorage.clear();
    window.sessionStorage.clear();
    window.sessionStorage.setItem("ef:queue:token:evt-hold-sig", "qt-hold-sig");
    vi.restoreAllMocks();
  });

  afterEach(() => {
    vi.restoreAllMocks();
    window.sessionStorage.clear();
  });

  it("collects interactions, render_to_click_ms, and seat_sequence_hash when creating a hold", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({
        order_id: "ord-sig-1",
        hold_id: "hld-sig-1",
        expires_at: new Date(Date.now() + 600_000).toISOString(),
      }),
    );

    await act(async () => {
      render(<CheckoutView event={mockEvent} />);
    });

    window.dispatchEvent(new Event("mousemove"));
    window.dispatchEvent(new Event("mousemove"));
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowDown", repeat: false }));
    window.dispatchEvent(new Event("scroll"));

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /Tăng số lượng GA/i }));
    });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /Tăng số lượng VIP/i }));
    });

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Giữ vé và thanh toán" }));
    });

    const holdCall = fetchMock.mock.calls.find(([url]) => String(url).includes("/holds"));
    expect(holdCall).toBeDefined();
    expect(fetchMock.mock.calls.filter(([url]) => String(url).includes("/holds"))).toHaveLength(1);
    const body = JSON.parse(String(holdCall?.[1]?.body)) as {
      ticket_type_id: string;
      quantity: number;
      signals: ClientSignals;
    };

    expect(body.ticket_type_id).toBe("tier-vip");
    expect(body.quantity).toBe(1);
    expect(body.signals.mouse_moves).toBeGreaterThanOrEqual(2);
    expect(body.signals.key_presses).toBeGreaterThanOrEqual(1);
    expect(body.signals.scroll_events).toBeGreaterThanOrEqual(1);
    expect(body.signals.render_to_click_ms).toBeGreaterThanOrEqual(1);
    expect(body.signals.seat_sequence_hash).toBe(fnv1a64Hex("tier-ga:2,tier-vip:1"));
    expect(verifySignalHash(body.signals)).toBe(true);
  });

  it("reuses identical signals across retries sharing the same Idempotency-Key and rotates after success (BR-O5)", async () => {
    const sig1: ClientSignals = {
      render_to_click_ms: 400,
      mouse_moves: 3,
      key_presses: 1,
      scroll_events: 1,
      webdriver: false,
      has_webgl: true,
      timezone_offset_min: -420,
      font_count: 8,
      user_agent: "UA",
      device_fp: "dev-12345678",
      collected_at_ms: 1000,
      signal_hash: "0123456789abcdef",
    };
    const sig2: ClientSignals = {
      ...sig1,
      mouse_moves: 99,
      collected_at_ms: 2000,
      signal_hash: "fedcba9876543210",
    };

    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(jsonResponse({ type: "/problems/upstream-unavailable" }, 503))
      .mockResolvedValueOnce(
        jsonResponse({
          order_id: "ord-retry",
          hold_id: "hld-retry",
          expires_at: "2030-01-01T00:00:00Z",
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          order_id: "ord-next",
          hold_id: "hld-next",
          expires_at: "2030-01-01T00:10:00Z",
        }),
      );

    await expect(
      requestHold({
        eventId: "evt-r",
        ticketTypeId: "tier-1",
        quantity: 2,
        queueToken: "qt-1",
        signals: sig1,
      }),
    ).rejects.toMatchObject({ type: "AMBIGUOUS" });

    // Retry after 503 with a newer signals snapshot must still send the exact same key + signals body
    await requestHold({
      eventId: "evt-r",
      ticketTypeId: "tier-1",
      quantity: 2,
      queueToken: "qt-1",
      signals: sig2,
    });

    const key1 = new Headers(fetchMock.mock.calls[0][1]?.headers).get("Idempotency-Key");
    const key2 = new Headers(fetchMock.mock.calls[1][1]?.headers).get("Idempotency-Key");
    expect(key1).toBe(key2);
    expect(JSON.parse(String(fetchMock.mock.calls[0][1]?.body)).signals).toEqual(sig1);
    expect(JSON.parse(String(fetchMock.mock.calls[1][1]?.body)).signals).toEqual(sig1);

    // After success, stored key + signals are cleared so a new attempt sends sig2
    await requestHold({
      eventId: "evt-r",
      ticketTypeId: "tier-1",
      quantity: 2,
      queueToken: "qt-1",
      signals: sig2,
    });
    const key3 = new Headers(fetchMock.mock.calls[2][1]?.headers).get("Idempotency-Key");
    expect(key3).not.toBe(key1);
    expect(JSON.parse(String(fetchMock.mock.calls[2][1]?.body)).signals).toEqual(sig2);
  });

  it("maps 403 /problems/bot-challenge and /problems/bot-blocked to BOT_REJECTED", async () => {
    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ type: "/problems/bot-challenge", detail: "challenge" }), {
          status: 403,
          headers: { "Content-Type": "application/problem+json" },
        }),
      )
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ type: "/problems/bot-blocked", detail: "blocked" }), {
          status: 403,
          headers: { "Content-Type": "application/problem+json" },
        }),
      );

    await expect(
      requestHold({
        eventId: "evt-bot",
        ticketTypeId: "tier-1",
        quantity: 1,
        queueToken: "qt-1",
      }),
    ).rejects.toMatchObject({ type: "BOT_REJECTED", status: 403 });

    await expect(
      requestHold({
        eventId: "evt-bot",
        ticketTypeId: "tier-1",
        quantity: 1,
        queueToken: "qt-1",
      }),
    ).rejects.toMatchObject({ type: "BOT_REJECTED", status: 403 });
  });
});
