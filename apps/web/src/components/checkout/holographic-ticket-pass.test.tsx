import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { HolographicTicketPass } from "./holographic-ticket-pass";

describe("HolographicTicketPass", () => {
  it("render ve dien tu kem QR that va khong chua chu DEMO khi khong truyen sampleLabel", () => {
    const { container } = render(
      <HolographicTicketPass
        code="ABCD1234"
        tierName="Vé VIP"
        eventTitle="Concert Mùa Thu"
        venue="Nhà hát Lớn"
        qrPayload="QR.SIGNED.DATA"
        qrLabel="Mã QR vé ABCD1234"
        qrHint="Quét mã tại cổng"
      />,
    );

    expect(screen.getByRole("img", { name: "Mã QR vé ABCD1234" })).toBeInTheDocument();
    expect(screen.getByText("ABCD1234")).toBeInTheDocument();
    expect(screen.queryByText(/DEMO/i)).toBeNull();

    const card = container.querySelector("article") as HTMLElement;
    card.getBoundingClientRect = () =>
      ({
        left: 0,
        top: 0,
        width: 320,
        height: 420,
        right: 320,
        bottom: 420,
        x: 0,
        y: 0,
        toJSON: () => {},
      }) as DOMRect;
    fireEvent.pointerMove(card, { clientX: 120, clientY: 80 });
    expect(card).toHaveAttribute("data-tilt-active", "true");

    fireEvent.pointerLeave(card);
    expect(card).toHaveAttribute("data-tilt-active", "false");
  });

  it("hien sampleLabel khi dung lam the mau o showcase", () => {
    render(
      <HolographicTicketPass
        code="EF-01"
        tierName="VIP"
        eventTitle="Sự kiện mẫu"
        venue="Hà Nội"
        qrPayload="SAMPLE"
        qrLabel="QR mẫu"
        qrHint="Minh hoạ"
        sampleLabel="Vé mẫu · Di chuột để nghiêng 3D"
      />,
    );

    expect(screen.getByText("Vé mẫu · Di chuột để nghiêng 3D")).toBeInTheDocument();
  });

  it("lat mat sau 3D de xem huong dan check-in va sao chep duoc ma ve", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.assign(navigator, { clipboard: { writeText } });

    const { container } = render(
      <HolographicTicketPass
        code="EF-9988"
        tierName="VIP"
        eventTitle="Concert Đêm"
        venue="Mỹ Đình"
        qrPayload="QR.9988"
        qrLabel="Mã QR vé EF-9988"
        qrHint="Quét tại cổng"
      />,
    );

    const card = container.querySelector("article") as HTMLElement;
    expect(card).toHaveAttribute("data-flipped", "false");

    fireEvent.click(screen.getByRole("button", { name: "Sao chép mã vé" }));
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith("EF-9988");
    });

    fireEvent.click(screen.getByRole("button", { name: "Mặt sau vé" }));
    expect(card).toHaveAttribute("data-flipped", "true");
    expect(screen.getByText(/Hướng dẫn vào cổng sự kiện/i)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Xem mã QR" }));
    expect(card).toHaveAttribute("data-flipped", "false");
    expect(screen.getByRole("img", { name: "Mã QR vé EF-9988" })).toBeInTheDocument();
  });
});
