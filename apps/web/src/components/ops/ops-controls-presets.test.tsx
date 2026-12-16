import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { OpsWarRoomSnapshot } from "@/lib/ops-service";
import * as opsService from "@/lib/ops-service";

import { OpsControlsPanel } from "./ops-controls";
import { OpsWarRoom } from "./ops-war-room";

function makeSnapshot(overrides: Partial<OpsWarRoomSnapshot> = {}): OpsWarRoomSnapshot {
  return {
    eventId: "evt-preset-1",
    eventTitle: "Orbital Preset Test",
    saleState: "ON_SALE",
    generatedAt: new Date("2026-10-15T10:00:00Z").toISOString(),
    funnel: { lobby: 100, queued: 200, admitted: 50, holding: 20, paid: 10, issued: 10 },
    admission: {
      ratePerSec: 25,
      mode: "AUTO",
      queueDepth: 200,
      overrideRatePerSec: null,
      paused: false,
      soldOut: false,
      stockZero: false,
      leaderPresent: true,
    },
    checkout: { p99Ms: 180, errorRate: 0, dbPoolUsage: 0.3, pods: 2 },
    inventory: [
      { tierId: "t1", name: "GA", quota: 500, held: 20, paid: 10, issued: 10, available: 460 },
    ],
    ai: { mode: "NORMAL", manualOverride: false, chatQueueLagSeconds: 1, budgetUsedRatio: 0.2 },
    sources: { waitingroom: "ok", ticketing: "ok", ai: "ok" },
    isSample: false,
    ...overrides,
  };
}

describe("OpsControlsPanel one-tap presets & OpsWarRoom health strip", () => {
  it("dien nhanh gia tri preset vao o nhap ma khong tu dong gui lenh", () => {
    const spyOverride = vi.spyOn(opsService, "setAdmitOverride");
    const onApplied = vi.fn();

    render(<OpsControlsPanel eventId="evt-preset-1" snapshot={makeSnapshot()} onApplied={onApplied} />);

    const preset100 = screen.getByRole("button", { name: "Chọn nhanh tốc độ 100 khách/giây" });
    expect(preset100.textContent).toBe("100/s");
    expect(preset100).toHaveAttribute("aria-pressed", "false");

    fireEvent.click(preset100);

    const rateInput = screen.getByLabelText("Tốc độ admit (khách/giây)") as HTMLInputElement;
    expect(rateInput.value).toBe("100");
    expect(preset100).toHaveAttribute("aria-pressed", "true");
    expect(spyOverride).not.toHaveBeenCalled();
    expect(onApplied).not.toHaveBeenCalled();

    spyOverride.mockRestore();
  });

  it("vo hieu hoa cac nut preset khi nguon waitingroom unavailable", () => {
    render(
      <OpsControlsPanel
        eventId="evt-preset-1"
        snapshot={makeSnapshot({
          sources: { waitingroom: "unavailable", ticketing: "ok", ai: "ok" },
        })}
        onApplied={vi.fn()}
      />,
    );

    for (const v of [10, 50, 100, 500]) {
      expect(
        screen.getByRole("button", { name: `Chọn nhanh tốc độ ${v} khách/giây` }),
      ).toBeDisabled();
    }
  });

  it("OpsWarRoom hien dai trang thai 3 nguon that va khong bao gio khang dinh 'binh thuong'", () => {
    render(
      <OpsWarRoom
        eventId="evt-preset-1"
        initialSnapshot={makeSnapshot({
          sources: { waitingroom: "ok", ticketing: "stale", ai: "unavailable" },
        })}
      />,
    );

    expect(screen.getByText(/Waitingroom:\s*Sẵn sàng/)).toBeInTheDocument();
    expect(screen.getByText(/Ticketing:\s*Cũ/)).toBeInTheDocument();
    expect(screen.getByText(/AI:\s*Mất kết nối/)).toBeInTheDocument();
    expect(document.body.textContent ?? "").not.toMatch(/bình thường/i);
  });
});
