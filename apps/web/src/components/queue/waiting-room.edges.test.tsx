import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { LocaleProvider } from "@/components/i18n/locale-provider";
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

vi.mock("@/components/assistant/chat-panel", () => ({
  ChatPanel: ({ isOpen, onClose }: { isOpen: boolean; onClose: () => void }) =>
    isOpen ? (
      <div data-testid="mock-chat-panel">
        <button type="button" onClick={onClose}>
          Close AI
        </button>
      </div>
    ) : null,
}));

function jsonResponse(data: unknown, status = 200) {
  return new Response(JSON.stringify(data), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function renderWaiting(eventId = "evt-edge") {
  return render(
    <LocaleProvider>
      <WaitingRoom eventId={eventId} eventTitle="Edge Concert" />
    </LocaleProvider>,
  );
}

describe("WaitingRoom edge states & error branches", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    mockPush.mockClear();
    window.sessionStorage.clear();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    window.sessionStorage.clear();
  });

  it("shows OTP required alert when join returns 403 /problems/otp-required", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({ type: "/problems/otp-required", detail: "otp needed" }, 403),
    );

    renderWaiting();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });

    const alert = screen.getByRole("alert");
    expect(alert).toBeInTheDocument();
    expect(screen.getByRole("link")).toHaveAttribute("href", "/auth/sign-in");
  });

  it("shows device required alert when join returns 403 /problems/device-required", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({ type: "/problems/device-required", detail: "device needed" }, 403),
    );

    renderWaiting();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });

    const alert = screen.getByRole("alert");
    expect(alert).toBeInTheDocument();
    expect(screen.getByRole("link")).toHaveAttribute("href", "/auth/sign-in");
  });

  it("shows verification message on generic 403 and network error message on fetch rejection", async () => {
    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(jsonResponse({ detail: "forbidden" }, 403))
      .mockRejectedValueOnce(new TypeError("network down"));

    const { unmount } = renderWaiting("evt-403");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(screen.getByText("Yêu cầu cần xác minh thêm trước khi vào phòng chờ.")).toBeInTheDocument();
    unmount();

    renderWaiting("evt-net");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(screen.getByText("Đã xảy ra lỗi mạng khi tham gia phòng chờ. Vui lòng thử lại.")).toBeInTheDocument();
  });

  it("renders requeue action on EXPIRED status and opens/closes ChatPanel", async () => {
    window.sessionStorage.setItem("ef:queue:token:evt-exp", "tok-exp");
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      jsonResponse({ state: "EXPIRED", rank: -1, poll_after_ms: 5000 }),
    );

    renderWaiting("evt-exp");
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });

    expect(screen.getByRole("button", { name: "Xếp hàng lại" })).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /Mở trợ lý ảo AI/ }));
    expect(screen.getByTestId("mock-chat-panel")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Close AI" }));
    expect(screen.queryByTestId("mock-chat-panel")).not.toBeInTheDocument();
  });
});
