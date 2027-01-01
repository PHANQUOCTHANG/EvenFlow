import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from "vitest";

import * as apiClient from "@/lib/api-client";
import { PaymentClientError } from "@/lib/payment-client";
import {
  confirmSandboxPayment,
  orderResultPath,
  parseSandboxRef,
  sandboxGatewayPath,
  sandboxRefFromInitiation,
  type SandboxPaymentRef,
} from "./sandbox-gateway";

const REF: SandboxPaymentRef = {
  paymentId: "pay-1",
  orderId: "ord-1",
  providerTxnId: "sbx_txn_pay-1_42",
  amount: 50000000,
};

describe("parseSandboxRef (EV-150)", () => {
  it("đọc đủ 4 trường từ URLSearchParams", () => {
    const q = new URLSearchParams("payment_id=pay-1&order_id=ord-1&provider_txn_id=sbx_txn_pay-1_42&amount=50000000");
    expect(parseSandboxRef(q)).toEqual(REF);
  });

  it("đọc từ object searchParams của Next (lấy phần tử đầu khi là mảng)", () => {
    expect(
      parseSandboxRef({ payment_id: ["pay-1", "x"], order_id: "ord-1", provider_txn_id: "sbx_txn_pay-1_42", amount: "50000000" }),
    ).toEqual(REF);
  });

  it.each([
    ["thiếu payment_id", { order_id: "o", provider_txn_id: "t", amount: "1" }],
    ["thiếu order_id", { payment_id: "p", provider_txn_id: "t", amount: "1" }],
    ["thiếu provider_txn_id", { payment_id: "p", order_id: "o", amount: "1" }],
    ["thiếu amount", { payment_id: "p", order_id: "o", provider_txn_id: "t" }],
    ["amount âm", { payment_id: "p", order_id: "o", provider_txn_id: "t", amount: "-5" }],
    ["amount thập phân", { payment_id: "p", order_id: "o", provider_txn_id: "t", amount: "1.5" }],
    ["amount vượt số nguyên an toàn", { payment_id: "p", order_id: "o", provider_txn_id: "t", amount: "99999999999999999999" }],
  ])("trả null khi %s", (_name, params) => {
    expect(parseSandboxRef(params)).toBeNull();
  });
});

describe("sandboxRefFromInitiation (EV-150)", () => {
  it("lấy amount từ redirect_url do sandbox server sinh, mã giao dịch từ kết quả khởi tạo", () => {
    expect(
      sandboxRefFromInitiation({
        paymentId: "pay-1",
        orderId: "ord-1",
        providerTxnId: "sbx_txn_pay-1_42",
        status: "PENDING",
        redirectUrl: "/checkout/evt/result?orderId=ord-1&provider=sandbox&amount=50000000&status=SUCCESS",
      }),
    ).toEqual(REF);
  });

  it("trả null khi redirect_url không có amount (không bịa số tiền)", () => {
    expect(
      sandboxRefFromInitiation({
        paymentId: "pay-1",
        orderId: "ord-1",
        providerTxnId: "sbx_txn_pay-1_42",
        status: "PENDING",
        redirectUrl: "/checkout/evt/result?orderId=ord-1&provider=sandbox",
      }),
    ).toBeNull();
  });

  it("trả null khi thiếu providerTxnId", () => {
    expect(
      sandboxRefFromInitiation({
        paymentId: "pay-1",
        orderId: "ord-1",
        status: "PENDING",
        redirectUrl: "/r?provider=sandbox&amount=1",
      }),
    ).toBeNull();
  });

  it("trả null khi giao dịch thuộc cổng khác dù có đủ các trường", () => {
    expect(
      sandboxRefFromInitiation({
        paymentId: "pay-1",
        orderId: "ord-1",
        providerTxnId: "momo_1",
        status: "PENDING",
        redirectUrl: "https://test-payment.momo.vn/pay?amount=50000000",
      }),
    ).toBeNull();
  });

  it("trả null khi redirect_url không phân tích được", () => {
    expect(
      sandboxRefFromInitiation({
        paymentId: "pay-1",
        orderId: "ord-1",
        providerTxnId: "t",
        status: "PENDING",
        redirectUrl: "http://[bad",
      }),
    ).toBeNull();
  });
});

describe("đường dẫn (EV-150)", () => {
  it("sandboxGatewayPath mang đủ tham chiếu và parse lại được", () => {
    const path = sandboxGatewayPath("evt 1", REF);
    expect(path.startsWith("/checkout/evt%201/sandbox-gateway?")).toBe(true);
    expect(parseSandboxRef(new URL(path, "http://x").searchParams)).toEqual(REF);
  });

  it("orderResultPath mã hoá tham số", () => {
    expect(orderResultPath("evt/1", "ord&1")).toBe("/checkout/evt%2F1/result?orderId=ord%261");
  });
});

describe("confirmSandboxPayment (EV-150, BR-O6)", () => {
  let fetchSpy: MockInstance<typeof apiClient.apiFetch>;

  beforeEach(() => {
    fetchSpy = vi.spyOn(apiClient, "apiFetch");
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("POST webhook sandbox không kèm phiên đăng nhập, gửi đúng tham chiếu và kết quả", async () => {
    fetchSpy.mockResolvedValue(new Response(JSON.stringify({ status: "ok" }), { status: 200 }));

    await confirmSandboxPayment(REF, "SUCCESS");

    expect(fetchSpy).toHaveBeenCalledTimes(1);
    const [path, init] = fetchSpy.mock.calls[0] as [string, apiClient.ApiFetchInit];
    expect(path).toBe("/v1/payments/webhook/sandbox");
    expect(init.method).toBe("POST");
    expect(init.auth).toBe(false);
    expect(JSON.parse(String(init.body))).toEqual({
      payment_id: "pay-1",
      order_id: "ord-1",
      provider_txn_id: "sbx_txn_pay-1_42",
      amount: "50000000",
      status: "SUCCESS",
    });
  });

  it("gửi status FAILED khi mô phỏng thất bại", async () => {
    fetchSpy.mockResolvedValue(new Response("{}", { status: 200 }));
    await confirmSandboxPayment(REF, "FAILED");
    const init = fetchSpy.mock.calls[0][1] as apiClient.ApiFetchInit;
    expect(JSON.parse(String(init.body)).status).toBe("FAILED");
  });

  it.each([
    [404, "NOT_FOUND"],
    [409, "HOLD_EXPIRED"],
    [422, "INVALID_INPUT"],
    [400, "INVALID_INPUT"],
    [500, "UNKNOWN"],
  ])("HTTP %i -> PaymentClientError %s (không giả thành công)", async (status, type) => {
    fetchSpy.mockResolvedValue(new Response("{}", { status }));
    const err = await confirmSandboxPayment(REF, "SUCCESS").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(PaymentClientError);
    expect((err as PaymentClientError).type).toBe(type);
    expect((err as PaymentClientError).status).toBe(status);
  });

  it("lỗi mạng -> NETWORK_ERROR", async () => {
    fetchSpy.mockRejectedValue(new TypeError("fetch failed"));
    const err = await confirmSandboxPayment(REF, "SUCCESS").catch((e: unknown) => e);
    expect((err as PaymentClientError).type).toBe("NETWORK_ERROR");
  });
});
