/** EV-154: backend bao su kien da huy -> hook khoa thanh toan, bao dung ly do, khong goi lai. */
import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import * as paymentClient from "@/lib/payment-client";
import { PaymentClientError } from "@/lib/payment-client";
import { usePaymentSession } from "./use-payment-session";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("usePaymentSession: su kien da huy (EV-154)", () => {
  it("EVENT_CANCELLED -> eventCancelled = true, khong coi la het han giu ve, khong gui lai", async () => {
    const spy = vi
      .spyOn(paymentClient, "initiatePayment")
      .mockRejectedValue(new PaymentClientError("Sự kiện đã bị hủy, không nhận thanh toán", "EVENT_CANCELLED", 409));

    const { result } = renderHook(() =>
      usePaymentSession({
        eventId: "evt-1",
        orderId: "ord-1",
        holdId: "hld-1",
        amount: 500000,
        expiresAt: new Date(Date.now() + 5 * 60 * 1000).toISOString(),
      }),
    );
    act(() => {
      result.current.setFormData({
        buyerName: "Nguyen Van A",
        buyerEmail: "nguyenvana@example.com",
        buyerPhone: "0901234567",
        method: "momo",
      });
    });

    await act(async () => {
      await result.current.submitPayment();
    });
    expect(result.current.eventCancelled).toBe(true);
    expect(result.current.holdExpired).toBe(false);
    expect(result.current.error).toBe("Sự kiện đã bị hủy, không nhận thanh toán");

    let second: unknown = "chua goi";
    await act(async () => {
      second = await result.current.submitPayment();
    });
    expect(second).toBeNull();
    expect(spy).toHaveBeenCalledTimes(1);
  });
});
