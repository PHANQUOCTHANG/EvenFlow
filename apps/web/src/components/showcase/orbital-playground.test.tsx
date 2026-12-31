import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { OrbitalPlayground } from "./orbital-playground";

describe("OrbitalPlayground", () => {
  it("chuyen doi duoc giua cac trang thai sanh cho, xao tron T0, SSE va ADMITTED", () => {
    const { container } = render(<OrbitalPlayground admissionExpiresAt={Date.now() + 600_000} />);

    // Mac dinh o LOBBY (khong co rank)
    expect(screen.getByText("Phòng chờ chung")).toBeInTheDocument();
    expect(container.querySelector('[data-cosmos-state="LOBBY"]')).not.toBeNull();

    // Bam Xao tron T0 -> QUEUED
    fireEvent.click(screen.getByRole("button", { name: /Xáo trộn T0/ }));
    expect(screen.getByText("2480")).toBeInTheDocument();
    expect(container.querySelector('[data-cosmos-state="SHUFFLING"]')).not.toBeNull();

    // Bam Tut hang (-350) -> 2130 + delta pill
    fireEvent.click(screen.getByRole("button", { name: /Tụt hạng/ }));
    expect(screen.getByText("2130")).toBeInTheDocument();
    expect(screen.getByTestId("rank-delta-pill")).toHaveTextContent(/350/);

    // Bam Can luot (SSE)
    fireEvent.click(screen.getByRole("button", { name: /Cận lượt \(SSE\)/ }));
    expect(screen.getByText("36")).toBeInTheDocument();
    expect(container.querySelector('[data-cosmos-state="QUEUED_SSE"]')).not.toBeNull();

    // Bam Mo cong (ADMITTED)
    fireEvent.click(screen.getByRole("button", { name: /Mở cổng \(ADMITTED\)/ }));
    expect(screen.getByText(/Đã đến lượt bạn mua vé!/)).toBeInTheDocument();
    expect(container.querySelector('[data-cosmos-state="ADMITTED"]')).not.toBeNull();
  });
});
