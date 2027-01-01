"use client";

import { TicketQr } from "@/components/checkout/ticket-qr";
import { useT } from "@/components/i18n/locale-provider";
import { cn } from "@/lib/cn";

export interface ETicketCardProps {
  ticketId: string;
  /** Payload QR da ky tu server (AC-15). */
  qrPayload: string;
  /** Trang thai ve tu server (ISSUED, ...). */
  status: string;
  eventTitle: string;
  venue: string;
  tierName: string;
  orderId: string;
  className?: string;
}

/** Ma ngan in tren ve, dung chung cho nhan QR va o "Mã vé". */
export function ticketShortCode(ticketId: string): string {
  return ticketId.slice(0, 8).toUpperCase();
}

/**
 * The ve dien tu dang "cuong ve" theo doc/design/stitch (The Ve Dien Tu & The Vao Cong):
 * dai thuong hieu toi -> thong tin hang ve -> duong xe rang cua -> khoi QR -> doi soat.
 *
 * Chi hien du lieu that tu server: khong bia gio dien, cong vao, chu so huu (OrderDetails chua co
 * cac truong do). Truong rong thi an ca dong, khong dien gia tri mac dinh.
 */
export function ETicketCard({
  ticketId,
  qrPayload,
  status,
  eventTitle,
  venue,
  tierName,
  orderId,
  className,
}: ETicketCardProps) {
  const t = useT();
  const code = ticketShortCode(ticketId);
  const issued = status === "ISSUED";

  return (
    <article
      aria-label={`Vé ${code}`}
      className={cn(
        "flex flex-col overflow-hidden rounded-panel border border-border bg-surface shadow-card",
        "break-inside-avoid print:shadow-none",
        className,
      )}
    >
      {/* Dai thuong hieu */}
      <header className="space-y-xs bg-brand px-lg pb-lg pt-md text-brand-fg">
        <div className="flex items-center justify-between gap-sm">
          <span className="text-label-sm uppercase">EventFlow · Vé điện tử</span>
          {issued ? (
            <span className="inline-flex items-center gap-xs rounded-full bg-success-soft px-sm py-xs text-label-sm text-success">
              <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-success" />
              Đã phát hành
            </span>
          ) : (
            <span className="rounded-full bg-neutral-soft px-sm py-xs text-label-sm text-fg-muted">{status}</span>
          )}
        </div>
        {eventTitle ? <h4 className="text-headline-md">{eventTitle}</h4> : null}
        {venue ? <p className="text-body-md">{venue}</p> : null}
      </header>

      {/* Thong tin hang ve */}
      <dl className="grid grid-cols-2 gap-sm p-md">
        <div className="rounded-control border border-border p-sm">
          <dt className="text-label-sm uppercase text-fg-muted">Hạng vé</dt>
          <dd className="mt-xs text-headline-sm text-primary">{tierName || "—"}</dd>
        </div>
        <div className="rounded-control border border-border p-sm">
          <dt className="text-label-sm uppercase text-fg-muted">Mã vé</dt>
          <dd className="mt-xs font-mono text-headline-sm tabular-nums text-fg">{code}</dd>
        </div>
      </dl>

      {/* Duong xe cuong ve: hai khuyet tron dung mau nen trang, card overflow-hidden cat con nua. */}
      <div aria-hidden="true" className="relative h-lg">
        <span className="absolute left-0 top-1/2 h-lg w-lg -translate-x-1/2 -translate-y-1/2 rounded-full border border-border bg-bg" />
        <span className="absolute left-lg right-lg top-1/2 border-t-2 border-dashed border-border" />
        <span className="absolute right-0 top-1/2 h-lg w-lg -translate-y-1/2 translate-x-1/2 rounded-full border border-border bg-bg" />
      </div>

      {/* Khoi QR: nen QR luon trang de may quet doc duoc ca o theme toi. */}
      <div className="flex flex-1 flex-col items-center gap-sm px-lg pb-lg pt-sm text-center">
        <TicketQr
          payload={qrPayload}
          label={t("result.qrLabel", { code })}
          size="lg"
          className="flex items-center justify-center rounded-card border border-border bg-white p-sm"
        />
        <p className="max-w-xs text-body-sm text-fg-muted">{t("result.qrHint")}</p>
      </div>

      {/* Doi soat */}
      <dl className="flex items-center justify-between gap-sm border-t border-border bg-bg px-lg py-sm text-body-sm">
        <dt className="text-fg-muted">Mã đơn hàng</dt>
        <dd className="truncate font-mono text-fg">{orderId}</dd>
      </dl>
    </article>
  );
}
