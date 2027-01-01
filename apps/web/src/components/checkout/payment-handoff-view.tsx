"use client";

import Link from "next/link";
import { useEffect } from "react";

import { Alert, Button, Card, Input, ServerExpiryCountdown } from "@/components/ui";
import { useT } from "@/components/i18n/locale-provider";
import { CheckIcon, CreditCardIcon, ShieldCheckIcon, ZapIcon } from "@/components/ui/icons";
import { usePaymentMethods } from "@/hooks/use-payment-methods";
import { usePaymentSession, type PaymentFormData } from "@/hooks/use-payment-session";
import { cn } from "@/lib/cn";
import { formatMoney } from "@/lib/money";
import type { PaymentInitiationResult, PaymentMethod } from "@/lib/payment-client";
import { sandboxGatewayPath, sandboxRefFromInitiation } from "@/lib/sandbox-gateway";

export interface PaymentHandoffViewProps {
  eventId: string;
  eventTitle: string;
  venue: string;
  orderId: string;
  holdId: string;
  tierName: string;
  quantity: number;
  unitPrice: number;
  expiresAt?: string;
  offsetMs?: number;
  onPaymentSuccess?: (result: PaymentInitiationResult) => void;
  className?: string;
}

export function PaymentHandoffView({
  eventId,
  eventTitle,
  venue,
  orderId,
  holdId,
  tierName,
  quantity,
  unitPrice,
  expiresAt,
  offsetMs = 0,
  onPaymentSuccess,
  className,
}: PaymentHandoffViewProps) {
  const totalAmount = unitPrice * quantity;
  const t = useT();
  const methodsState = usePaymentMethods();

  const {
    formData,
    setFormData,
    fieldErrors,
    submitting,
    holdExpired,
    eventCancelled,
    error,
    authRequired,
    forbidden,
    submitPayment,
  } = usePaymentSession({
    eventId,
    orderId,
    holdId,
    amount: totalAmount,
    expiresAt,
    offsetMs,
    onSuccess: (result) => {
      if (onPaymentSuccess) {
        onPaymentSuccess(result);
        return;
      }
      // EV-150: sandbox khong co cong that goi webhook -> di qua trang cong gia lap truoc khi ve trang ket qua.
      // Dua vao cong cua giao dich server tra ve, khong dua vao lua chon tren form: thu lai bang cong khac thi
      // server van tra giao dich cu.
      const sandboxRef = sandboxRefFromInitiation(result);
      if (sandboxRef) {
        window.location.href = sandboxGatewayPath(eventId, sandboxRef);
      } else if (result.redirectUrl) {
        window.location.href = result.redirectUrl;
      }
    },
  });
  // EV-154: su kien da huy cung khoa form nhu het han giu ve.
  const paymentClosed = holdExpired || eventCancelled;

  // Phuong thuc dang chon phai nam trong danh sach dang bat do backend tra (AC-13).
  const { status: methodsStatus, methods } = methodsState;
  useEffect(() => {
    if (methodsStatus !== "ready" || methods.length === 0) return;
    setFormData((prev) =>
      methods.some((m) => m.code === prev.method) ? prev : { ...prev, method: methods[0].code },
    );
  }, [methodsStatus, methods, setFormData]);

  const methodsReady = methodsState.status === "ready" && methodsState.methods.length > 0;
  const recipientReady =
    formData.buyerName.trim().length > 0 &&
    /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(formData.buyerEmail.trim()) &&
    /^[0-9+() -]{9,15}$/.test(formData.buyerPhone.trim());

  const handleInputChange = (field: keyof PaymentFormData, value: string) => {
    setFormData((prev) => ({ ...prev, [field]: value }));
  };

  const handleMethodChange = (value: string) => {
    setFormData((prev) => ({ ...prev, method: value as PaymentMethod }));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!methodsReady) return;
    await submitPayment();
  };

  return (
    <div className={cn("mx-auto max-w-content space-y-lg py-md", className)}>
      <header className="space-y-xs">
        <h1 className="text-headline-xl font-bold text-fg">Thanh toán đơn hàng</h1>
        <p className="text-body-md text-fg-muted">
          {eventTitle} &bull; {venue}
        </p>
      </header>

      {/* Mobile: ghim dong ho giu ve ngay duoi sticky header */}
      {expiresAt ? (
        <div className="sticky top-[68px] z-20 rounded-card border border-border bg-surface/95 p-sm shadow-card backdrop-blur-md lg:hidden">
          <ServerExpiryCountdown
            expiresAt={expiresAt}
            offsetMs={offsetMs}
            variant="hold"
          />
        </div>
      ) : null}

      {/* Cảnh báo khi hold hết hạn (BR-O2) */}
      {holdExpired ? (
        <Alert
          variant="error"
          title="Đã hết thời gian giữ vé (BR-O2)"
          className="mb-md"
        >
          <p className="mb-sm">
            Thời hạn giữ ghế 10:00 cho đơn hàng này đã kết thúc. Số vé đã được hoàn trả lại kho theo quy định. Vui lòng quay lại chọn lại vé.
          </p>
          <Link
            href={`/checkout/${eventId}`}
            className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-border-strong bg-surface px-md py-sm text-label-md text-fg hover:bg-surface-subtle"
          >
            Quay lại chọn vé
          </Link>
        </Alert>
      ) : null}

      {/* Lỗi submit khác nếu có */}
      {error && !holdExpired ? (
        <Alert
          variant="error"
          title={
            authRequired
              ? t("checkout.authRequired")
              : eventCancelled
                ? "Sự kiện đã bị hủy"
                : "Không thể khởi tạo thanh toán"
          }
          className="mb-md"
        >
          {forbidden ? (
            t("checkout.forbidden")
          ) : authRequired ? (
            <Link
              href="/auth/sign-in"
              className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-border-strong bg-surface px-md py-sm text-label-md text-fg hover:bg-surface-subtle"
            >
              {t("checkout.signInAction")}
            </Link>
          ) : (
            error
          )}
        </Alert>
      ) : null}

      <div className="grid grid-cols-1 items-start gap-lg lg:grid-cols-3">
        {/* Cột trái: Form thông tin & Chọn phương thức thanh toán */}
        <div className="space-y-lg lg:col-span-2">
          {/* Thông tin người nhận vé */}
          <Card className="space-y-md p-lg">
            <div className="flex flex-wrap items-center justify-between gap-sm">
              <h2 className="text-headline-sm text-fg">Thông tin người nhận vé</h2>
              {recipientReady ? (
                <span className="inline-flex items-center gap-xs rounded-full bg-success-soft px-sm py-xxs text-label-sm text-success">
                  <CheckIcon size={13} />
                  <span>Đủ thông tin</span>
                </span>
              ) : null}
            </div>
            <form onSubmit={handleSubmit} id="payment-form" className="space-y-md">
              <Input
                label="Họ và tên người nhận"
                placeholder="Ví dụ: Nguyễn Văn A"
                value={formData.buyerName}
                onChange={(e) => handleInputChange("buyerName", e.target.value)}
                error={fieldErrors.buyerName}
                disabled={submitting || paymentClosed}
                required
              />

              <Input
                label="Email nhận vé điện tử"
                type="email"
                placeholder="tenban@email.com"
                value={formData.buyerEmail}
                onChange={(e) => handleInputChange("buyerEmail", e.target.value)}
                error={fieldErrors.buyerEmail}
                helpText="Vé và mã QR check-in sẽ được gửi tới email này."
                disabled={submitting || paymentClosed}
                required
              />

              <Input
                label="Số điện thoại liên hệ"
                placeholder="0912 345 678"
                value={formData.buyerPhone}
                onChange={(e) => handleInputChange("buyerPhone", e.target.value)}
                error={fieldErrors.buyerPhone}
                disabled={submitting || paymentClosed}
                required
              />
            </form>
          </Card>

          {/* Phương thức thanh toán */}
          <Card className="space-y-md p-lg">
            <h2 className="text-headline-sm text-fg">Phương thức thanh toán</h2>
            <p className="text-body-sm text-fg-muted">
              Chọn cổng thanh toán an toàn được liên kết với EventFlow.
            </p>

            {methodsState.status === "loading" ? (
              <p role="status" className="text-body-sm text-fg-muted">
                {t("payment.methodsLoading")}
              </p>
            ) : null}

            {methodsState.status === "error" ? (
              <Alert variant="error" title={t("payment.methodsErrorTitle")}>
                <p className="mb-sm">{t("payment.methodsErrorBody")}</p>
                <Button variant="secondary" onClick={methodsState.retry}>
                  {t("payment.methodsRetry")}
                </Button>
              </Alert>
            ) : null}

            {methodsState.status === "ready" && methodsState.methods.length === 0 ? (
              <Alert variant="warning">{t("payment.methodsEmpty")}</Alert>
            ) : null}

            {methodsReady ? (
              <fieldset className="space-y-sm">
                <legend className="mb-xs text-label-md text-fg">Chọn cổng thanh toán</legend>
                <div className="grid grid-cols-1 gap-sm">
                  {methodsState.methods.map((m) => {
                    const selected = formData.method === m.code;
                    const disabled = submitting || paymentClosed;
                    const MethodIcon =
                      m.code === "sandbox"
                        ? ZapIcon
                        : m.code === "stripe"
                          ? CreditCardIcon
                          : ShieldCheckIcon;

                    return (
                      <label
                        key={m.code}
                        className={cn(
                          "ef-focus-ring flex items-center justify-between gap-md rounded-card border p-md transition-all",
                          disabled ? "cursor-not-allowed opacity-60" : "cursor-pointer",
                          selected
                            ? "border-primary bg-info-soft/45 shadow-card"
                            : "border-border bg-surface hover:border-primary/40 hover:bg-surface-subtle/40",
                        )}
                      >
                        <input
                          type="radio"
                          name="payment-method"
                          value={m.code}
                          checked={selected}
                          onChange={() => handleMethodChange(m.code)}
                          disabled={disabled}
                          className="sr-only"
                        />
                        <span className="flex min-w-0 items-center gap-sm">
                          <span
                            aria-hidden="true"
                            className={cn(
                              "flex h-10 w-10 shrink-0 items-center justify-center rounded-control border transition-colors",
                              selected
                                ? "border-primary bg-primary text-primary-fg"
                                : "border-border bg-surface-subtle text-fg-muted",
                            )}
                          >
                            <MethodIcon size={18} />
                          </span>
                          <span className="flex min-w-0 flex-col gap-xxs">
                            <span className="flex flex-wrap items-center gap-xs text-label-lg text-fg">
                              <span>{m.name}</span>
                              <span
                                className={cn(
                                  "rounded-full px-xs py-0.5 text-label-sm",
                                  m.code === "sandbox"
                                    ? "bg-warning-soft text-warning-fg"
                                    : "bg-neutral-soft text-fg-muted",
                                )}
                              >
                                {m.code === "sandbox" ? "Thử nghiệm" : "Trực tuyến"}
                              </span>
                            </span>
                            {m.description ? (
                              <span className="text-body-sm text-fg-muted">{m.description}</span>
                            ) : null}
                          </span>
                        </span>

                        <span
                          aria-hidden="true"
                          className={cn(
                            "flex h-5 w-5 shrink-0 items-center justify-center rounded-full border transition-colors",
                            selected
                              ? "border-primary bg-primary text-primary-fg"
                              : "border-border-strong bg-surface",
                          )}
                        >
                          {selected ? <CheckIcon size={12} /> : null}
                        </span>
                      </label>
                    );
                  })}
                </div>
              </fieldset>
            ) : null}
          </Card>
        </div>

        {/* Cột phải: Tóm tắt đơn hàng & Đồng hồ giữ vé */}
        <aside className="space-y-md lg:sticky lg:top-20 lg:col-span-1 lg:self-start">
          <Card className="sticky bottom-2 z-20 space-y-md bg-surface/95 p-md shadow-float backdrop-blur-md sm:p-lg lg:static lg:shadow-card">
            {/* Đồng hồ giữ vé 10:00 (BR-O2) - mobile da co thanh ghim phia tren */}
            {expiresAt ? (
              <div className="hidden border-b border-border pb-md lg:block">
                <ServerExpiryCountdown
                  expiresAt={expiresAt}
                  offsetMs={offsetMs}
                  variant="hold"
                />
              </div>
            ) : null}

            <h2 className="text-headline-sm text-fg">Tóm tắt đơn hàng</h2>

            <div className="space-y-sm text-body-sm">
              <div className="flex justify-between">
                <span className="text-fg-muted">Hạng vé</span>
                <span className="font-semibold text-fg">{tierName}</span>
              </div>
              <div className="flex justify-between">
                <span className="text-fg-muted">Số lượng</span>
                <span className="font-semibold text-fg">{quantity} vé</span>
              </div>
              <div className="flex justify-between">
                <span className="text-fg-muted">Đơn giá</span>
                <span className="text-fg">{formatMoney(unitPrice, "VND")}</span>
              </div>
              <div className="flex justify-between border-t border-border pt-sm text-headline-sm">
                <span className="text-fg">Tổng thanh toán</span>
                {/* Khong dung text-accent: --ef-accent chi 2.18:1 tren nen trang (tokens.css cam dung lam mau chu). */}
                <span className="font-bold text-warning-fg">
                  {formatMoney(totalAmount, "VND")}
                </span>
              </div>
            </div>

            <div className="pt-sm">
              <Button
                type="submit"
                form="payment-form"
                variant="primary"
                disabled={submitting || paymentClosed || !methodsReady}
                loading={submitting}
                onClick={handleSubmit}
                className="w-full py-md text-label-md"
              >
                {holdExpired
                  ? "Hết hạn giữ vé"
                  : eventCancelled
                    ? "Sự kiện đã bị hủy"
                  : `Thanh toán ${formatMoney(totalAmount, "VND")}`}
              </Button>
            </div>

            <p className="flex items-start gap-xs text-body-sm text-fg-muted">
              <ShieldCheckIcon size={15} className="mt-0.5 shrink-0 text-success" />
              <span>
                Bằng việc bấm thanh toán, bạn đồng ý với Điều khoản mua vé của EventFlow. Giao dịch
                được bảo vệ và mã hóa SSL 256-bit.
              </span>
            </p>
          </Card>
        </aside>
      </div>
    </div>
  );
}
