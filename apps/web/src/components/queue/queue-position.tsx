"use client";

import { AnimatedRankNumber } from "@/components/queue/animated-rank-number";
import { ProgressRing } from "@/components/queue/progress-ring";
import { QueueMilestones } from "@/components/queue/queue-milestones";
import type { ConnectionState, QueueState } from "@/components/queue/queue-status-panel";
import { SyncHeartbeat } from "@/components/queue/sync-heartbeat";
import { OrbitIcon, SparklesIcon } from "@/components/ui/icons";
import type { QueueTransport } from "@/hooks/use-queue-status";
import { cn } from "@/lib/cn";
import { spellDuration } from "@/lib/format";

export interface QueuePositionProps {
  state: QueueState;
  rank: number | null;
  etaSeconds: number | null;
  initialRank: number | null;
  transport?: QueueTransport;
  pollAfterMs?: number;
  connection?: ConnectionState;
  isShuffling?: boolean;
  className?: string;
}

/** ProgressRing tự ẩn khi thiếu dữ liệu; kiểm tra trước để không chừa chỗ trống cho nó. */
function hasProgress(rank: number | null, initialRank: number | null): boolean {
  return (
    typeof initialRank === "number" &&
    Number.isInteger(initialRank) &&
    initialRank > 0 &&
    typeof rank === "number" &&
    Number.isInteger(rank) &&
    rank >= 0
  );
}

/** Component hiển thị thứ hạng, ETA và tiến trình người dùng trong hàng đợi (EV-182 / AC-5).
 *
 * Tuân thủ triệt để:
 * - BR-Q1: Ở LOBBY không hiển thị rank, không đoán thứ tự.
 * - AC-5: ETA chỉ hiển thị khi server cung cấp (etaSeconds >= 0), nếu không ghi 'đang cập nhật'.
 * - Tiến trình trung thực qua ProgressRing. */
export function QueuePosition({
  state,
  rank,
  etaSeconds,
  initialRank,
  transport = "idle",
  pollAfterMs,
  connection = "live",
  isShuffling = false,
  className,
}: QueuePositionProps) {
  if (state === "LOBBY") {
    return (
      <div
        className={cn(
          "ef-fade-slide-up flex flex-col items-center justify-center gap-md rounded-panel border border-border bg-surface p-lg text-center shadow-card",
          className,
        )}
      >
        <div className="inline-flex items-center gap-xs rounded-full bg-info-soft px-sm py-xxs text-label-sm text-primary">
          <OrbitIcon size={14} />
          <span>Quỹ đạo công bằng</span>
        </div>

        <div className="flex flex-col items-center gap-xs">
          <span className="text-headline-md text-primary">Phòng chờ chung</span>
          <p className="max-w-md text-body-md text-fg-muted">
            Bạn chưa có số thứ tự. Khi đến giờ mở bán, hệ thống sẽ xáo trộn ngẫu nhiên để đảm bảo công bằng.
          </p>
        </div>

        <QueueMilestones state="LOBBY" transport={transport} className="w-full max-w-xl" />
      </div>
    );
  }

  const showRank = state === "QUEUED" && rank !== null;
  const showRing = state === "QUEUED" && hasProgress(rank, initialRank);
  const validEta = typeof etaSeconds === "number" && etaSeconds >= 0 ? etaSeconds : null;

  const statusRingClass =
    state === "ADMITTED"
      ? "border-success bg-success-soft/40 shadow-[0_0_28px_-6px_rgba(24,121,78,0.28)]"
      : isShuffling
        ? "border-accent shadow-[0_0_24px_-6px_rgba(230,162,60,0.35)]"
        : state === "QUEUED"
          ? "border-primary/45 shadow-[0_0_24px_-6px_rgba(91,85,231,0.22)]"
          : "border-border";

  return (
    <div
      className={cn(
        "ef-fade-slide-up flex flex-col gap-lg rounded-panel border bg-surface p-lg shadow-card transition-[border-color,box-shadow] duration-300",
        statusRingClass,
        className,
      )}
    >
      <div
        className={cn(
          "flex flex-col items-center gap-lg",
          showRing ? "sm:flex-row sm:justify-center sm:gap-xl" : "justify-center text-center",
        )}
      >
        {showRing ? <ProgressRing rank={rank} initialRank={initialRank} size={136} /> : null}

        {/* Thông số vị trí và ETA */}
        <div
          className={cn(
            "flex flex-col items-center gap-sm text-center",
            showRing && "sm:items-start sm:text-left",
          )}
        >
          {showRank ? (
            <div className="flex flex-col gap-xxs">
              <span className="block text-label-md text-fg-muted">Số thứ tự của bạn</span>
              <AnimatedRankNumber rank={rank} />
              {isShuffling ? (
                <span className="inline-flex items-center gap-xs text-body-sm text-primary">
                  <SparklesIcon size={14} />
                  <span>Hệ thống vừa chốt vị trí sau xáo trộn T0</span>
                </span>
              ) : null}
            </div>
          ) : (
            <div>
              <span className="block text-label-md text-fg-muted">Trạng thái</span>
              <span className="text-headline-md text-fg">
                {state === "ADMITTED" ? "Đã tới lượt bạn" : "Đang cập nhật vị trí..."}
              </span>
            </div>
          )}

          {state === "QUEUED" && (
            <p className="text-body-md text-fg-muted">
              {validEta !== null
                ? `Thời gian ước tính: ~${spellDuration(validEta * 1000)}`
                : "Thời gian ước tính: đang cập nhật"}
            </p>
          )}

          {state === "QUEUED" && transport !== "idle" ? (
            <SyncHeartbeat
              transport={transport}
              pollAfterMs={pollAfterMs}
              connection={connection}
            />
          ) : null}
        </div>
      </div>

      <QueueMilestones state={state} transport={transport} className="w-full" />
    </div>
  );
}
