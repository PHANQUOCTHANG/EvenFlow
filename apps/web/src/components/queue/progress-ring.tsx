"use client";

import { useId } from "react";
import { cn } from "@/lib/cn";

export interface ProgressRingProps {
  /** Rank hiện tại do server trả về. */
  rank: number | null;
  /** Rank ban đầu lúc vào hàng đợi (mẫu số cố định). */
  initialRank: number | null;
  size?: number;
  strokeWidth?: number;
  className?: string;
}

/** Vòng tiến trình trực quan cho hàng đợi (EV-182 / AC-5).
 *
 * Nguyên tắc bất biến:
 * 1. Không vẽ tiến trình giả: nếu thiếu initialRank hoặc rank không hợp lệ, không render (tránh thanh tiến trình 100% rởm).
 * 2. Tiến trình không nhảy ngược: cleared = initialRank - rank (chỉ tăng khi rank giảm).
 * 3. Accessibility: role="progressbar", aria-valuemin, aria-valuemax, aria-valuenow, aria-valuetext. */
export function ProgressRing({
  rank,
  initialRank,
  size = 120,
  strokeWidth = 10,
  className,
}: ProgressRingProps) {
  const titleId = useId();
  const gradId = useId();

  // Kiểm tra tính hợp lệ
  const isValidInitial =
    typeof initialRank === "number" && Number.isInteger(initialRank) && initialRank > 0;
  const isValidRank = typeof rank === "number" && Number.isInteger(rank) && rank >= 0;

  if (!isValidInitial || !isValidRank) {
    return null;
  }

  // Số lượng đã được giải tỏa kể từ lúc người dùng vào hàng
  const cleared = Math.min(initialRank, Math.max(0, initialRank - rank));
  const percent = Math.min(100, Math.max(0, Math.round((cleared / initialRank) * 100)));

  const radius = (size - strokeWidth) / 2 - 4;
  const circumference = 2 * Math.PI * radius;
  const strokeDashoffset = circumference - (percent / 100) * circumference;

  const isNearFinish = percent >= 80;
  const theta = (percent / 100) * Math.PI * 2;
  const satX = size / 2 + radius * Math.cos(theta);
  const satY = size / 2 + radius * Math.sin(theta);

  return (
    <div
      role="progressbar"
      aria-labelledby={titleId}
      aria-valuemin={0}
      aria-valuemax={initialRank}
      aria-valuenow={cleared}
      aria-valuetext={`Đã tiến ${cleared} trong ${initialRank} người xếp trước bạn (${percent}%)`}
      className={cn("relative inline-flex items-center justify-center", className)}
      style={{ width: size, height: size }}
    >
      <span id={titleId} className="sr-only">
        Tiến trình hàng đợi
      </span>
      <svg
        width={size}
        height={size}
        className="rotate-[-90deg] transition-all duration-500 ease-out motion-reduce:transition-none"
        aria-hidden="true"
      >
        <defs>
          <linearGradient id={gradId} x1="0%" y1="0%" x2="100%" y2="100%">
            <stop offset="0%" stopColor={isNearFinish ? "#18794e" : "#5b55e7"} />
            <stop offset="100%" stopColor={isNearFinish ? "#45c78a" : "#8b87f5"} />
          </linearGradient>
        </defs>

        {/* Vòng quỹ đạo ngoài tinh tế */}
        <circle
          cx={size / 2}
          cy={size / 2}
          r={radius + strokeWidth * 0.65}
          strokeWidth={1}
          strokeDasharray="2 5"
          className="stroke-border-strong fill-none opacity-65"
        />

        {/* Track nền */}
        <circle
          cx={size / 2}
          cy={size / 2}
          r={radius}
          strokeWidth={strokeWidth}
          className="stroke-neutral-soft fill-none"
        />

        {/* Indicator */}
        <circle
          cx={size / 2}
          cy={size / 2}
          r={radius}
          strokeWidth={strokeWidth}
          stroke={`url(#${gradId})`}
          strokeDasharray={circumference}
          strokeDashoffset={strokeDashoffset}
          strokeLinecap="round"
          className="fill-none transition-[stroke-dashoffset] duration-500 motion-reduce:transition-none"
        />

        {/* Vệ tinh quỹ đạo chạy theo đầu tiến trình */}
        {percent > 0 && percent < 100 ? (
          <circle
            cx={satX}
            cy={satY}
            r={strokeWidth * 0.42}
            fill={isNearFinish ? "#45c78a" : "#8b87f5"}
          />
        ) : null}
      </svg>
      <div className="absolute inset-0 flex flex-col items-center justify-center text-center">
        <span className="text-headline-sm font-bold text-fg tabular-nums">{percent}%</span>
        <span className="text-label-sm text-fg-muted">tiến trình</span>
      </div>
    </div>
  );
}
