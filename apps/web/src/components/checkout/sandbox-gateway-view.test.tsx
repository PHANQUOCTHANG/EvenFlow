import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from "vitest";

import { PaymentClientError } from "@/lib/payment-client";
import * as sandbox from "@/lib/sandbox-gateway";
import { SandboxGatewayView } from "./sandbox-gateway-view";

const REF: sandbox.SandboxPaymentRef = {
  paymentId: "pay-1",
  orderId: "ord-1",
  providerTxnId: "sbx_txn_pay-1_42",
  amount: 50000000,
};

describe("SandboxGatewayView (EV-150)", () => {
  let confirm: MockInstance<typeof sandbox.confirmSandboxPayment>;
  let navigate: ReturnType<typeof vi.fn<(href: string) => void>>;

  beforeEach(() => {
    confirm = vi.spyOn(sandbox, "confirmSandboxPayment");
    navigate = vi.fn<(href: string) => void>();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("hiển thị cảnh báo môi trường giả lập, mã đơn, mã giao dịch và số tiền", () => {
    render(<SandboxGatewayView eventId="evt-1" paymentRef={REF} navigate={navigate} />);
    expect(screen.getByText(/Cổng thanh toán giả lập/i)).toBeDefined();
    expect(screen.getByText(/không có tiền thật/i)).toBeDefined();
    expect(screen.getByText("ord-1")).toBeDefined();
    expect(screen.getByText("sbx_txn_pay-1_42")).toBeDefined();
    expect(screen.getByText("50.000.000 đ")).toBeDefined();
  });

  it("bấm 'Thanh toán thành công' gửi webhook SUCCESS rồi mới chuyển về trang kết quả", async () => {
    confirm.mockResolvedValue(undefined);
    render(<SandboxGatewayView eventId="evt-1" paymentRef={REF} navigate={navigate} />);

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /Thanh toán thành công/i }));
    });

    expect(confirm).toHaveBeenCalledWith(REF, "SUCCESS");
    expect(navigate).toHaveBeenCalledWith("/checkout/evt-1/result?orderId=ord-1");
  });

  it("bấm 'Mô phỏng thanh toán thất bại' gửi webhook FAILED", async () => {
    confirm.mockResolvedValue(undefined);
    render(<SandboxGatewayView eventId="evt-1" paymentRef={REF} navigate={navigate} />);

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /thất bại/i }));
    });

    expect(confirm).toHaveBeenCalledWith(REF, "FAILED");
    expect(navigate).toHaveBeenCalledTimes(1);
  });

  it("webhook lỗi: hiện thông báo, không chuyển trang, cho bấm lại", async () => {
    confirm.mockRejectedValueOnce(
      new PaymentClientError("Số tiền giao dịch không khớp với giá trị đơn hàng", "INVALID_INPUT", 422),
    );
    render(<SandboxGatewayView eventId="evt-1" paymentRef={REF} navigate={navigate} />);

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /Thanh toán thành công/i }));
    });

    expect(screen.getByText(/Số tiền giao dịch không khớp/i)).toBeDefined();
    expect(navigate).not.toHaveBeenCalled();

    confirm.mockResolvedValueOnce(undefined);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /Thanh toán thành công/i }));
    });
    expect(confirm).toHaveBeenCalledTimes(2);
    expect(navigate).toHaveBeenCalledTimes(1);
  });

  it("chống bấm đúp: đang gửi thì không gửi webhook lần hai", async () => {
    let resolve: () => void = () => {};
    confirm.mockImplementation(() => new Promise<void>((r) => (resolve = r)));
    render(<SandboxGatewayView eventId="evt-1" paymentRef={REF} navigate={navigate} />);

    const ok = screen.getByRole("button", { name: /Thanh toán thành công/i });
    fireEvent.click(ok);
    fireEvent.click(ok);
    fireEvent.click(screen.getByRole("button", { name: /thất bại/i }));

    await act(async () => {
      resolve();
    });
    expect(confirm).toHaveBeenCalledTimes(1);
  });

  it("lỗi không phải Error vẫn hiện thông báo chung", async () => {
    confirm.mockRejectedValueOnce("boom");
    render(<SandboxGatewayView eventId="evt-1" paymentRef={REF} navigate={navigate} />);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: /Thanh toán thành công/i }));
    });
    expect(screen.getAllByText(/Không gửi được kết quả thanh toán/i).length).toBeGreaterThanOrEqual(1);
  });

  it("thiếu tham chiếu giao dịch: báo lỗi, không có nút gửi webhook", () => {
    render(<SandboxGatewayView eventId="evt-1" paymentRef={null} navigate={navigate} />);
    expect(screen.getByText(/Thiếu thông tin giao dịch/i)).toBeDefined();
    expect(screen.queryByRole("button", { name: /Thanh toán thành công/i })).toBeNull();
    expect(screen.getByRole("link", { name: /Quay lại chọn vé/i }).getAttribute("href")).toBe("/checkout/evt-1");
  });

  it("mặc định chuyển trang bằng window.location khi không truyền navigate", async () => {
    confirm.mockResolvedValue(undefined);
    const loc = { href: "http://localhost/" };
    vi.stubGlobal("location", loc);
    try {
      render(<SandboxGatewayView eventId="evt-1" paymentRef={REF} />);
      await act(async () => {
        fireEvent.click(screen.getByRole("button", { name: /Thanh toán thành công/i }));
      });
      expect(loc.href).toBe("/checkout/evt-1/result?orderId=ord-1");
    } finally {
      vi.unstubAllGlobals();
    }
  });
});
