"use client";

import { useState, type PointerEvent, type ReactNode } from "react";

import { useVisualPreferences } from "@/components/motion/visual-preferences-provider";
import { cn } from "@/lib/cn";

export interface TiltCard3DProps {
  children: ReactNode;
  className?: string;
  /** Goc nghieng toi da theo con tro (do). Mac dinh 6 do de giu chu de doc. */
  maxTiltDeg?: number;
  /** Mau anh sang spotlight bam con tro (RGBA). */
  glowColor?: string;
  /** Tat hieu ung nghieng 3D & spotlight khi can giu tinh. */
  disabled?: boolean;
}

/** Khung boc 3D Tilt + Spotlight nhe theo con tro, tu tat o che do 2D / reduced motion. */
export function TiltCard3D({
  children,
  className,
  maxTiltDeg = 6,
  glowColor = "rgba(124, 118, 255, 0.14)",
  disabled = false,
}: TiltCard3DProps) {
  const { effectiveVisualMode } = useVisualPreferences();
  const [tilt, setTilt] = useState({ rx: 0, ry: 0, gx: 50, gy: 50, active: false });

  const interactive = !disabled && effectiveVisualMode === "3d";

  const handlePointerMove = (e: PointerEvent<HTMLDivElement>) => {
    if (!interactive) return;
    if (e.pointerType === "touch") return;
    const rect = e.currentTarget.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;

    const nx = Math.min(1, Math.max(0, (e.clientX - rect.left) / rect.width));
    const ny = Math.min(1, Math.max(0, (e.clientY - rect.top) / rect.height));

    const ry = (nx - 0.5) * maxTiltDeg * 2;
    const rx = (0.5 - ny) * maxTiltDeg * 2;

    setTilt({
      rx,
      ry,
      gx: Math.round(nx * 100),
      gy: Math.round(ny * 100),
      active: true,
    });
  };

  const handlePointerLeave = () => {
    setTilt({ rx: 0, ry: 0, gx: 50, gy: 50, active: false });
  };

  return (
    <div style={{ perspective: "920px" }} className={cn("h-full", className)}>
      <div
        data-tilt-active={interactive && tilt.active ? "true" : "false"}
        onPointerMove={handlePointerMove}
        onPointerLeave={handlePointerLeave}
        style={
          interactive
            ? {
                transform: `rotateX(${tilt.rx.toFixed(2)}deg) rotateY(${tilt.ry.toFixed(2)}deg)`,
                transition: tilt.active
                  ? "transform 90ms ease-out"
                  : "transform 360ms cubic-bezier(0.22, 1, 0.36, 1)",
                willChange: tilt.active ? "transform" : undefined,
              }
            : undefined
        }
        className="relative h-full rounded-card"
      >
        {interactive ? (
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-0 z-10 rounded-card transition-opacity duration-200"
            style={{
              opacity: tilt.active ? 1 : 0,
              background: `radial-gradient(280px circle at ${tilt.gx}% ${tilt.gy}%, ${glowColor}, transparent 72%)`,
            }}
          />
        ) : null}
        {children}
      </div>
    </div>
  );
}
