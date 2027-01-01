"use client";

import Link from "next/link";
import { useRef, useState } from "react";

import { Alert, Button, Card } from "@/components/ui";
import { cn } from "@/lib/cn";
import { formatMoney } from "@/lib/money";
import {
  confirmSandboxPayment,
  orderResultPath,
  type SandboxOutcome,
  type SandboxPaymentRef,
} from "@/lib/sandbox-gateway";

export interface SandboxGatewayViewProps {
  eventId: string;
  /** null khi query thieu/sai: hien loi, khong cho gui webhook. */
  paymentRef: SandboxPaymentRef | null;
  /** Thay cho `window.location.href` (test). */
  navigate?: (href: string) => void;
  className?: string;
}

const linkClass =
  "ef-focus-ring inline-flex items-center justify-center rounded-control border border-border-strong bg-surface px-md py-sm text-label-md text-fg hover:bg-surface-subtle";

/** Trang cong thanh toan gia lap (EV-150): chi dung cho phuong thuc sandbox, khong co tien that. */
export function SandboxGatewayView({ eventId, paymentRef, navigate, className }: SandboxGatewayViewProps) {
  const [pending, setPending] = useState<SandboxOutcome | null>(null);
  const [error, setError] = useState<string | null>(null);
  const lockRef = useRef(false);

  const go = navigate ?? ((href: string) => {
    window.location.href = href;
  });

  if (!paymentRef) {
    return (
      <div className={cn("mx-auto max-w-content py-md", className)}>
        <Alert variant="error" title="Thiếu thông tin giao dịch">
          <p className="mb-sm">Liên kết cổng thanh toán giả lập không hợp lệ hoặc đã bị cắt bớt.</p>
          <Link href={`/checkout/${eventId}`} className={linkClass}>
            Quay lại chọn vé
          </Link>
        </Alert>
      </div>
    );
  }

  const resultHref = orderResultPath(eventId, paymentRef.orderId);

  const submit = async (outcome: SandboxOutcome) => {
    if (lockRef.current) return;
    lockRef.current = true;
    setPending(outcome);
    setError(null);
    try {
      await confirmSandboxPayment(paymentRef, outcome);
      go(resultHref);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Không gửi được kết quả thanh toán");
      lockRef.current = false;
      setPending(null);
    }
  };

  const busy = pending !== null;

  return (
    <div className={cn("mx-auto max-w-md space-y-lg py-md", className)}>
      <Alert variant="warning" title="Cổng thanh toán giả lập (sandbox)">
        Đây là môi trường kiểm thử: không có tiền thật nào bị trừ. Chọn kết quả để mô phỏng phản hồi của cổng thanh toán.
      </Alert>

      <Card className="space-y-md p-lg">
        <h1 className="text-headline-sm text-fg">Xác nhận giao dịch</h1>
        <dl className="space-y-sm text-body-sm">
          <div className="flex justify-between gap-md">
            <dt className="text-fg-muted">Đơn vị nhận</dt>
            <dd className="text-fg">EventFlow</dd>
          </div>
          <div className="flex justify-between gap-md">
            <dt className="text-fg-muted">Mã đơn</dt>
            <dd className="break-all font-mono text-fg">{paymentRef.orderId}</dd>
          </div>
          <div className="flex justify-between gap-md">
            <dt className="text-fg-muted">Mã giao dịch</dt>
            <dd className="break-all font-mono text-fg">{paymentRef.providerTxnId}</dd>
          </div>
          <div className="flex justify-between gap-md border-t border-border pt-sm text-headline-sm">
            <dt className="text-fg">Số tiền</dt>
            <dd className="font-bold text-warning-fg">{formatMoney(paymentRef.amount, "VND")}</dd>
          </div>
        </dl>

        {error ? (
          <Alert variant="error" title="Không gửi được kết quả thanh toán">
            {error}
          </Alert>
        ) : null}

        <div className="flex flex-col gap-sm">
          <Button
            variant="primary"
            className="w-full"
            disabled={busy}
            loading={pending === "SUCCESS"}
            onClick={() => submit("SUCCESS")}
          >
            Thanh toán thành công
          </Button>
          <Button
            variant="secondary"
            className="w-full"
            disabled={busy}
            loading={pending === "FAILED"}
            onClick={() => submit("FAILED")}
          >
            Mô phỏng thanh toán thất bại
          </Button>
        </div>

        <p className="text-caption text-fg-subtle">
          Trang kết quả chỉ đổi trạng thái khi máy chủ đã nhận xác nhận từ cổng (BR-O6).{" "}
          <Link href={resultHref} className="underline">
            Xem trạng thái đơn
          </Link>
        </p>
      </Card>
    </div>
  );
}
