import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { OrbitalStudioTabs } from "./orbital-studio-tabs";

describe("OrbitalStudioTabs", () => {
  it("hien 4 tab tuong tac va chuyen doi noi dung giua cac tab", () => {
    render(<OrbitalStudioTabs />);

    const waitingTab = screen.getByRole("tab", { name: /Sảnh chờ 3D & Odometer/i });
    const stageTab = screen.getByRole("tab", { name: /Sân khấu 3D Isometric/i });
    const passTab = screen.getByRole("tab", { name: /Vé 3D Holographic/i });
    const telemetryTab = screen.getByRole("tab", { name: /Biểu đồ Telemetry/i });

    expect(waitingTab).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("tabpanel")).toBeInTheDocument();

    fireEvent.click(stageTab);
    expect(stageTab).toHaveAttribute("aria-selected", "true");
    expect(waitingTab).toHaveAttribute("aria-selected", "false");
    expect(screen.getByText("SÂN KHẤU CHÍNH")).toBeInTheDocument();
    expect(screen.getAllByText("Orbit VIP (Mẫu)").length).toBeGreaterThan(0);

    fireEvent.click(passTab);
    expect(passTab).toHaveAttribute("aria-selected", "true");
    expect(screen.getByText("EF-ORBIT-2026-8899")).toBeInTheDocument();
    expect(screen.getByText("MẪU")).toBeInTheDocument();

    fireEvent.click(telemetryTab);
    expect(telemetryTab).toHaveAttribute("aria-selected", "true");
    expect(screen.getByText(/Phễu lưu lượng phòng chờ/i)).toBeInTheDocument();
    expect(screen.getByText(/Hiệu suất & cổng thanh toán/i)).toBeInTheDocument();
  });
});
