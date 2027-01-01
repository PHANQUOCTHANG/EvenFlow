/** Cong thanh toan gia lap cho phuong thuc `sandbox` (EV-150).
 *
 * Cong that (VNPay/MoMo/Stripe) tu goi webhook ve payment service sau khi khach tra tien. Sandbox thi khong co ai
 * goi, nen don nam mai o PENDING. Trang cong gia lap dong vai cong: khach chon "thanh cong" hoac "that bai",
 * trang goi `POST /v1/payments/webhook/sandbox`, roi moi quay ve trang ket qua.
 *
 * BR-O6 van giu: trang ket qua chi doi trang thai khi server da nhan webhook, khong bao gio tin redirect.
 */

import { apiFetch } from "@/lib/api-client";
import { PaymentClientError, type PaymentInitiationResult } from "@/lib/payment-client";

export type SandboxOutcome = "SUCCESS" | "FAILED";

/** Du lieu giao dich sandbox can de gui webhook. `amount` la so tien server da ghi tren giao dich (EV-200 AC-3). */
export interface SandboxPaymentRef {
  paymentId: string;
  orderId: string;
  providerTxnId: string;
  amount: number;
}

type ParamSource = URLSearchParams | Record<string, string | string[] | undefined>;

function pick(source: ParamSource, key: string): string {
  if (source instanceof URLSearchParams) return source.get(key) ?? "";
  const v = source[key];
  return (Array.isArray(v) ? v[0] : v) ?? "";
}

/** Doc tham chieu giao dich tu query; thieu hoac sai bat ky truong nao -> null (khong bia gia tri). */
export function parseSandboxRef(source: ParamSource): SandboxPaymentRef | null {
  const paymentId = pick(source, "payment_id").trim();
  const orderId = pick(source, "order_id").trim();
  const providerTxnId = pick(source, "provider_txn_id").trim();
  const amountRaw = pick(source, "amount").trim();
  if (!paymentId || !orderId || !providerTxnId || !/^\d+$/.test(amountRaw)) return null;
  const amount = Number(amountRaw);
  if (!Number.isSafeInteger(amount)) return null;
  return { paymentId, orderId, providerTxnId, amount };
}

/** Lay tham chieu tu ket qua khoi tao thanh toan; giao dich khong thuoc cong sandbox -> null. So tien doc tu redirect_url do sandbox server sinh ra. */
export function sandboxRefFromInitiation(result: PaymentInitiationResult): SandboxPaymentRef | null {
  let query: URLSearchParams;
  try {
    query = new URL(result.redirectUrl, "http://localhost").searchParams;
  } catch {
    return null;
  }
  if (query.get("provider") !== "sandbox") return null;
  const merged = new URLSearchParams(query);
  merged.set("payment_id", result.paymentId);
  merged.set("order_id", result.orderId);
  if (result.providerTxnId) merged.set("provider_txn_id", result.providerTxnId);
  return parseSandboxRef(merged);
}

/** Duong dan trang cong gia lap. */
export function sandboxGatewayPath(eventId: string, ref: SandboxPaymentRef): string {
  const q = new URLSearchParams({
    payment_id: ref.paymentId,
    order_id: ref.orderId,
    provider_txn_id: ref.providerTxnId,
    amount: String(ref.amount),
  });
  return `/checkout/${encodeURIComponent(eventId)}/sandbox-gateway?${q.toString()}`;
}

/** Duong dan trang ket qua don hang (tu tinh, khong nhan URL quay ve tu query de tranh open redirect). */
export function orderResultPath(eventId: string, orderId: string): string {
  return `/checkout/${encodeURIComponent(eventId)}/result?orderId=${encodeURIComponent(orderId)}`;
}

/** Gui webhook sandbox thay cho cong. Moi phan hoi khong 2xx deu reject: khong gia thanh cong. */
export async function confirmSandboxPayment(ref: SandboxPaymentRef, outcome: SandboxOutcome): Promise<void> {
  let res: Response;
  try {
    res = await apiFetch("/v1/payments/webhook/sandbox", {
      method: "POST",
      auth: false,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        payment_id: ref.paymentId,
        order_id: ref.orderId,
        provider_txn_id: ref.providerTxnId,
        amount: String(ref.amount),
        // Khong gui timestamp: dong ho may khach lech se bi server coi la replay; server tu lay gio cua no.
        status: outcome,
      }),
    });
  } catch {
    throw new PaymentClientError("Không kết nối được tới máy chủ thanh toán", "NETWORK_ERROR");
  }

  if (res.ok) return;

  switch (res.status) {
    case 404:
      throw new PaymentClientError("Không tìm thấy đơn hàng của giao dịch này", "NOT_FOUND", 404);
    case 409:
      throw new PaymentClientError(
        "Đơn hàng không còn ở trạng thái chờ thanh toán (có thể đã hết hạn giữ vé hoặc sự kiện bị hủy)",
        "HOLD_EXPIRED",
        409,
      );
    case 422:
      throw new PaymentClientError("Số tiền giao dịch không khớp với giá trị đơn hàng", "INVALID_INPUT", 422);
    case 400:
      throw new PaymentClientError(
        "Cổng sandbox từ chối giao dịch (cổng có thể đang tắt trên máy chủ)",
        "INVALID_INPUT",
        400,
      );
    default:
      throw new PaymentClientError("Máy chủ thanh toán gặp lỗi, vui lòng thử lại", "UNKNOWN", res.status);
  }
}
