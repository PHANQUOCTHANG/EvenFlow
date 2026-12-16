"use client";

import { useMemo, useState } from "react";

import { TICKET_TIERS_HEADING_ID, TicketTierList } from "@/components/event/ticket-tier-list";
import { LayersIcon } from "@/components/ui/icons";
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

/** So do san khau tuong tac dong bo voi danh sach hang ve (thuan visual theo tier, tuan thu BR-A4). */
export function EventStageTiers({
  tiers,
  headingId = TICKET_TIERS_HEADING_ID,
}: EventStageTiersProps) {
  const [activeTierId, setActiveTierId] = useState<string | null>(null);

  // Sap xep phan khu theo gia giam dan: hang ve gia cao nhat gan san khau nhat.
  const orderedZones = useMemo(
    () => [...(tiers ?? [])].sort((a, b) => b.price - a.price),
    [tiers],
  );

  if (!tiers || tiers.length === 0) {
    return <TicketTierList tiers={tiers} headingId={headingId} />;
  }

  return (
    <div className="grid grid-cols-1 items-start gap-lg lg:grid-cols-12">
      {/* So do san khau toi gian */}
      <div className="rounded-panel border border-border bg-cosmos-bg p-md text-cosmos-fg shadow-card lg:col-span-5">
        <div className="mb-md flex items-center justify-between gap-sm">
          <span className="inline-flex items-center gap-xs text-label-md text-cosmos-fg">
            <LayersIcon size={15} className="text-primary" />
            <span>Sơ đồ khu vực sân khấu</span>
          </span>
          <span className="text-body-sm text-cosmos-fg-muted">Chạm để đối chiếu</span>
        </div>

        {/* Vong cung san khau */}
        <div className="mb-md flex flex-col items-center">
          <div className="w-4/5 rounded-b-panel border border-primary/50 bg-primary/20 py-xs text-center text-label-sm tracking-widest text-cosmos-fg">
            SÂN KHẤU CHÍNH
          </div>
          <div
            aria-hidden="true"
            className="mt-xs h-1 w-3/5 rounded-full bg-gradient-to-r from-transparent via-primary/70 to-transparent"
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
                  "ef-focus-ring mx-auto flex cursor-pointer items-center justify-between gap-sm rounded-control border px-md py-sm text-left transition-all",
                  widthClass,
                  isActive
                    ? "border-primary bg-primary/25 text-cosmos-fg shadow-float"
                    : soldOut
                      ? "border-white/10 bg-white/5 text-cosmos-fg-muted"
                      : "border-white/15 bg-white/10 text-cosmos-fg hover:border-primary/60 hover:bg-primary/15",
                )}
              >
                <span className="flex items-center gap-xs text-label-md">
                  <span
                    aria-hidden="true"
                    className={cn("h-2 w-2 shrink-0 rounded-full", ZONE_DOT[zone.availability])}
                  />
                  <span>{`Khu ${index + 1}`}</span>
                </span>
                <span className="tabular-nums text-body-sm text-cosmos-fg-muted">
                  {formatVnd(zone.price)}
                </span>
              </div>
            );
          })}
        </div>

        <p className="mt-md text-center text-body-sm text-cosmos-fg-muted">
          Sơ đồ minh hoạ tương đối theo phân khu hạng vé.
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
