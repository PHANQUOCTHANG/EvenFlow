import { CheckIcon } from "@/components/ui/icons";
import { cn } from "@/lib/cn";

export type CheckoutStepId = "queue" | "select" | "payment" | "result";

export interface CheckoutStepperProps {
  currentStep: CheckoutStepId;
  className?: string;
}

const STEPS: ReadonlyArray<{ id: CheckoutStepId; label: string }> = [
  { id: "queue", label: "Phòng chờ" },
  { id: "select", label: "Chọn vé" },
  { id: "payment", label: "Thanh toán" },
  { id: "result", label: "Nhận vé" },
];

/** Thanh tien trinh 4 buoc cho luong Checkout (khong tao link dieu huong ra ngoai luong). */
export function CheckoutStepper({ currentStep, className }: CheckoutStepperProps) {
  const currentIdx = STEPS.findIndex((s) => s.id === currentStep);

  return (
    <nav aria-label="Tiến trình đặt vé" className={cn("w-full print:hidden", className)}>
      <ol className="grid grid-cols-4 gap-xs sm:gap-sm">
        {STEPS.map((step, idx) => {
          const isDone = idx < currentIdx;
          const isCurrent = idx === currentIdx;

          return (
            <li
              key={step.id}
              data-step={step.id}
              aria-current={isCurrent ? "step" : undefined}
              className={cn(
                "flex flex-col items-center justify-center gap-xxs rounded-control border px-xs py-xs text-center transition-colors sm:flex-row sm:gap-xs sm:px-sm",
                isCurrent
                  ? "border-primary bg-info-soft text-primary"
                  : isDone
                    ? "border-success/40 bg-success-soft text-success"
                    : "border-border bg-surface text-fg-muted",
              )}
            >
              <span
                aria-hidden="true"
                className={cn(
                  "inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-label-sm",
                  isCurrent
                    ? "bg-primary text-primary-fg"
                    : isDone
                      ? "bg-success text-on-semantic"
                      : "bg-neutral-soft text-fg-muted",
                )}
              >
                {isDone ? <CheckIcon size={12} /> : idx + 1}
              </span>
              <span className="text-label-sm leading-tight sm:truncate sm:text-label-md">{step.label}</span>
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
