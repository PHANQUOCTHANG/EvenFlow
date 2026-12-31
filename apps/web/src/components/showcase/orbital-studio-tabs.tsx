"use client";

import { useState, type ReactNode } from "react";

import {
  FunnelBarChart,
  LiveSparkline,
  PaymentDonutChart,
  TierFillChart,
  type FunnelBarStep,
  type PaymentBreakdownItem,
  type TierFillItem,
} from "@/components/charts/svg-charts";
import { HolographicTicketPass } from "@/components/checkout/holographic-ticket-pass";
import { EventStageTiers } from "@/components/event/event-stage-tiers";
import { OrbitalPlayground } from "@/components/showcase/orbital-playground";
import { Badge, Card } from "@/components/ui";
import { ActivityIcon, BoxIcon, OrbitIcon, TicketIcon } from "@/components/ui/icons";
import { cn } from "@/lib/cn";
import type { TicketTierSnapshot } from "@/lib/types/event";

export type StudioTabId = "waiting-room" | "stage-map" | "ticket-pass" | "telemetry";

interface StudioTabDef {
  id: StudioTabId;
  label: string;
  description: string;
  icon: (props: { size?: number; className?: string }) => ReactNode;
}

const STUDIO_TABS: StudioTabDef[] = [
  {
    id: "waiting-room",
    label: "Sảnh chờ 3D & Odometer",
    description: "Vũ trụ quỹ đạo Three.js, xáo trộn T0 công bằng và bộ đếm thứ hạng trượt bánh xe.",
    icon: ({ size = 16, className }) => <OrbitIcon size={size} className={className} />,
  },
  {
    id: "stage-map",
    label: "Sân khấu 3D Isometric",
    description: "Chuyển đổi 3D Isometric / 2D phẳng và đối chiếu 2 chiều với danh sách hạng vé.",
    icon: ({ size = 16, className }) => <BoxIcon size={size} className={className} />,
  },
  {
    id: "ticket-pass",
    label: "Vé 3D Holographic",
    description: "Thẻ vé phản quang nghiêng theo con trỏ chuột, lật mặt sau và sao chép mã tức thì.",
    icon: ({ size = 16, className }) => <TicketIcon size={size} className={className} />,
  },
  {
    id: "telemetry",
    label: "Biểu đồ Telemetry",
    description: "Phễu chuyển đổi Ops, chuỗi sparkline theo nhịp poll, lấp đầy hạng vé và donut thanh toán.",
    icon: ({ size = 16, className }) => <ActivityIcon size={size} className={className} />,
  },
];

const DEMO_STAGE_TIERS: TicketTierSnapshot[] = [
  { id: "studio-tier-vip", name: "Orbit VIP (Mẫu)", price: 2_500_000, currency: "VND", availability: "FEW_LEFT" },
  { id: "studio-tier-fanzone", name: "Fanzone A (Mẫu)", price: 1_450_000, currency: "VND", availability: "AVAILABLE" },
  { id: "studio-tier-ga", name: "Vé Tiêu Chuẩn GA (Mẫu)", price: 750_000, currency: "VND", availability: "AVAILABLE" },
  { id: "studio-tier-early", name: "Early Bird (Mẫu)", price: 490_000, currency: "VND", availability: "SOLD_OUT" },
];

const DEMO_FUNNEL_STEPS: FunnelBarStep[] = [
  { label: "Sảnh chờ (Lobby)", value: 1240, unit: "khách", health: "ok" },
  { label: "Trong hàng đợi", value: 4180, unit: "khách", health: "ok" },
  { label: "Được vào mua", value: 860, unit: "phiên", health: "ok" },
  { label: "Đang giữ chỗ", value: 590, unit: "phiên", health: "ok" },
  { label: "Đã thanh toán", value: 472, unit: "đơn", health: "ok" },
  { label: "Đã phát hành vé", value: 468, unit: "vé", health: "ok" },
];

const DEMO_TIER_FILL: TierFillItem[] = [
  {
    id: "vip",
    name: "Orbit VIP (Mẫu)",
    fillRatePercentage: 92,
    revenue: 460_000_000,
    sold: 184,
    quota: 200,
  },
  {
    id: "fanzone",
    name: "Fanzone A (Mẫu)",
    fillRatePercentage: 68,
    revenue: 295_800_000,
    sold: 204,
    quota: 300,
  },
  {
    id: "ga",
    name: "Vé Tiêu Chuẩn GA (Mẫu)",
    fillRatePercentage: 44,
    revenue: 165_000_000,
    sold: 220,
    quota: 500,
  },
];

const DEMO_PAYMENT_BREAKDOWN: PaymentBreakdownItem[] = [
  { provider: "VNPay QR", amount: 520_000_000, orders: 312 },
  { provider: "Ví MoMo", amount: 245_000_000, orders: 148 },
  { provider: "Thẻ nội địa", amount: 155_800_000, orders: 88 },
];

