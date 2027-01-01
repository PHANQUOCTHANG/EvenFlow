"use client";

import Link from "next/link";

import { Alert, Badge, Button, Card, Spinner } from "@/components/ui";
import { CheckoutStepper } from "@/components/checkout/checkout-stepper";
import { ETicketCard } from "@/components/checkout/e-ticket-card";
import { PrinterIcon } from "@/components/ui/icons";
import { useT } from "@/components/i18n/locale-provider";
import { useIssuedTickets, useOrderStatus } from "@/hooks/use-order-status";
import { cn } from "@/lib/cn";
import { formatMoney } from "@/lib/money";
import type { OrderDetails } from "@/lib/payment-client";

export interface OrderResultViewProps {
  eventId: string;
  orderId: string;
  initialOrder?: OrderDetails | null;
  className?: string;
}

export function OrderResultView({
  eventId,
  orderId,
  initialOrder,
  className,
}: OrderResultViewProps) {
  const t = useT();
  const { order, status, loading, error, refresh } = useOrderStatus({
    orderId,
    eventId,
    initialDetails: initialOrder,
  });
  // PAID -> lay ve kem QR that (AC-15). Chua phat hanh thi pending + thu lai co gioi han; khong bao gio QR demo.
  const issued = useIssuedTickets(orderId, status === "PAID" && order !== null, { onRetry: refresh });

  // Khong bia gia tri: thieu du lieu thi de trong, khong dien ten/so luong mac dinh.
  const eventTitle = order?.eventTitle ?? "";
  const venue = order?.venue ?? "";
  const tierName = order?.tierName ?? "";
  const quantity = order?.quantity ?? 0;
  const totalAmount = order?.totalAmount ?? 0;
  const tierNameById = new Map((order?.items ?? []).map((it) => [it.ticketTypeId, it.tierName]));

  // Thu lai thanh toan can du orderId + holdId + hang ve + so luong (trang thanh toan tu choi neu thieu).
  const firstItem = order?.items?.[0];
  const retryPaymentHref =
    order?.holdId && firstItem
      ? `/checkout/${eventId}/payment?${new URLSearchParams({
          orderId,
          holdId: order.holdId,
          tierId: firstItem.ticketTypeId,
          quantity: String(order.quantity),
        }).toString()}`
      : `/checkout/${eventId}`;

  // 403 forbidden: hien thong bao ke ca khi da co don PENDING tren man hinh (khong spinner, khong nut kiem tra, khong poll).
  const blocked = error?.type === "FORBIDDEN";
  // Loi cuoi cung (403/404/401) tren don PENDING: dung spinner im lang, bao ro ly do. Don da co ket qua thi giu muc cua trang thai do.
  const terminalError = error !== null && (blocked || error.type === "NOT_FOUND" || error.type === "AUTH_REQUIRED");
  // AC-7: het phien ca khi chua co don (GET dau tien 401) -> moi dang nhap, khong "Thu lai".
  const authExpired = error?.type === "AUTH_REQUIRED";
  const showErrorCard = error !== null && (order === null || (status === "PENDING" && terminalError));
  // AC-8: chi render doan than khi co noi dung (loi het phien chi co tieu de).
  const errorBody =
    error === null || authExpired
      ? null
      : error.type === "NOT_FOUND"
        ? t("result.notFoundBody")
        : error.type === "FORBIDDEN"
          ? t("checkout.forbidden")
          : t("result.loadErrorBody");
  // AC-9: phat hanh ve dung vi het phien -> moi dang nhap (mot loi moi duy nhat tren trang).
  const ticketsAuthRequired = issued.authRequired && !(showErrorCard && authExpired);

  const handlePrint = () => {
    if (typeof window !== "undefined") {
      window.print();
    }
  };

  return (
    <div className={cn("mx-auto max-w-4xl space-y-lg py-md", className)}>
      <CheckoutStepper currentStep="result" />

      <header className="space-y-xs print:hidden">
        <h1 className="text-headline-xl text-fg">Kết quả đơn hàng</h1>
        <p className="text-body-md text-fg-muted">
          Mã đơn: <span className="font-mono font-semibold text-fg">{orderId}</span>
          {eventTitle ? <> &bull; {eventTitle}</> : null}
        </p>
      </header>

      {/* 0. Khong lay duoc don (404 / loi mang): bao loi + thu lai, khong bia du lieu (AC-14) */}
      {showErrorCard && error !== null && (
        <Card className="space-y-md p-xl text-center">
          <Alert
            variant="error"
            title={
              error.type === "NOT_FOUND"
                ? t("result.notFoundTitle")
                : authExpired
                  ? t("checkout.authRequired")
                  : t("result.loadErrorTitle")
            }
            className="text-left"
          >
            {errorBody !== null ? <p className="text-body-sm">{errorBody}</p> : null}
          </Alert>
          {authExpired ? (
            <Link
              href="/auth/sign-in"
              className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-transparent bg-primary px-md py-sm text-label-md text-primary-fg hover:bg-primary-hover"
            >
              {t("checkout.signInAction")}
            </Link>
          ) : null}
          {error.type !== "NOT_FOUND" && error.type !== "FORBIDDEN" && !authExpired ? (
            <Button variant="secondary" loading={loading} onClick={refresh}>
              {t("result.retry")}
            </Button>
          ) : null}
        </Card>
      )}

      {/* 1. Trạng thái PENDING: Webhook chậm hoặc đang chờ cổng phản hồi (AC-4, BR-O6) */}
      {status === "PENDING" && !showErrorCard && (
        <Card className="space-y-md p-xl text-center">
          <div className="flex justify-center">
            <Spinner size="lg" aria-label="Đang xác nhận" />
          </div>

          <div className="space-y-xs">
            <h2 className="text-headline-md text-fg">Đang xác nhận thanh toán</h2>
            <p className="mx-auto max-w-lg text-body-md text-fg-muted">
              Hệ thống đang chờ tín hiệu xác nhận giao dịch từ cổng thanh toán. Quá trình này có thể mất vài giây đến 1 phút.
            </p>
          </div>

          <Alert variant="info" className="mx-auto max-w-lg text-left">
            <p className="text-body-sm">
              <strong>Lưu ý:</strong> Vui lòng <strong>không</strong> đóng trình duyệt hoặc bấm thanh toán lại để tránh trừ tiền trùng lặp (BR-O5). Trang sẽ tự động cập nhật ngay khi nhận được xác nhận.
            </p>
          </Alert>

          <div className="pt-sm">
            <Button
              variant="secondary"
              loading={loading}
              onClick={refresh}
              className="text-label-md"
            >
              Kiểm tra trạng thái ngay
            </Button>
          </div>
        </Card>
      )}

      {/* 2. Trạng thái PAID / ISSUED: Thanh toán thành công & Vé điện tử (AC-5, BR-O8) */}
      {status === "PAID" && (
        <div className="space-y-lg">
          <Card className="bg-success-soft print:hidden">
            <div className="flex flex-col gap-md p-sm md:flex-row md:items-center md:justify-between">
              <div className="space-y-xs">
                <div className="flex items-center gap-xs">
                  <Badge variant="paid">Đã thanh toán thành công</Badge>
                  <span className="text-body-sm text-fg-muted">
                    {order?.paidAt ? new Date(order.paidAt).toLocaleString("vi-VN") : "Vừa xong"}
                  </span>
                </div>
                {issued.tickets.length > 0 ? (
                  <>
                    <h2 className="text-headline-lg text-fg">Vé điện tử của bạn đã sẵn sàng!</h2>
                    <p className="text-body-md text-fg-muted">
                      Thông tin vé đã được lưu vào hệ thống EventFlow và gửi tới email của bạn.
                    </p>
                  </>
                ) : (
                  <>
                    <h2 className="text-headline-lg text-fg">{t("result.paidIssuingTitle")}</h2>
                    <p className="text-body-md text-fg-muted">{t("result.paidIssuingBody")}</p>
                  </>
                )}
              </div>

              <div className="flex flex-wrap gap-xs print:hidden">
                <Button variant="secondary" onClick={handlePrint} className="inline-flex items-center gap-xs">
                  <PrinterIcon size={16} />
                  <span>In / Tải vé</span>
                </Button>
                <Link
                  href="/"
                  className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-border-strong bg-surface px-md py-sm text-label-md text-fg hover:bg-surface-subtle"
                >
                  Về trang chủ
                </Link>
              </div>
            </div>
          </Card>

          {/* Danh sach ve dien tu: moi ve mot khung QR tu qr_payload that (AC-15, BR-O8) */}
          <section aria-label="Danh sách vé điện tử" className="space-y-md">
            <div className="flex items-baseline justify-between gap-sm">
              <h3 className="text-headline-md text-fg">Vé điện tử của bạn</h3>
              <span className="text-body-md tabular-nums text-fg-muted">{quantity} vé</span>
            </div>

            {issued.pending ? (
              <Card className="space-y-sm p-lg text-center">
                <div className="flex justify-center">
                  <Spinner size="lg" aria-label={t("result.ticketsPendingTitle")} />
                </div>
                <p role="status" className="text-headline-sm text-fg">
                  {t("result.ticketsPendingTitle")}
                </p>
                <p className="text-body-sm text-fg-muted">{t("result.ticketsPendingBody")}</p>
              </Card>
            ) : null}

            {issued.forbidden ? (
              <Alert variant="error" title={t("checkout.forbidden")} />
            ) : null}

            {ticketsAuthRequired ? (
              <Card className="space-y-md p-lg text-center">
                <Alert variant="error" title={t("checkout.authRequired")} className="text-left" />
                <Link
                  href="/auth/sign-in"
                  className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-transparent bg-primary px-md py-sm text-label-md text-primary-fg hover:bg-primary-hover"
                >
                  {t("checkout.signInAction")}
                </Link>
              </Card>
            ) : null}

            {issued.failed && !issued.authRequired ? (
              <Alert variant="warning" title={t("result.ticketsFailedTitle")}>
                <p className="mb-sm text-body-sm">{t("result.ticketsFailedBody")}</p>
                <Button variant="secondary" onClick={issued.retry}>
                  {t("result.ticketsRetry")}
                </Button>
              </Alert>
            ) : null}

            {/* Moi ve mot the cuong ve; QR tu payload da ky (khong co QR demo). */}
            <div className="grid grid-cols-1 gap-lg sm:grid-cols-2 print:grid-cols-2">
              {issued.tickets.map((ticket) => (
                <ETicketCard
                  key={ticket.ticketId}
                  ticketId={ticket.ticketId}
                  qrPayload={ticket.qrPayload}
                  status={ticket.status}
                  eventTitle={eventTitle}
                  venue={venue}
                  tierName={tierNameById.get(ticket.ticketTypeId) || tierName}
                  orderId={orderId}
                />
              ))}
            </div>
          </section>
        </div>
      )}

      {/* 3. Trạng thái FAILED: Thanh toán thất bại (AC-6) */}
      {status === "FAILED" && (
        <Card className="space-y-md p-xl text-center">
          <Alert variant="error" title="Thanh toán không thành công" className="text-left">
            <p className="mb-xs text-body-sm">
              {order?.failureReason ||
                "Giao dịch bị từ chối hoặc không thể xử lý bởi cổng thanh toán. Tài khoản của bạn chưa bị trừ tiền."}
            </p>
            <p className="text-body-sm text-fg-muted">
              Mã giao dịch lỗi: <span className="font-mono">{orderId}</span>
            </p>
          </Alert>

          <div className="flex justify-center gap-sm pt-sm">
            <Link
              href={retryPaymentHref}
              className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-transparent bg-primary px-md py-sm text-label-md text-primary-fg hover:bg-primary-hover"
            >
              Thử thanh toán lại
            </Link>
            <Link
              href={`/checkout/${eventId}`}
              className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-border-strong bg-surface px-md py-sm text-label-md text-fg hover:bg-surface-subtle"
            >
              Chọn lại vé
            </Link>
          </div>
        </Card>
      )}

      {/* 4. Trạng thái EXPIRED: Quá hạn giữ ghế giữa lúc thanh toán (AC-3, AC-6, BR-O2) */}
      {status === "EXPIRED" && (
        <Card className="space-y-md p-xl text-center">
          <Alert
            variant="error"
            title="Phiên giữ vé đã hết hạn (BR-O2)"
            className="text-left"
          >
            <p className="text-body-sm">
              Thời gian giữ chỗ 10:00 cho đơn hàng này đã kết thúc trước khi thanh toán hoàn tất. Toàn bộ số vé đã được tự động hoàn trả lại kho theo quy tắc chống oversell.
            </p>
          </Alert>

          <p className="text-body-sm text-fg-muted">
            Bạn không bị trừ bất kỳ khoản tiền nào cho giao dịch này. Vui lòng quay lại màn hình chọn vé để bắt đầu lượt mới.
          </p>

          <div className="pt-sm">
            <Link
              href={`/checkout/${eventId}`}
              className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-transparent bg-primary px-lg py-sm text-label-md text-primary-fg hover:bg-primary-hover"
            >
              Quay lại chọn vé
            </Link>
          </div>
        </Card>
      )}

      {/* 5. Trạng thái CANCELLED: Đơn hàng đã huỷ */}
      {status === "CANCELLED" && (
        <Card className="space-y-md p-xl text-center">
          <Alert variant="warning" title="Đơn hàng đã được huỷ" className="text-left">
            <p className="text-body-sm">
              Đơn hàng này đã được đánh dấu huỷ. Nếu bạn cần hỗ trợ, vui lòng liên hệ trung tâm chăm sóc khách hàng.
            </p>
          </Alert>

          <div className="pt-sm">
            <Link
              href="/"
              className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-border-strong bg-surface px-md py-sm text-label-md text-fg hover:bg-surface-subtle"
            >
              Về trang chủ
            </Link>
          </div>
        </Card>
      )}

      {/* Tóm tắt thanh toán chung */}
      {order !== null ? (
        <Card aria-label="Tóm tắt thanh toán" role="region" className="print:hidden">
          <dl className="space-y-sm p-sm text-body-md">
            <div className="flex items-center justify-between gap-sm">
              <dt className="text-fg-muted">Hạng vé</dt>
              <dd className="text-right text-fg">
                {tierName} <span className="tabular-nums text-fg-muted">× {quantity}</span>
              </dd>
            </div>
            <div className="flex items-center justify-between gap-sm border-t border-border pt-sm">
              <dt className="text-headline-sm text-fg">Tổng thanh toán</dt>
              <dd className="text-headline-md tabular-nums text-primary">{formatMoney(totalAmount, "VND")}</dd>
            </div>
          </dl>
        </Card>
      ) : null}
    </div>
  );
}
