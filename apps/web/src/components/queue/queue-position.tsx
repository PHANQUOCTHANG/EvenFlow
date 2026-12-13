"use client";

import type { QueueState } from "@/components/queue/queue-status-panel";
import { ProgressRing } from "@/components/queue/progress-ring";
import { spellDuration } from "@/lib/format";
import { cn } from "@/lib/cn";

export interface QueuePositionProps {
  state: QueueState;
  rank: number | null;
  etaSeconds: number | null;
  initialRank: number | null;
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
  className,
}: QueuePositionProps) {
  if (state === "LOBBY") {
    return (
      <div
        className={cn(
          "flex flex-col items-center justify-center gap-sm rounded-panel border border-border bg-surface p-lg text-center",
          className
        )}
      >
        <span className="text-headline-md text-primary">Phòng chờ chung</span>
        <p className="max-w-md text-body-md text-fg-muted">
          Bạn chưa có số thứ tự. Khi đến giờ mở bán, hệ thống sẽ xáo trộn ngẫu nhiên để đảm bảo công bằng.
        </p>
      </div>
    );
  }

  const showRank = state === "QUEUED" && rank !== null;
  const showRing = state === "QUEUED" && hasProgress(rank, initialRank);
  const validEta = typeof etaSeconds === "number" && etaSeconds >= 0 ? etaSeconds : null;

  return (
    <div
      className={cn(
        "flex flex-col items-center gap-lg rounded-panel border border-border bg-surface p-lg shadow-card",
        showRing ? "sm:flex-row sm:justify-center sm:gap-xl" : "justify-center text-center",
        className
      )}
    >
      {showRing ? <ProgressRing rank={rank} initialRank={initialRank} size={130} /> : null}

      {/* Thông số vị trí và ETA */}
      <div
        className={cn(
          "flex flex-col items-center gap-sm text-center",
          showRing && "sm:items-start sm:text-left"
        )}
      >
        {showRank ? (
          <div>
            <span className="block text-label-md text-fg-muted">Số thứ tự của bạn</span>
            <span className="text-numeric-metric text-primary tabular-nums">{rank}</span>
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
      </div>
    </div>
  );
}
