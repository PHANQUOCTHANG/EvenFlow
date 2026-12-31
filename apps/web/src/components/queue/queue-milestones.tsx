import { DoorOpenIcon, OrbitIcon, UsersIcon, ZapIcon } from "@/components/ui/icons";
import type { QueueState } from "@/components/queue/queue-status-panel";
import type { QueueTransport } from "@/hooks/use-queue-status";
import { cn } from "@/lib/cn";

export interface QueueMilestonesProps {
  state: QueueState;
  transport?: QueueTransport;
  className?: string;
}

const STEPS = [
  { id: "lobby", label: "Sảnh chờ", Icon: OrbitIcon },
  { id: "queued", label: "Xếp hàng", Icon: UsersIcon },
  { id: "near", label: "Cận lượt", Icon: ZapIcon },
  { id: "admitted", label: "Vào cổng", Icon: DoorOpenIcon },
] as const;

function resolveStepIndex(state: QueueState, transport: QueueTransport): number {
  if (state === "ADMITTED") return 3;
  if (state === "QUEUED") return transport === "sse" ? 2 : 1;
  return 0;
}

/** Thanh cot moc 4 chang phan anh dung trang thai nghiep vu & transport tu server. */
export function QueueMilestones({
  state,
  transport = "idle",
  className,
}: QueueMilestonesProps) {
  const activeIndex = resolveStepIndex(state, transport);

  return (
    <ol
      aria-label="Các chặng trong phòng chờ"
      className={cn("grid grid-cols-4 gap-xs sm:gap-sm", className)}
    >
      {STEPS.map((step, index) => {
        const isDone = index < activeIndex;
        const isCurrent = index === activeIndex;
        const Icon = step.Icon;

        return (
          <li
            key={step.id}
            data-step={step.id}
            data-active={isCurrent ? "true" : "false"}
            aria-current={isCurrent ? "step" : undefined}
            className={cn(
              "flex flex-col items-center gap-xxs rounded-control border px-xs py-xs text-center transition-colors sm:flex-row sm:justify-center sm:gap-xs",
              isCurrent
                ? state === "ADMITTED"
                  ? "border-success bg-success-soft text-success"
                  : "border-primary bg-info-soft text-primary"
                : isDone
                  ? "border-border bg-surface-subtle text-fg"
                  : "border-border bg-surface text-fg-muted",
            )}
          >
            <Icon size={14} className="shrink-0" />
            <span className="text-label-sm">{step.label}</span>
          </li>
        );
      })}
    </ol>
  );
}
