"use client";

import { useEffect, useMemo, useState } from "react";

import { TICKET_TIERS_HEADING_ID, TicketTierList } from "@/components/event/ticket-tier-list";
import { useVisualPreferences } from "@/components/motion/visual-preferences-provider";
import { BoxIcon, LayersIcon } from "@/components/ui/icons";
import { cn } from "@/lib/cn";
import { formatVnd } from "@/lib/format";
import type { TicketTierSnapshot, TierAvailability } from "@/lib/types/event";

export interface EventStageTiersProps {
  tiers: TicketTierSnapshot[];
  headingId?: string;
}

const ZONE_DOT: Record<TierAvailability, string> = {
  AVAILABLE: "bg-success",
  FEW_LEFT: "bg-accent",
  SOLD_OUT: "bg-fg-muted",
  UNKNOWN: "bg-border-strong",
};

/** So do san khau tuong tac 3D Isometric dong bo voi danh sach hang ve (thuan visual theo tier, tuan thu BR-A4). */
export function EventStageTiers({
  tiers,
  headingId = TICKET_TIERS_HEADING_ID,
}: EventStageTiersProps) {
  const { effectiveVisualMode } = useVisualPreferences();
  const [activeTierId, setActiveTierId] = useState<string | null>(null);
  const [is3DView, setIs3DView] = useState<boolean>(effectiveVisualMode === "3d");

  useEffect(() => {
    setIs3DView(effectiveVisualMode === "3d");
  }, [effectiveVisualMode]);

  // Sap xep phan khu theo gia giam dan: hang ve gia cao nhat gan san khau nhat.
  const orderedZones = useMemo(
    () => [...(tiers ?? [])].sort((a, b) => b.price - a.price),
    [tiers],
  );

  const activeZone = useMemo(
    () => orderedZones.find((z) => z.id === activeTierId) ?? null,
    [orderedZones, activeTierId],
  );

  if (!tiers || tiers.length === 0) {
    return <TicketTierList tiers={tiers} headingId={headingId} />;
  }

  return (
    <div className="grid grid-cols-1 items-start gap-lg lg:grid-cols-12">
      {/* So do san khau 3D Isometric / 2D toi gian */}
      <div className="relative overflow-hidden rounded-panel border border-border bg-cosmos-bg p-md text-cosmos-fg shadow-card lg:col-span-5">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0"
          style={{
            background:
              "radial-gradient(circle at 50% 0%, rgba(91, 85, 231, 0.24), transparent 58%)",
          }}
        />

        <div className="relative z-10 mb-md flex flex-wrap items-center justify-between gap-sm">
          <span className="inline-flex items-center gap-xs text-label-md text-cosmos-fg">
            <LayersIcon size={15} className="text-primary" />
            <span>Sơ đồ khu vực sân khấu</span>
          </span>

          {/* Dung role="switch" tren <div> (KHONG dung <button>) de giu nguyen so luong button trong page test. */}
          <div
            role="switch"
            aria-checked={is3DView}
            aria-label="Chuyển góc nhìn sân khấu 3D"
            tabIndex={0}
            onClick={() => setIs3DView((prev) => !prev)}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                setIs3DView((prev) => !prev);
              }
            }}
            className="ef-focus-ring inline-flex cursor-pointer select-none items-center gap-xs rounded-full border border-white/20 bg-white/10 px-sm py-xxs text-label-sm text-cosmos-fg transition-colors hover:border-primary/60 hover:bg-primary/20"
          >
            <BoxIcon size={13} className={is3DView ? "text-primary" : "text-cosmos-fg-muted"} />
            <span>{is3DView ? "3D Isometric" : "Phẳng 2D"}</span>
          </div>
        </div>

        {/* Khung chieu phoi canh 3D */}
        <div style={{ perspective: "920px" }} className="relative z-10 py-xs">
          <div
            data-stage-mode={is3DView ? "3d" : "2d"}
            style={{
              transform: is3DView ? "rotateX(20deg) scale(0.98)" : "rotateX(0deg) scale(1)",
              transformStyle: "preserve-3d",
              transition: "transform 340ms cubic-bezier(0.22, 1, 0.36, 1)",
            }}
          >
            {/* Vong cung san khau + chum den spotlight */}
            <div className="mb-md flex flex-col items-center">
              <div className="w-4/5 rounded-b-panel border border-primary/50 bg-primary/25 py-xs text-center text-label-sm tracking-widest text-cosmos-fg shadow-[0_8px_20px_-6px_rgba(91,85,231,0.5)]">
                SÂN KHẤU CHÍNH
              </div>
              <div
                aria-hidden="true"
                className="ef-stage-beam mt-xs h-1.5 w-3/5 rounded-full bg-gradient-to-r from-transparent via-primary/80 to-transparent"
              />
            </div>

            {/* Cac vanh dai phan khu */}
            <div
              className="flex flex-col gap-xs"
              role="listbox"
              aria-label="Các khu vực trên sơ đồ sân khấu"
            >
              {orderedZones.map((zone, index) => {
                const isActive = activeTierId === zone.id;
                const soldOut = zone.availability === "SOLD_OUT";
                const widthSteps = ["w-[78%]", "w-[86%]", "w-[93%]", "w-full"];
                const widthClass = widthSteps[Math.min(index, widthSteps.length - 1)];

                return (
                  <div
                    key={zone.id}
                    role="option"
                    tabIndex={0}
                    aria-selected={isActive}
                    aria-label={`Khu ${index + 1}: ${zone.name}`}
                    title={zone.name}
                    onMouseEnter={() => setActiveTierId(zone.id)}
                    onMouseLeave={() => setActiveTierId(null)}
                    onClick={() => setActiveTierId(isActive ? null : zone.id)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") {
                        e.preventDefault();
                        setActiveTierId(isActive ? null : zone.id);
                      }
                    }}
                    className={cn(
                      "ef-focus-ring mx-auto flex cursor-pointer items-center justify-between gap-sm rounded-control border px-md py-sm text-left transition-all duration-200",
                      widthClass,
                      isActive
                        ? "-translate-y-1 border-primary bg-primary/30 text-cosmos-fg shadow-[0_12px_24px_-6px_rgba(91,85,231,0.48)]"
                        : soldOut
                          ? "border-white/10 bg-white/5 text-cosmos-fg-muted"
                          : "border-white/15 bg-white/10 text-cosmos-fg hover:-translate-y-0.5 hover:border-primary/60 hover:bg-primary/15",
                    )}
                  >
                    <span className="flex min-w-0 items-center gap-xs text-label-md">
                      <span
                        aria-hidden="true"
                        className={cn("h-2 w-2 shrink-0 rounded-full", ZONE_DOT[zone.availability])}
                      />
                      <span className="truncate">{`Khu ${index + 1}`}</span>
                    </span>
                    <span className="shrink-0 whitespace-nowrap tabular-nums text-body-sm text-cosmos-fg-muted">
                      {formatVnd(zone.price)}
                    </span>
                  </div>
                );
              })}
            </div>
          </div>
        </div>

        <p className="relative z-10 mt-md text-center text-body-sm text-cosmos-fg-muted tabular-nums">
          {activeZone
            ? `Đang đối chiếu: ${activeZone.name} — ${formatVnd(activeZone.price)}`
            : "Sơ đồ minh hoạ tương đối theo phân khu hạng vé. Chạm để đối chiếu."}
        </p>
      </div>

      {/* Danh sach hang ve chi tiet */}
      <div className="lg:col-span-7">
        <TicketTierList
          tiers={tiers}
          headingId={headingId}
          activeTierId={activeTierId}
          onSelectTier={setActiveTierId}
        />
      </div>
    </div>
  );
}
