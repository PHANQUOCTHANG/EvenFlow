import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { EventActionPanel } from "@/components/event/event-action-panel";
import { LocaleProvider } from "@/components/i18n/locale-provider";
import { clearSession } from "@/lib/session";
import {
  TURNSTILE_SCRIPT_URL,
  TURNSTILE_TOKEN_PREFIX,
  clearPendingTurnstileTokensForTests,
  resetTurnstileLoaderForTests,
  type TurnstileApi,
  type TurnstileRenderOptions,
} from "@/lib/turnstile";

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

function problemResponse(status: number, type: string, detail = "chi tiet") {
  return new Response(JSON.stringify({ type, title: "t", status, detail }), {
    status,
    headers: { "Content-Type": "application/problem+json" },
  });
}

function renderWaiting(eventId: string, turnstileSiteKey?: string | null) {
  return render(
    <LocaleProvider>
      <WaitingRoom
        eventId={eventId}
        eventTitle="Turnstile Concert"
        turnstileSiteKey={turnstileSiteKey}
      />
    </LocaleProvider>,
  );
}

describe("Turnstile join & challenge recovery (EV-176)", () => {
  beforeEach(() => {
    mockPush.mockClear();
    window.sessionStorage.clear();
    delete window.turnstile;
    document.head.querySelectorAll(`script[src="${TURNSTILE_SCRIPT_URL}"]`).forEach((el) => el.remove());
    resetTurnstileLoaderForTests();
    clearPendingTurnstileTokensForTests();
  });

  afterEach(() => {
    vi.restoreAllMocks();
    window.sessionStorage.clear();
    delete window.turnstile;
    resetTurnstileLoaderForTests();
    clearPendingTurnstileTokensForTests();
  });

  it("EventActionPanel mounts Turnstile when siteKey is set, stashes token, and WaitingRoom sends it on first join", async () => {
    const captured: { opts: TurnstileRenderOptions | null } = { opts: null };
    const api: TurnstileApi = {
      render: vi.fn((_el, opts) => {
        captured.opts = opts;
        return "join-widget-1";
      }),
      reset: vi.fn(),
      remove: vi.fn(),
    };
    window.turnstile = api;

    const pastSale = new Date(Date.now() - 60_000).toISOString();
    const { unmount } = render(
      <LocaleProvider>
        <EventActionPanel
          eventId="evt-ts-join"
          state="ON_SALE"
          saleStartAt={pastSale}
          turnstileSiteKey="site-join-1"
          jitterOptions={{ minJitterMs: 0, maxJitterMs: 0 }}
        />
      </LocaleProvider>,
    );

    await waitFor(() => {
      expect(api.render).toHaveBeenCalledTimes(1);
    });
    expect(captured.opts?.action).toBe("queue-join");
    expect(captured.opts?.appearance).toBe("interaction-only");

    act(() => {
      captured.opts?.callback?.("tok-from-event-page");
    });

    fireEvent.click(screen.getByRole("button", { name: /Vào phòng chờ mua vé/i }));
    await waitFor(() => {
      expect(mockPush).toHaveBeenCalledWith("/waiting/evt-ts-join");
    });
    expect(window.sessionStorage.getItem(`${TURNSTILE_TOKEN_PREFIX}evt-ts-join`)).not.toBeNull();
    unmount();

    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        jsonResponse({
          state: "QUEUED",
          queue_token: "qt-after-ts",
          rank: 4,
          is_new: true,
          poll_after_ms: 10_000,
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({ state: "QUEUED", rank: 4, poll_after_ms: 10_000 }),
      );

    renderWaiting("evt-ts-join", null);

    await waitFor(() => {
      expect(screen.getByText("4")).toBeInTheDocument();
    });

    const joinCall = fetchMock.mock.calls.find(([url]) => String(url).includes("/queue/join"));
    const body = JSON.parse(String(joinCall?.[1]?.body)) as { turnstile_token?: string };
    expect(body.turnstile_token).toBe("tok-from-event-page");
    expect(window.sessionStorage.getItem(`${TURNSTILE_TOKEN_PREFIX}evt-ts-join`)).toBeNull();
  });

  it("403 /problems/bot-challenge renders real Turnstile widget and retries join after verify", async () => {
    const captured: { opts: TurnstileRenderOptions | null } = { opts: null };
    const api: TurnstileApi = {
      render: vi.fn((_el, opts) => {
        captured.opts = opts;
        return "challenge-widget-1";
      }),
      reset: vi.fn(),
      remove: vi.fn(),
    };
    window.turnstile = api;

    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(problemResponse(403, "/problems/bot-challenge", "can xac minh"))
      .mockResolvedValueOnce(
        jsonResponse({
          state: "QUEUED",
          queue_token: "qt-verified",
          rank: 11,
          is_new: true,
          poll_after_ms: 10_000,
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({ state: "QUEUED", rank: 11, poll_after_ms: 10_000 }),
      );

    renderWaiting("evt-ts-chal", "site-chal-1");

    await waitFor(() => {
      expect(screen.getByRole("region", { name: "Xác minh bảo mật" })).toBeInTheDocument();
    });
    await waitFor(() => {
      expect(api.render).toHaveBeenCalledTimes(1);
    });
    expect(captured.opts?.action).toBe("queue-challenge");
    expect(captured.opts?.appearance).toBe("always");

    act(() => {
      captured.opts?.callback?.("challenge-pass-tok");
    });

    await waitFor(() => {
      expect(screen.getByText("11")).toBeInTheDocument();
    });
    const joinCalls = fetchMock.mock.calls.filter(([url]) => String(url).includes("/queue/join"));
    expect(joinCalls).toHaveLength(2);
    expect(JSON.parse(String(joinCalls[0][1]?.body)).turnstile_token).toBeUndefined();
    expect(JSON.parse(String(joinCalls[1][1]?.body)).turnstile_token).toBe("challenge-pass-tok");
  });

  it("403 /problems/bot-challenge uses mock fallback when siteKey is unset and resets with notice on failed retry", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(problemResponse(403, "/problems/bot-challenge"))
      .mockResolvedValueOnce(problemResponse(403, "/problems/bot-challenge"))
      .mockResolvedValueOnce(
        jsonResponse({
          state: "QUEUED",
          queue_token: "qt-ok-2",
          rank: 15,
          is_new: true,
          poll_after_ms: 10_000,
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({ state: "QUEUED", rank: 15, poll_after_ms: 10_000 }),
      );

    renderWaiting("evt-ts-mock", null);

    await waitFor(() => {
      expect(screen.getByTestId("turnstile-mock-fallback")).toBeInTheDocument();
    });

    // First retry fails challenge -> shows alert notice and re-renders widget
    fireEvent.click(screen.getByRole("button", { name: "Tôi là người thật" }));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent("Xác minh không thành công. Vui lòng thử lại.");
    });
    expect(screen.getByTestId("turnstile-mock-fallback")).toBeInTheDocument();

    // Second retry passes -> joins queue
    fireEvent.click(screen.getByRole("button", { name: "Tôi là người thật" }));
    await waitFor(() => {
      expect(screen.getByText("15")).toBeInTheDocument();
    });
    expect(fetchMock.mock.calls.filter(([url]) => String(url).includes("/queue/join"))).toHaveLength(3);
  });

  it("403 /problems/bot-blocked renders blocked alert with link to /events and no challenge widget", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      problemResponse(403, "/problems/bot-blocked", "bi chan"),
    );

    renderWaiting("evt-ts-block", "site-block-1");

    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeInTheDocument();
    });
    expect(screen.getByText("Yêu cầu tạm thời bị chặn")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Quay về danh sách sự kiện" })).toHaveAttribute("href", "/events");
    expect(screen.queryByRole("region", { name: "Xác minh bảo mật" })).not.toBeInTheDocument();
    expect(screen.queryByTestId("turnstile-mock-fallback")).not.toBeInTheDocument();
  });

  it("clearSession({ buyFlow: true }) removes pending Turnstile tokens from sessionStorage", () => {
    window.sessionStorage.setItem(
      `${TURNSTILE_TOKEN_PREFIX}evt-clear`,
      JSON.stringify({ token: "tok", captured_at_ms: Date.now() }),
    );
    clearSession({ buyFlow: true });
    expect(window.sessionStorage.getItem(`${TURNSTILE_TOKEN_PREFIX}evt-clear`)).toBeNull();
  });
});
