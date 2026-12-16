"use client";

import { useId } from "react";

import { cn } from "@/lib/cn";
import { formatVnd } from "@/lib/format";

export interface FunnelBarStep {
  label: string;
  value: number;
  unit: string;
  health: "ok" | "stale" | "unavailable";
}

/** Bieu do thanh ngang cho Pheu chuyen doi Ops (tuan thu quy tac khong to xanh gia). */
export function FunnelBarChart({
  steps,
  className,
}: {
  steps: FunnelBarStep[];
  className?: string;
}) {
  const availableValues = steps
    .filter((s) => s.health !== "unavailable" && Number.isFinite(s.value))
    .map((s) => Math.max(0, s.value));
  const maxVal = Math.max(1, ...availableValues);

  return (
    <div
      role="img"
      aria-label="Biểu đồ tỷ lệ các bước trong phễu chuyển đổi"
      className={cn("space-y-xs border-t border-border pt-md", className)}
    >
      {steps.map((step) => {
        const isUnavailable = step.health === "unavailable";
        const isStale = step.health === "stale";
        const pct = isUnavailable
          ? 0
          : Math.min(100, Math.max(2, Math.round((Math.max(0, step.value) / maxVal) * 100)));

        return (
          <div key={step.label} aria-hidden="true" className="grid grid-cols-[minmax(92px,116px)_1fr] items-center gap-sm sm:grid-cols-[128px_1fr]">
            <span className="truncate text-body-sm text-fg-muted">{step.label}</span>
            <div className="h-2.5 w-full overflow-hidden rounded-full bg-neutral-soft">
              {isUnavailable ? (
                <div className="h-full w-full border border-dashed border-border-strong bg-transparent" />
              ) : (
                <div
                  className={cn(
                    "h-full rounded-full transition-[width] duration-300 motion-reduce:transition-none",
                    isStale ? "bg-accent" : "bg-primary",
                  )}
                  style={{ width: `${pct}%` }}
                />
              )}
            </div>
          </div>
        );
      })}
    </div>
  );
}

export interface LiveSparklineProps {
  title: string;
  values: number[];
  unit: string;
  strokeColor?: string;
  className?: string;
}

/** Bieu do duong xu huong tich luy tu cac lan poll that (khong bao gio bia du lieu qua khu). */
export function LiveSparkline({
  title,
  values,
  unit,
  strokeColor = "#5b55e7",
  className,
}: LiveSparklineProps) {
  const gradId = useId();
  const cleanValues = values.filter((v) => Number.isFinite(v));

  if (cleanValues.length < 2) {
    return (
      <div className={cn("rounded-control border border-border bg-surface-subtle/50 p-sm", className)}>
        <div className="flex items-center justify-between gap-xs text-body-sm">
          <span className="font-medium text-fg">{title}</span>
          <span className="text-fg-muted">{unit}</span>
        </div>
        <p className="mt-xs text-body-sm text-fg-muted">Đang thu thập chuỗi thời gian…</p>
      </div>
    );
  }

  const width = 260;
  const height = 56;
  const padX = 4;
  const padY = 6;
  const minVal = Math.min(...cleanValues);
  const maxVal = Math.max(...cleanValues);
  const span = Math.max(1e-6, maxVal - minVal);

  const coords = cleanValues.map((val, idx) => {
    const x = padX + (idx / (cleanValues.length - 1)) * (width - padX * 2);
    const y =
      maxVal === minVal
        ? height / 2
        : height - padY - ((val - minVal) / span) * (height - padY * 2);
    return { x, y };
  });

  const polylinePoints = coords.map((c) => `${c.x.toFixed(1)},${c.y.toFixed(1)}`).join(" ");
  const areaPath =
    `M ${coords[0].x.toFixed(1)},${height} ` +
    coords.map((c) => `L ${c.x.toFixed(1)},${c.y.toFixed(1)}`).join(" ") +
    ` L ${coords[coords.length - 1].x.toFixed(1)},${height} Z`;
  const last = coords[coords.length - 1];

  return (
    <div className={cn("rounded-control border border-border bg-surface-subtle/40 p-sm", className)}>
      <div className="mb-xs flex items-center justify-between gap-xs text-body-sm">
        <span className="font-medium text-fg">{title}</span>
        <span className="tabular-nums text-fg-muted">
          {cleanValues.length} điểm · {unit}
        </span>
      </div>

      <svg
        role="img"
        aria-label={`Biểu đồ xu hướng ${title} qua ${cleanValues.length} lần cập nhật`}
        viewBox={`0 0 ${width} ${height}`}
        className="h-14 w-full overflow-visible"
      >
        <defs>
          <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={strokeColor} stopOpacity="0.28" />
            <stop offset="100%" stopColor={strokeColor} stopOpacity="0.02" />
          </linearGradient>
        </defs>
        <path d={areaPath} fill={`url(#${gradId})`} />
        <polyline
          fill="none"
          stroke={strokeColor}
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
          points={polylinePoints}
        />
        <circle cx={last.x} cy={last.y} r="3" fill={strokeColor} />
      </svg>
    </div>
  );
}

export interface TierFillItem {
  id: string;
  name: string;
  fillRatePercentage: number;
  revenue: number;
  sold: number;
  quota: number;
}

