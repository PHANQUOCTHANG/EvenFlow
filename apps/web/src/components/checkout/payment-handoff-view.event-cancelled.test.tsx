/** EV-154: su kien da huy -> bao dung ly do, khoa nut thanh toan, khong hien thong bao het han giu ve. */
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import * as paymentClient from "@/lib/payment-client";
import { PaymentClientError } from "@/lib/payment-client";
import { PaymentHandoffView } from "./payment-handoff-view";

const props = {
  eventId: "evt-rock-2026",
  eventTitle: "Rock Fest 2026",
  venue: "Sân vận động Mỹ Đình",
  orderId: "ord-test-1",
  holdId: "hld-test-1",
  tierName: "Vé VIP",
  quantity: 2,
  unitPrice: 500000,
  expiresAt: new Date(Date.now() + 10 * 60 * 1000).toISOString(),
};

beforeEach(() => {
  vi.spyOn(paymentClient, "listPaymentMethods").mockResolvedValue([
    { code: "sandbox", name: "Sandbox Mock", description: "", enabled: true, icon: "flask" },
  ]);
});
afterEach(() => {
  vi.restoreAllMocks();
});

describe("PaymentHandoffView: su kien da huy (EV-154)", () => {
  it("khoa nut thanh toan va bao su kien da huy", async () => {
    const spy = vi
      .spyOn(paymentClient, "initiatePayment")
      .mockRejectedValue(new PaymentClientError("Sự kiện đã bị hủy, không nhận thanh toán", "EVENT_CANCELLED", 409));

    render(<PaymentHandoffView {...props} />);
    await screen.findByLabelText(/Sandbox Mock/i);
    fireEvent.change(screen.getByLabelText(/Họ và tên người nhận/i), { target: { value: "Nguyễn Văn A" } });
    fireEvent.change(screen.getByLabelText(/Email nhận vé điện tử/i), { target: { value: "a@example.com" } });
    fireEvent.change(screen.getByLabelText(/Số điện thoại liên hệ/i), { target: { value: "0901234567" } });

    fireEvent.click(screen.getByRole("button", { name: /Thanh toán 1\.000\.000/i }));

    const btn = await screen.findByRole("button", { name: /^Sự kiện đã bị hủy$/i });
    expect(btn.hasAttribute("disabled")).toBe(true);
    expect(screen.getByText("Sự kiện đã bị hủy, không nhận thanh toán")).toBeDefined();
    expect(screen.queryByText(/Đã hết thời gian giữ vé/i)).toBeNull();
    expect(spy).toHaveBeenCalledTimes(1);
  });
});
