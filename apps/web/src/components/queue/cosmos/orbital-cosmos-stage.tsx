"use client";

import { useCallback, useState } from "react";

import { useVisualPreferences } from "@/components/motion/visual-preferences-provider";
import type { ConnectionState, QueueState } from "@/components/queue/queue-status-panel";
import type { QueueTransport } from "@/hooks/use-queue-status";
import { cn } from "@/lib/cn";

import { OrbitalCosmosCanvas } from "./orbital-cosmos-canvas";
import { OrbitalCosmosFallback } from "./orbital-cosmos-fallback";
import {
  computeProgressRatio,
  getCosmosConfig,
  resolveCosmosState,
  rgbString,
} from "./orbital-math";

export interface OrbitalCosmosStageProps {
  state: QueueState;
  rank: number | null;
  initialRank: number | null;
  transport?: QueueTransport;
  connection?: ConnectionState;
  isShuffling?: boolean;
  className?: string;
}

/** Khung trinh dien sanh cho 3D Vu tru quy dao toi gian (co fallback 2D khi tat 3D / reduced motion). */
export function OrbitalCosmosStage({
  state,
  rank,
  initialRank,
  transport = "idle",
  connection = "live",
  isShuffling = false,
  className,
}: OrbitalCosmosStageProps) {
  const { effectiveVisualMode } = useVisualPreferences();
  const [canvasUnavailable, setCanvasUnavailable] = useState(false);

  const handleUnavailable = useCallback(() => {
    setCanvasUnavailable(true);
  }, []);

  const visualState = resolveCosmosState(state, {
    isShuffling,
    transport,
    connection,
  });
  const progress = state === "QUEUED" ? computeProgressRatio(rank, initialRank) : null;
  const config = getCosmosConfig(visualState, progress);
  const use3DCanvas = effectiveVisualMode === "3d" && !canvasUnavailable;

  return (
    <div
      data-cosmos-state={visualState}
      data-cosmos-renderer={use3DCanvas ? "canvas3d" : "fallback"}
      className={cn(
        "relative h-[172px] w-full overflow-hidden rounded-panel border border-border bg-cosmos-bg shadow-float sm:h-[240px] md:h-[268px]",
        className,
      )}
    >
      {use3DCanvas ? (
        <OrbitalCosmosCanvas
          visualState={visualState}
          progress={progress}
          onUnavailable={handleUnavailable}
          className="block h-full w-full"
        />
      ) : (
        <OrbitalCosmosFallback visualState={visualState} progress={progress} />
      )}

      {/* Lop chu thich trang thai quy dao tinh te */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 bottom-0 flex flex-wrap items-end justify-between gap-sm bg-gradient-to-t from-cosmos-bg/95 via-cosmos-bg/55 to-transparent px-md pb-md pt-xl"
      >
        <div className="flex items-center gap-sm">
          <span
            className="h-2.5 w-2.5 shrink-0 rounded-full"
            style={{
              backgroundColor: rgbString(config.coreRgb, 1),
              boxShadow: `0 0 12px ${rgbString(config.coreRgb, 0.85)}`,
            }}
          />
          <div>
            <p className="text-label-md text-cosmos-fg">{config.caption}</p>
            <p className="text-body-sm text-cosmos-fg-muted">{config.subcaption}</p>
          </div>
        </div>

        <span className="rounded-full border border-white/15 bg-white/5 px-sm py-xxs text-label-sm text-cosmos-fg-muted backdrop-blur-sm">
          {use3DCanvas ? "3D Orbital Cosmos" : "Chế độ tối giản"}
        </span>
      </div>
    </div>
  );
}
