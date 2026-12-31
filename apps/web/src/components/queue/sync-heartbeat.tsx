import type { ConnectionState } from "@/components/queue/queue-status-panel";
import type { QueueTransport } from "@/hooks/use-queue-status";
import { cn } from "@/lib/cn";

export interface SyncHeartbeatProps {
  transport?: QueueTransport;
  pollAfterMs?: number;
  connection?: ConnectionState;
  className?: string;
}

/** Chi bao nhip dong bo server minh bach (khong tao them request hay interval). */
export function SyncHeartbeat({
  transport = "polling",
  pollAfterMs,
  connection = "live",
  className,
}: SyncHeartbeatProps) {
  const pollSec =
    typeof pollAfterMs === "number" && Number.isFinite(pollAfterMs) && pollAfterMs > 0
      ? Math.max(1, Math.round(pollAfterMs / 1000))
      : null;

  let dotClass = "bg-primary";
  let pingClass = "bg-primary/60";
  let label = pollSec
    ? `Tự động cập nhật mỗi ${pollSec}s · Không cần bấm F5`
    : "Tự động cập nhật theo nhịp hệ thống · Không cần bấm F5";

  if (connection === "offline") {
    dotClass = "bg-danger";
    pingClass = "";
    label = "Mất kết nối mạng · Đang chờ tín hiệu ổn định";
  } else if (connection === "reconnecting") {
    dotClass = "bg-accent";
    pingClass = "bg-accent/60";
    label = "Đang kết nối lại · Vị trí vẫn được giữ nguyên";
  } else if (transport === "sse") {
    dotClass = "bg-success";
    pingClass = "bg-success/60";
    label = "Kết nối trực tiếp (SSE) · Cập nhật tức thì";
  }

  return (
    <div
      data-transport={transport}
      data-connection={connection}
      className={cn(
        "inline-flex items-center gap-sm rounded-full border border-border bg-surface-subtle/60 px-sm py-xxs text-body-sm text-fg-muted",
        className,
      )}
    >
      <span aria-hidden="true" className="relative flex h-2 w-2 shrink-0">
        {pingClass ? (
          <span
            className={cn(
              "ef-heartbeat-ping absolute inline-flex h-full w-full rounded-full opacity-75",
              pingClass,
            )}
          />
        ) : null}
        <span className={cn("relative inline-flex h-2 w-2 rounded-full", dotClass)} />
      </span>
      <span>{label}</span>
    </div>
  );
}
