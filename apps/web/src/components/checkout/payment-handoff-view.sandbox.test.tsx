import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import * as paymentClient from "@/lib/payment-client";
import { PaymentHandoffView } from "./payment-handoff-view";

const METHODS: paymentClient.PaymentMethodInfo[] = [
  { code: "sandbox", name: "Sandbox Mock", description: "Giả lập", enabled: true, icon: "flask" },
  { code: "vnpay", name: "VNPay", description: "VNPAY-QR", enabled: true, icon: "vnpay" },
];

const props = {
  eventId: "evt-1",
  eventTitle: "Rock Fest",
  venue: "Mỹ Đình",
  orderId: "ord-1",
  holdId: "hld-1",
  tierName: "VIP",
  quantity: 1,
  unitPrice: 500000,
  expiresAt: new Date(Date.now() + 10 * 60 * 1000).toISOString(),
};

describe("PaymentHandoffView → cổng giả lập sandbox (EV-150)", () => {
  let loc: { href: string };

  beforeEach(() => {
    vi.restoreAllMocks();
    vi.spyOn(paymentClient, "listPaymentMethods").mockResolvedValue(METHODS);
    loc = { href: "http://localhost/checkout/evt-1/payment" };
    vi.stubGlobal("location", loc);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  async function fillAndSubmit(method?: RegExp) {
    render(<PaymentHandoffView {...props} />);
    await screen.findByLabelText(/Sandbox Mock/i);
    if (method) fireEvent.click(screen.getByLabelText(method));
    fireEvent.change(screen.getByLabelText(/Họ và tên người nhận/i), { target: { value: "Nguyễn Văn A" } });
    fireEvent.change(screen.getByLabelText(/Email nhận vé điện tử/i), { target: { value: "a@example.com" } });
    fireEvent.change(screen.getByLabelText(/Số điện thoại liên hệ/i), { target: { value: "0901234567" } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /Thanh toán 500\.000/i }));
    });
  }

  it("phương thức sandbox: chuyển sang trang cổng giả lập thay vì nhảy thẳng về trang kết quả", async () => {
    vi.spyOn(paymentClient, "initiatePayment").mockResolvedValue({
      paymentId: "pay-1",
      orderId: "ord-1",
      providerTxnId: "sbx_txn_1",
      status: "PENDING",
      redirectUrl: "/checkout/evt-1/result?orderId=ord-1&provider=sandbox&amount=500000&status=SUCCESS",
    });

    await fillAndSubmit();

    await vi.waitFor(() => {
      expect(loc.href).toBe(
        "/checkout/evt-1/sandbox-gateway?payment_id=pay-1&order_id=ord-1&provider_txn_id=sbx_txn_1&amount=500000",
      );
    });
  });

  it("sandbox nhưng phản hồi thiếu amount: giữ redirect_url của server (không bịa số tiền)", async () => {
    vi.spyOn(paymentClient, "initiatePayment").mockResolvedValue({
      paymentId: "pay-1",
      orderId: "ord-1",
      providerTxnId: "sbx_txn_1",
      status: "PENDING",
      redirectUrl: "/checkout/evt-1/result?orderId=ord-1&provider=sandbox",
    });

    await fillAndSubmit();

    await vi.waitFor(() => {
      expect(loc.href).toBe("/checkout/evt-1/result?orderId=ord-1&provider=sandbox");
    });
  });

  it("chọn VNPay để thử lại nhưng server trả giao dịch sandbox cũ: vẫn qua trang cổng giả lập", async () => {
    vi.spyOn(paymentClient, "initiatePayment").mockResolvedValue({
      paymentId: "pay-1",
      orderId: "ord-1",
      providerTxnId: "sbx_txn_1",
      status: "PENDING",
      redirectUrl: "/checkout/evt-1/result?orderId=ord-1&provider=sandbox&amount=500000&status=SUCCESS",
    });

    await fillAndSubmit(/VNPay/);

    await vi.waitFor(() => {
      expect(loc.href).toBe(
        "/checkout/evt-1/sandbox-gateway?payment_id=pay-1&order_id=ord-1&provider_txn_id=sbx_txn_1&amount=500000",
      );
    });
  });

  it("cổng khác (VNPay): vẫn chuyển tới redirect_url của cổng", async () => {
    vi.spyOn(paymentClient, "initiatePayment").mockResolvedValue({
      paymentId: "pay-1",
      orderId: "ord-1",
      providerTxnId: "vnp_1",
      status: "PENDING",
      redirectUrl: "https://sandbox.vnpayment.vn/paymentv2/vpcpay.html?amount=500000",
    });

    await fillAndSubmit(/VNPay/);

    await vi.waitFor(() => {
      expect(loc.href).toBe("https://sandbox.vnpayment.vn/paymentv2/vpcpay.html?amount=500000");
    });
  });
});