/** Khu vuc Orbital Studio 4 tab tuong tac trong /showcase (du lieu mau 100%). */
export function OrbitalStudioTabs({ className }: { className?: string }) {
  const [activeTab, setActiveTab] = useState<StudioTabId>("waiting-room");
  const currentTab = STUDIO_TABS.find((t) => t.id === activeTab) ?? STUDIO_TABS[0];

  return (
    <section
      aria-labelledby="orbital-studio-heading"
      className={cn(
        "rounded-panel border border-border bg-surface p-md shadow-card sm:p-lg space-y-lg",
        className,
      )}
    >
      <div className="flex flex-col gap-sm sm:flex-row sm:items-center sm:justify-between">
        <div>
          <div className="flex items-center gap-xs">
            <h2 id="orbital-studio-heading" className="text-headline-md font-bold text-fg">
              Orbital Cosmos Studio
            </h2>
            <Badge variant="queued">Tương tác trực tiếp</Badge>
          </div>
          <p className="mt-xxs text-body-sm text-fg-muted">{currentTab.description}</p>
        </div>
      </div>

      <div
        role="tablist"
        aria-label="Phòng trưng bày thành phần tương tác"
        className="flex gap-xs overflow-x-auto border-b border-border pb-px"
      >
        {STUDIO_TABS.map((tab) => {
          const isSelected = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              id={`studio-tab-${tab.id}`}
              type="button"
              role="tab"
              aria-selected={isSelected}
              aria-controls={`studio-panel-${tab.id}`}
              onClick={() => setActiveTab(tab.id)}
              className={cn(
                "ef-focus-ring inline-flex shrink-0 items-center gap-xs whitespace-nowrap border-b-2 px-md py-sm text-label-md transition-colors",
                isSelected
                  ? "border-primary text-primary"
                  : "border-transparent text-fg-muted hover:text-fg",
              )}
            >
              {tab.icon({ size: 15, className: isSelected ? "text-primary" : "text-fg-muted" })}
              <span>{tab.label}</span>
            </button>
          );
        })}
      </div>

      <div
        key={activeTab}
        id={`studio-panel-${activeTab}`}
        role="tabpanel"
        aria-labelledby={`studio-tab-${activeTab}`}
        className="ef-tab-enter"
      >
        {activeTab === "waiting-room" ? (
          <OrbitalPlayground />
        ) : activeTab === "stage-map" ? (
          <EventStageTiers
            tiers={DEMO_STAGE_TIERS}
            headingId="studio-stage-tiers-heading"
          />
        ) : activeTab === "ticket-pass" ? (
          <div className="flex flex-col items-center gap-md rounded-panel bg-surface-subtle/40 p-md sm:p-xl">
            <div className="w-full max-w-2xl">
              <HolographicTicketPass
                code="EF-ORBIT-2026-8899"
                tierName="Orbit VIP (Mẫu)"
                eventTitle="EventFlow Orbital Night 2026 (Mẫu)"
                venue="Sân vận động Mỹ Đình, Hà Nội"
                qrPayload="evenflow:demo-ticket:EF-ORBIT-2026-8899"
                qrLabel="Mã QR vé mẫu"
                qrHint="Di chuột lên thẻ để thấy hiệu ứng holographic, bấm “Lật xem chi tiết” hoặc “Sao chép mã”."
                sampleLabel="MẪU"
              />
            </div>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-md lg:grid-cols-2">
            <Card className="p-md space-y-sm">
              <div className="flex items-center justify-between gap-xs">
                <h3 className="text-headline-sm font-semibold text-fg">
                  Phễu lưu lượng phòng chờ (Mẫu)
                </h3>
                <Badge variant="neutral">Ops Funnel</Badge>
              </div>
              <FunnelBarChart steps={DEMO_FUNNEL_STEPS} />
              <div className="grid grid-cols-1 gap-sm pt-xs sm:grid-cols-2">
                <LiveSparkline
                  title="Tốc độ admit (Mẫu)"
                  values={[32, 38, 41, 45, 44, 52, 58, 60]}
                  unit="khách/giây"
                />
                <LiveSparkline
                  title="Độ sâu hàng đợi (Mẫu)"
                  values={[4820, 4690, 4540, 4410, 4300, 4180]}
                  unit="khách"
                  strokeColor="#18794e"
                />
              </div>
            </Card>

            <Card className="p-md space-y-sm">
              <div className="flex items-center justify-between gap-xs">
                <h3 className="text-headline-sm font-semibold text-fg">
                  Hiệu suất &amp; cổng thanh toán (Mẫu)
                </h3>
                <Badge variant="neutral">Organizer</Badge>
              </div>
              <TierFillChart tiers={DEMO_TIER_FILL} />
              <PaymentDonutChart
                breakdown={DEMO_PAYMENT_BREAKDOWN}
                totalAmount={920_800_000}
              />
            </Card>
          </div>
        )}
      </div>
    </section>
  );
}
