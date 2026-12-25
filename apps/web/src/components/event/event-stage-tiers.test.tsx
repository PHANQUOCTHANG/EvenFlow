import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { TICKET_TIERS_HEADING_ID } from "@/components/event/ticket-tier-list";
import type { TicketTierSnapshot } from "@/lib/types/event";

import { EventStageTiers } from "./event-stage-tiers";

const TIERS: TicketTierSnapshot[] = [
  { id: "ga", name: "Phổ thông", price: 500_000, currency: "VND", availability: "AVAILABLE" },
  { id: "vip", name: "VIP", price: 1_500_000, currency: "VND", availability: "FEW_LEFT" },
];

describe("EventStageTiers", () => {
  it("hien thi so do san khau tuong tac va giu nguyen headingId cho aria-labelledby", () => {
    const { container } = render(<EventStageTiers tiers={TIERS} />);

    expect(screen.getByRole("heading", { level: 2, name: "Các hạng vé" })).toHaveAttribute(
      "id",
      TICKET_TIERS_HEADING_ID,
    );
    expect(screen.getByText("Sơ đồ khu vực sân khấu")).toBeInTheDocument();

    const vipZone = screen.getByRole("option", { name: /VIP/ });
    fireEvent.click(vipZone);

    expect(vipZone).toHaveAttribute("aria-selected", "true");
    expect(container.querySelector('[data-tier-id="vip"]')).toHaveAttribute("data-active", "true");

    // Tuan thu BR-A4: khong lo so luong ton kho cu the
    expect(screen.queryByText(/còn \d+/i)).not.toBeInTheDocument();
  });

  it("khong co hang ve: khong render so do san khau", () => {
    render(<EventStageTiers tiers={[]} />);
    expect(screen.queryByText("Sơ đồ khu vực sân khấu")).toBeNull();
    expect(screen.getByText(/Chưa có thông tin hạng vé/)).toBeInTheDocument();
  });

  it("chuyen doi 3D Isometric / Phang 2D bang switch va khong render <button> trong so do", () => {
    const { container } = render(<EventStageTiers tiers={TIERS} />);

    expect(container.querySelectorAll("button")).toHaveLength(0);
    const viewSwitch = screen.getByRole("switch", { name: "Chuyển góc nhìn sân khấu 3D" });
    expect(viewSwitch).toHaveAttribute("aria-checked", "true");
    expect(container.querySelector('[data-stage-mode="3d"]')).toBeInTheDocument();

    fireEvent.click(viewSwitch);
    expect(viewSwitch).toHaveAttribute("aria-checked", "false");
    expect(container.querySelector('[data-stage-mode="2d"]')).toBeInTheDocument();
  });
});