/** Bieu do ty le lap day va doanh thu tuong doi theo hang ve cho Organizer. */
export function TierFillChart({
  tiers,
  className,
}: {
  tiers: TierFillItem[];
  className?: string;
}) {
  if (tiers.length === 0) return null;

  const maxRev = Math.max(1, ...tiers.map((t) => t.revenue));

  return (
    <div
      role="img"
      aria-label="Biểu đồ tỷ lệ lấp đầy và doanh thu theo hạng vé"
      className={cn("space-y-sm rounded-control border border-border bg-surface-subtle/40 p-md", className)}
    >
      <div className="flex flex-wrap items-center justify-between gap-x-sm gap-y-xxs text-body-sm text-fg-muted">
        <span className="font-medium text-fg">So sánh hiệu suất hạng vé</span>
        <span className="shrink-0 whitespace-nowrap">Tỷ lệ lấp đầy (%)</span>
      </div>
      <div aria-hidden="true" className="space-y-xs">
        {tiers.map((tier) => {
          const fillPct = Math.min(100, Math.max(0, Math.round(tier.fillRatePercentage)));
          const revPct = Math.min(100, Math.max(2, Math.round((tier.revenue / maxRev) * 100)));

          return (
            <div key={tier.id} className="space-y-xxs">
              <div className="flex items-baseline justify-between gap-sm text-body-sm">
                <span className="min-w-0 break-words font-medium text-fg">{`${tier.name} (${fillPct}%)`}</span>
                <span className="shrink-0 whitespace-nowrap tabular-nums text-fg-muted">
                  {formatVnd(tier.revenue)}
                </span>
              </div>
              <div className="grid grid-cols-1 gap-xxs">
                <div className="h-2 w-full overflow-hidden rounded-full bg-neutral-soft">
                  <div
                    className={cn(
                      "h-full rounded-full transition-[width] duration-300",
                      fillPct >= 90 ? "bg-danger" : fillPct >= 50 ? "bg-primary" : "bg-success",
                    )}
                    style={{ width: `${fillPct}%` }}
                  />
                </div>
                <div className="h-1 w-full overflow-hidden rounded-full bg-neutral-soft">
                  <div
                    className="h-full rounded-full bg-brand-soft transition-[width] duration-300"
                    style={{ width: `${revPct}%` }}
                  />
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}

export interface PaymentBreakdownItem {
  provider: string;
  amount: number;
  orders: number;
}

const DONUT_COLORS = ["#5b55e7", "#18794e", "#e6a23c", "#34496b", "#b42318"];

/** Bieu do donut ty trong doanh thu theo cong thanh toan. */
export function PaymentDonutChart({
  breakdown,
  totalAmount,
  showLegend = true,
  className,
}: {
  breakdown: PaymentBreakdownItem[];
  totalAmount: number;
  showLegend?: boolean;
  className?: string;
}) {
  const sumFromItems = breakdown.reduce((acc, item) => acc + Math.max(0, item.amount), 0);
  const denominator = totalAmount > 0 ? totalAmount : sumFromItems;

  if (breakdown.length === 0 || denominator <= 0) return null;

  const size = 128;
  const strokeWidth = 18;
  const radius = (size - strokeWidth) / 2;
  const circumference = 2 * Math.PI * radius;

  let cumulativeFraction = 0;

  return (
    <div
      className={cn(
        "flex flex-col items-center gap-md rounded-control border border-border bg-surface-subtle/40 p-md sm:flex-row",
        className,
      )}
    >
      <svg
        role="img"
        aria-label="Biểu đồ tỷ trọng doanh thu theo cổng thanh toán"
        width={size}
        height={size}
        viewBox={`0 0 ${size} ${size}`}
        className="shrink-0 -rotate-90"
      >
        <circle
          cx={size / 2}
          cy={size / 2}
          r={radius}
          fill="none"
          strokeWidth={strokeWidth}
          className="stroke-neutral-soft"
        />
        {breakdown.map((item, idx) => {
          const fraction = Math.max(0, item.amount) / denominator;
          const dashLen = fraction * circumference;
          const dashOffset = -cumulativeFraction * circumference;
          cumulativeFraction += fraction;

          return (
            <circle
              key={item.provider}
              cx={size / 2}
              cy={size / 2}
              r={radius}
              fill="none"
              strokeWidth={strokeWidth}
              stroke={DONUT_COLORS[idx % DONUT_COLORS.length]}
              strokeDasharray={`${dashLen} ${circumference}`}
              strokeDashoffset={dashOffset}
            />
          );
        })}
      </svg>

      {showLegend ? (
        <ul className="flex flex-1 flex-col gap-xs text-body-sm">
          {breakdown.map((item, idx) => {
            const pct = Math.round((Math.max(0, item.amount) / denominator) * 100);
            return (
              <li key={item.provider} className="flex items-center justify-between gap-sm">
                <span className="flex items-center gap-xs font-medium text-fg">
                  <span
                    aria-hidden="true"
                    className="inline-block h-2.5 w-2.5 rounded-full"
                    style={{ backgroundColor: DONUT_COLORS[idx % DONUT_COLORS.length] }}
                  />
                  <span>{`${item.provider} (${pct}%)`}</span>
                </span>
              </li>
            );
          })}
        </ul>
      ) : null}
    </div>
  );
}
