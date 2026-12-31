"use client";

import { useEffect, useRef, useState } from "react";

import { ArrowUpRightIcon } from "@/components/ui/icons";
import { cn } from "@/lib/cn";

export interface AnimatedRankNumberProps {
  rank: number;
  className?: string;
}

const DIGIT_WHEEL = "0\n1\n2\n3\n4\n5\n6\n7\n8\n9";

function formatRankVisual(rank: number): string {
  const safe = Math.max(0, Math.floor(rank));
  return safe.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ".");
}

/** Hien thi so thu tu kieu dong ho co (odometer) kem huy hieu Delta khi tien hang that.
 *
 *  Giu DUNG MOT text node truy cap cho screen reader (`sr-only`) va dung `aria-hidden`
 *  cho banh xe chu so de khong bao gio trung text khi doc/test (vi du: getByText("7")). */
export function AnimatedRankNumber({ rank, className }: AnimatedRankNumberProps) {
  const prevRankRef = useRef<number>(rank);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [delta, setDelta] = useState<number | null>(null);

  useEffect(() => {
    const prev = prevRankRef.current;
    if (rank < prev) {
      setDelta(prev - rank);
      if (timerRef.current) clearTimeout(timerRef.current);
      timerRef.current = setTimeout(() => {
        setDelta(null);
      }, 4500);
    } else if (rank > prev) {
      setDelta(null);
    }
    prevRankRef.current = rank;
  }, [rank]);

  useEffect(() => {
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    };
  }, []);

  const formatted = formatRankVisual(rank);
  const chars = formatted.split("");

  return (
    <div className={cn("flex flex-wrap items-center gap-sm", className)}>
      <span className="sr-only">{rank}</span>

      <span
        aria-hidden="true"
        className="inline-flex items-baseline text-numeric-metric tabular-nums text-primary"
      >
        <span className="mr-xxs text-headline-md font-semibold text-fg-muted">#</span>
        {chars.map((ch, idx) => {
          const posFromRight = chars.length - idx;
          if (ch === ".") {
            return (
              <span key={`sep-${posFromRight}`} className="px-[1px] text-fg-muted">
                .
              </span>
            );
          }

          const digit = Number(ch);
          return (
            <span
              key={`digit-${posFromRight}`}
              className="relative inline-block h-[1em] w-[0.64em] overflow-hidden align-baseline"
            >
              <span
                className="ef-rank-wheel block whitespace-pre leading-none"
                style={{ transform: `translate3d(0, -${digit}em, 0)` }}
              >
                {DIGIT_WHEEL}
              </span>
            </span>
          );
        })}
      </span>

      {delta !== null && delta > 0 ? (
        <span
          data-testid="rank-delta-pill"
          className="ef-scale-pop inline-flex items-center gap-xxs rounded-full bg-success-soft px-sm py-xxs text-label-sm text-success"
        >
          <ArrowUpRightIcon size={13} />
          <span>Tiến thêm {delta.toLocaleString("vi-VN")} vị trí</span>
        </span>
      ) : null}
    </div>
  );
}
