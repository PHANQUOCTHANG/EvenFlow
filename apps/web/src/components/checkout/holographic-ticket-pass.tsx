"use client";

import { useState, type PointerEvent } from "react";

import { TicketQr } from "@/components/checkout/ticket-qr";
import { useVisualPreferences } from "@/components/motion/visual-preferences-provider";
import { MapPinIcon, OrbitIcon, TicketIcon } from "@/components/ui/icons";
import { cn } from "@/lib/cn";

export interface HolographicTicketPassProps {
  code: string;
  tierName: string;
  eventTitle: string;
  venue: string;
  qrPayload: string;
  qrLabel: string;
  qrHint: string;
  /** Chi truyen khi hien thi tren trang /showcase; ve that KHONG co nhan mau. */
  sampleLabel?: string;
  className?: string;
}

/** The ve dien tu 3D Holographic (nghieng theo con tro chuot + anh kim iridescent, phang khi in). */
export function HolographicTicketPass({
  code,
  tierName,
  eventTitle,
  venue,
  qrPayload,
  qrLabel,
  qrHint,
  sampleLabel,
  className,
}: HolographicTicketPassProps) {
  const { effectiveVisualMode } = useVisualPreferences();
  const [tilt, setTilt] = useState({ rx: 0, ry: 0, gx: 50, gy: 50, active: false });

  const canTilt = effectiveVisualMode === "3d";

  const handlePointerMove = (e: PointerEvent<HTMLDivElement>) => {
    if (!canTilt) return;
    const rect = e.currentTarget.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;

    const nx = (e.clientX - rect.left) / rect.width;
    const ny = (e.clientY - rect.top) / rect.height;

    const ry = (nx - 0.5) * 14;
    const rx = (0.5 - ny) * 12;

    setTilt({
      rx: Math.max(-7, Math.min(7, rx)),
      ry: Math.max(-7, Math.min(7, ry)),
      gx: Math.round(nx * 100),
      gy: Math.round(ny * 100),
      active: true,
    });
  };

  const handlePointerLeave = () => {
    setTilt({ rx: 0, ry: 0, gx: 50, gy: 50, active: false });
  };

  return (
    <div style={{ perspective: "920px" }} className={className}>
      <article
        data-tilt-active={tilt.active ? "true" : "false"}
        onPointerMove={handlePointerMove}
        onPointerLeave={handlePointerLeave}
        style={{
          transform: canTilt
            ? `rotateX(${tilt.rx}deg) rotateY(${tilt.ry}deg)`
            : undefined,
          transition: tilt.active
            ? "transform 80ms ease-out"
            : "transform 360ms cubic-bezier(0.22, 1, 0.36, 1)",
        }}
        className="ef-ticket-pass relative overflow-hidden rounded-panel border border-border-strong bg-surface shadow-float"
      >
        {/* Lop anh kim Hologram theo vi tri con tro (tat khi reduced-motion / in an) */}
        {canTilt ? (
          <div
            aria-hidden="true"
            className="ef-ticket-sheen pointer-events-none absolute inset-0 transition-opacity duration-200"
            style={{
              opacity: tilt.active ? 0.85 : 0.35,
              background: `radial-gradient(circle at ${tilt.gx}% ${tilt.gy}%, rgba(124, 118, 255, 0.16), rgba(69, 199, 138, 0.1) 35%, rgba(240, 179, 85, 0.06) 58%, transparent 74%)`,
            }}
          />
        ) : null}

        {/* Phan dau ve phong cach Orbital */}
        <div className="relative flex items-center justify-between gap-sm border-b border-border bg-cosmos-bg px-lg py-md text-cosmos-fg">
          <div className="flex items-center gap-xs">
            <TicketIcon size={16} className="text-primary" />
            <span className="text-label-md font-semibold">{tierName}</span>
          </div>
          <div className="flex items-center gap-xs">
            <OrbitIcon size={14} className="text-cosmos-fg-muted" />
            <span className="font-mono text-label-md text-cosmos-fg">{code}</span>
          </div>
        </div>

        {/* Noi dung su kien */}
        <div className="relative space-y-xs px-lg py-md">
          {sampleLabel ? (
            <span className="inline-block rounded-full bg-info-soft px-sm py-xxs text-label-sm text-primary">
              {sampleLabel}
            </span>
          ) : null}
          <h4 className="text-headline-sm text-fg">{eventTitle}</h4>
          <p className="flex items-center gap-xs text-body-sm text-fg-muted">
            <MapPinIcon size={14} className="shrink-0" />
            <span>{venue}</span>
          </p>
        </div>

        {/* Duong rang cua chia cuong ve */}
        <div aria-hidden="true" className="relative flex items-center px-sm">
          <span className="-ml-4 h-5 w-5 rounded-full border border-border-strong bg-bg" />
          <div className="flex-1 border-t border-dashed border-border-strong" />
          <span className="-mr-4 h-5 w-5 rounded-full border border-border-strong bg-bg" />
        </div>

        {/* Khung ma QR */}
        <div className="relative flex flex-col items-center justify-center px-lg py-md text-center">
          <TicketQr
            payload={qrPayload}
            label={qrLabel}
            className="mb-xs flex w-full items-center justify-center overflow-hidden rounded-card border border-border bg-surface p-sm"
          />
          <span className="text-body-sm text-fg-muted">{qrHint}</span>
        </div>
      </article>
    </div>
  );
}
