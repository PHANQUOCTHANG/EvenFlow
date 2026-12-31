import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { EventActionPanel } from "@/components/event/event-action-panel";
import {
  clearPendingJoinSignalsMemoryForTests,
  JOIN_SIGNALS_PREFIX,
  resetEnvironmentProbeCacheForTests,
  stashPendingJoinSignals,
  verifySignalHash,
  type ClientSignals,
} from "@/lib/fingerprint";
import { clearSession } from "@/lib/session";
import { WaitingRoom } from "./waiting-room";

const mockPush = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: mockPush }),
}));

vi.mock("@/hooks/use-server-time-sync", () => ({
  useServerTimeSync: () => ({
    offsetMs: 0,
    synced: true,
    isLoading: false,
    error: null,
    getServerNow: () => Date.now(),
  }),
}));

function jsonResponse(data: unknown, status = 200) {
  return new Response(JSON.stringify(data), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("WaitingRoom & EventActionPanel behavioral signals (EV-173)", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    mockPush.mockClear();
    window.localStorage.clear();
    window.sessionStorage.clear();
    clearPendingJoinSignalsMemoryForTests();
    resetEnvironmentProbeCacheForTests();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    window.sessionStorage.clear();
    clearPendingJoinSignalsMemoryForTests();
    resetEnvironmentProbeCacheForTests();
  });

  it("WaitingRoom sends a populated, hash-verified ClientSignals payload instead of {}", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({
          state: "QUEUED",
          queue_token: "tok-sig-1",
          rank: 12,
          is_new: true,
          poll_after_ms: 5000,
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          state: "QUEUED",
          rank: 12,
          poll_after_ms: 5000,
        }),
      );

    render(<WaitingRoom eventId="evt-sig-1" eventTitle="Signal Test Concert" />);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });

    expect(fetchMock).toHaveBeenCalled();
    const joinCall = fetchMock.mock.calls.find(([url]) => String(url).includes("/queue/join"));
    expect(joinCall).toBeDefined();
    const body = JSON.parse(String(joinCall?.[1]?.body)) as { signals: ClientSignals };

    expect(body.signals).toBeDefined();
    expect(Object.keys(body.signals).length).toBeGreaterThan(5);
    expect(typeof body.signals.mouse_moves).toBe("number");
    expect(typeof body.signals.key_presses).toBe("number");
    expect(typeof body.signals.scroll_events).toBe("number");
    expect(typeof body.signals.render_to_click_ms).toBe("number");
    expect(typeof body.signals.webdriver).toBe("boolean");
    expect(typeof body.signals.has_webgl).toBe("boolean");
    expect(typeof body.signals.timezone_offset_min).toBe("number");
    expect(typeof body.signals.font_count).toBe("number");
    expect(typeof body.signals.user_agent).toBe("string");
    expect(body.signals.device_fp.length).toBeGreaterThanOrEqual(8);
    expect(verifySignalHash(body.signals)).toBe(true);
  });

  it("EventActionPanel captures signals BEFORE jitter and WaitingRoom consumes and merges them", async () => {
    vi.useRealTimers();
    const pastSale = new Date(Date.now() - 60_000).toISOString();

    const { unmount } = render(
      <EventActionPanel
        eventId="evt-flow-1"
        state="ON_SALE"
        saleStartAt={pastSale}
        jitterOptions={{ minJitterMs: 0, maxJitterMs: 0 }}
      />,
    );

    // Simulate realistic buyer interactions on the event page before clicking join
    window.dispatchEvent(new Event("mousemove"));
    window.dispatchEvent(new Event("mousemove"));
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", repeat: false }));
    window.dispatchEvent(new Event("scroll"));

    fireEvent.click(screen.getByRole("button", { name: /Vào phòng chờ mua vé/i }));

    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith("/waiting/evt-flow-1");
    });

    const stashedRaw = window.sessionStorage.getItem(`${JOIN_SIGNALS_PREFIX}evt-flow-1`);
    expect(stashedRaw).not.toBeNull();
    unmount();

    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({
          state: "QUEUED",
          queue_token: "tok-flow-1",
          rank: 5,
          is_new: true,
          poll_after_ms: 10_000,
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          state: "QUEUED",
          rank: 5,
          poll_after_ms: 10_000,
        }),
      );

    render(<WaitingRoom eventId="evt-flow-1" eventTitle="Flow Event" />);

    await waitFor(() => {
      expect(fetchMock.mock.calls.some(([url]) => String(url).includes("/queue/join"))).toBe(true);
    });

    const joinCall = fetchMock.mock.calls.find(([url]) => String(url).includes("/queue/join"));
    const body = JSON.parse(String(joinCall?.[1]?.body)) as { signals: ClientSignals };

    expect(body.signals.render_to_click_ms).toBeGreaterThanOrEqual(1);
    expect(body.signals.mouse_moves).toBeGreaterThanOrEqual(2);
    expect(body.signals.key_presses).toBeGreaterThanOrEqual(1);
    expect(body.signals.scroll_events).toBeGreaterThanOrEqual(1);
    expect(verifySignalHash(body.signals)).toBe(true);
    // Stashed signals must be consumed once
    expect(window.sessionStorage.getItem(`${JOIN_SIGNALS_PREFIX}evt-flow-1`)).toBeNull();
  });

  it("clearSession({ buyFlow: true }) removes stashed join signals from sessionStorage", () => {
    const sample: ClientSignals = {
      render_to_click_ms: 250,
      mouse_moves: 4,
      key_presses: 1,
      scroll_events: 2,
      webdriver: false,
      has_webgl: true,
      timezone_offset_min: -420,
      font_count: 10,
      user_agent: "UA",
      device_fp: "device-12345",
      collected_at_ms: Date.now(),
      signal_hash: "0123456789abcdef",
    };
    stashPendingJoinSignals("evt-logout", sample);
    expect(window.sessionStorage.getItem(`${JOIN_SIGNALS_PREFIX}evt-logout`)).not.toBeNull();

    clearSession({ buyFlow: true });
    expect(window.sessionStorage.getItem(`${JOIN_SIGNALS_PREFIX}evt-logout`)).toBeNull();
  });
});
