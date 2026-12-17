/** EV-154: khoi tao thanh toan cho su kien da huy -> loi rieng EVENT_CANCELLED, khong nham voi het han giu ve. */
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { EVENT_CANCELLED_PROBLEM, initiatePayment, PaymentClientError } from "@/lib/payment-client";
import { codeOf, installFetch, problem, rejection, resetEnv, seedSession, setupEnv } from "@/test-utils/fetch-mock";

beforeEach(() => {
  setupEnv();
  seedSession("acc-1", "ref-1");
});
afterEach(resetEnv);

const PAY = {
  eventId: "evt-1",
  orderId: "ord-1",
  holdId: "hld-1",
  amount: 500000,
  method: "vnpay" as const,
  buyerName: "Nguyen Van A",
  buyerEmail: "a@example.com",
  buyerPhone: "0901234567",
  idempotencyKey: "idem-pay-cancel",
  returnUrl: "https://web.test/checkout/evt-1/result?orderId=ord-1",
};

describe("initiatePayment: su kien da huy (EV-154)", () => {
  it("409 /problems/event-cancelled -> EVENT_CANCELLED kem detail tu server, goi dung 1 lan", async () => {
    let calls = 0;
    installFetch(() => {
      calls++;
      return problem(409, EVENT_CANCELLED_PROBLEM, "sự kiện đã bị hủy, không nhận thanh toán");
    });
    const err = await rejection(initiatePayment(PAY));
    expect(err).toBeInstanceOf(PaymentClientError);
    expect(codeOf(err)).toBe("EVENT_CANCELLED");
    expect((err as Error).message).toContain("sự kiện đã bị hủy");
    expect(calls).toBe(1);
  });

  it("thieu detail thi dung thong bao mac dinh", async () => {
    installFetch(
      () =>
        new Response(JSON.stringify({ type: EVENT_CANCELLED_PROBLEM, status: 409 }), {
          status: 409,
          headers: { "Content-Type": "application/problem+json" },
        }),
    );
    const err = await rejection(initiatePayment(PAY));
    expect(codeOf(err)).toBe("EVENT_CANCELLED");
    expect((err as Error).message).toBe("Sự kiện đã bị hủy, không nhận thanh toán");
  });

  it("409 type khac van la HOLD_EXPIRED", async () => {
    installFetch(() => problem(409, "about:blank", "don khong o trang thai HELD"));
    expect(codeOf(await rejection(initiatePayment(PAY)))).toBe("HOLD_EXPIRED");
  });
});
