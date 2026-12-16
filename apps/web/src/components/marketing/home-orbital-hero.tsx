import Link from "next/link";

import { Card } from "@/components/ui";
import {
  ActivityIcon,
  ArrowRightIcon,
  BarChart3Icon,
  OrbitIcon,
  ShieldCheckIcon,
  SparklesIcon,
  TicketIcon,
  ZapIcon,
} from "@/components/ui/icons";

import { HomeLiveEvents } from "./home-live-events";

const FAIR_QUEUE_STEPS = [
  {
    step: "01",
    title: "Sảnh chờ bình đẳng (LOBBY)",
    body: "Mọi người vào trước giờ mở bán được đưa vào cùng một quỹ đạo chờ — vào sớm hơn không tạo lợi thế xếp hạng.",
    Icon: OrbitIcon,
  },
  {
    step: "02",
    title: "Xáo trộn T0 & Thứ hạng trực tiếp",
    body: "Đúng thời điểm mở bán, hệ thống xáo trộn ngẫu nhiên toàn bộ sảnh chờ và điều tiết lượt vào mượt mà qua SSE.",
    Icon: ZapIcon,
  },
  {
    step: "03",
    title: "Giữ ghế 10:00 & Vé QR ký số",
    body: "Khóa chỗ nguyên tử qua Redis Lua + Postgres Transaction để không bao giờ bán quá vé; phát hành vé QR chống giả mạo.",
    Icon: TicketIcon,
  },
] as const;

const WORKSPACES = [
  {
    href: "/events",
    title: "Khám phá sự kiện",
    description: "Duyệt danh sách sự kiện đang mở bán, xem bản đồ hạng vé và vào phòng chờ.",
    Icon: TicketIcon,
  },
  {
    href: "/showcase",
    title: "Phòng chờ 3D & Design System",
    description: "Trải nghiệm trực tiếp Vũ trụ quỹ đạo 3D, Odometer thứ hạng và Vé 3D Holographic.",
    Icon: SparklesIcon,
  },
  {
    href: "/organizer/events",
    title: "Ban tổ chức (Organizer)",
    description: "Khởi tạo sự kiện, cấu hình hạng vé, theo dõi kiểm duyệt AI và doanh số realtime.",
    Icon: BarChart3Icon,
  },
  {
    href: "/ops/events",
    title: "Vận hành (Ops War Room)",
    description: "Giám sát phễu chuyển đổi, điều chỉnh nhịp admit và kiểm soát suy biến AI.",
    Icon: ActivityIcon,
  },
] as const;

/** Trang chu Storefront tinh / ISR than thien CDN theo kien truc EventFlow. */
export function HomeOrbitalHero() {
  return (
    <div className="flex flex-col gap-xl">
      {/* 1. Orbital Cosmos Hero */}
      <section className="relative overflow-hidden rounded-panel border border-border bg-cosmos-bg p-md text-cosmos-fg shadow-modal sm:p-xl lg:p-2xl">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0"
          style={{
            background:
              "radial-gradient(circle at 18% 22%, rgba(91, 85, 231, 0.34), transparent 54%), radial-gradient(circle at 85% 75%, rgba(69, 199, 138, 0.2), transparent 48%)",
          }}
        />
        <svg
          aria-hidden="true"
          viewBox="0 0 900 420"
          preserveAspectRatio="xMidYMid slice"
          className="pointer-events-none absolute inset-0 h-full w-full opacity-35"
        >
          <g fill="none" stroke="rgba(165, 180, 252, 0.25)" strokeWidth="1">
            <ellipse cx="640" cy="210" rx="340" ry="130" transform="rotate(-14 640 210)" />
            <ellipse cx="640" cy="210" rx="230" ry="86" transform="rotate(11 640 210)" />
            <ellipse cx="640" cy="210" rx="125" ry="48" transform="rotate(-6 640 210)" />
          </g>
          <circle cx="640" cy="210" r="9" fill="rgba(139, 135, 245, 0.9)" />
          <circle cx="385" cy="145" r="3" fill="rgba(69, 199, 138, 0.85)" />
          <circle cx="790" cy="285" r="2.5" fill="rgba(240, 179, 85, 0.8)" />
        </svg>

        <div className="relative z-10 flex w-full max-w-2xl flex-col gap-md">
          <div className="inline-flex max-w-full w-fit items-center gap-xs rounded-full border border-white/15 bg-white/5 px-sm py-xxs text-label-sm text-cosmos-fg">
            <OrbitIcon size={14} className="shrink-0" />
            <span className="truncate">EventFlow · High-Throughput Ticketing</span>
          </div>

          <h1 className="text-headline-xl font-bold text-cosmos-fg sm:text-[2.625rem] sm:leading-[3.125rem]">
            EventFlow
          </h1>

          <p className="text-headline-md font-semibold text-cosmos-fg sm:text-headline-lg">
            Đặt vé sự kiện quy mô lớn — Công bằng từ giây đầu tiên.
          </p>

          <p className="text-body-md text-cosmos-fg-muted sm:text-body-lg">
            Nền tảng bán vé chịu tải đột biến với phòng chờ ảo xáo trộn ngẫu nhiên tại T0, giữ ghế chính xác 10:00 và trợ lý AI đồng hành xuyên suốt.
          </p>

          <div className="flex flex-col gap-sm pt-xs sm:flex-row sm:flex-wrap">
            <Link
              href="/events"
              className="ef-focus-ring inline-flex min-h-12 items-center justify-center gap-xs rounded-control bg-primary px-lg py-sm text-center text-label-lg text-primary-fg shadow-float transition-colors hover:bg-primary-hover md:min-h-11"
            >
              <span>Khám phá sự kiện</span>
              <ArrowRightIcon size={16} className="shrink-0" />
            </Link>
            <Link
              href="/showcase"
              className="ef-focus-ring inline-flex min-h-12 items-center justify-center gap-xs rounded-control border border-white/25 bg-white/10 px-lg py-sm text-center text-label-lg text-cosmos-fg transition-colors hover:bg-white/15 md:min-h-11"
            >
              <SparklesIcon size={16} className="shrink-0" />
              <span>Trải nghiệm phòng chờ 3D</span>
            </Link>
          </div>

          <div className="flex flex-wrap gap-md pt-sm text-body-sm text-cosmos-fg-muted">
            <span className="inline-flex items-center gap-xs">
              <ShieldCheckIcon size={15} className="text-success" />
              <span>0% Oversell (Redis Lua + Postgres)</span>
            </span>
            <span className="inline-flex items-center gap-xs">
              <OrbitIcon size={15} className="text-primary" />
              <span>Xáo trộn công bằng tại T0</span>
            </span>
            <span className="inline-flex items-center gap-xs">
              <SparklesIcon size={15} className="text-accent" />
              <span>AI hỗ trợ 4 nấc suy biến</span>
            </span>
          </div>
        </div>
      </section>

      {/* 2. Su kien that dang & sap mo ban (client hydration, khong chan SSR/ISR) */}
      <HomeLiveEvents />

      {/* 3. Quy trinh Phong cho cong bang */}
      <section aria-labelledby="fair-queue-heading" className="space-y-md">
        <div className="space-y-xs">
          <h2 id="fair-queue-heading" className="text-headline-lg text-fg">
            Cơ chế Phòng chờ công bằng (Fair Queue)
          </h2>
          <p className="text-body-md text-fg-muted">
            Biến đỉnh tải hàng trăm nghìn lượt truy cập thành dòng chảy ổn định và minh bạch cho mọi người mua.
          </p>
        </div>

        <div className="grid grid-cols-1 gap-md md:grid-cols-3">
          {FAIR_QUEUE_STEPS.map(({ step, title, body, Icon }) => (
            <Card key={step} className="h-full transition-shadow hover:shadow-float">
              <div className="flex flex-col gap-sm">
                <div className="flex items-center justify-between">
                  <span className="inline-flex h-9 w-9 items-center justify-center rounded-control bg-info-soft text-primary">
                    <Icon size={18} />
                  </span>
                  <span className="font-mono text-label-md text-fg-muted">{step}</span>
                </div>
                <h3 className="text-headline-sm text-fg">{title}</h3>
                <p className="text-body-md text-fg-muted">{body}</p>
              </div>
            </Card>
          ))}
        </div>
      </section>

      {/* 3. Khu vuc dieu huong nhanh theo vai tro */}
      <section aria-labelledby="workspaces-heading" className="space-y-md">
        <h2 id="workspaces-heading" className="text-headline-lg text-fg">
          Không gian làm việc &amp; Trải nghiệm
        </h2>
        <div className="grid grid-cols-1 gap-md sm:grid-cols-2">
          {WORKSPACES.map(({ href, title, description, Icon }) => (
            <Link
              key={href}
              href={href}
              className="ef-focus-ring group flex items-start gap-md rounded-card border border-border bg-surface p-md shadow-card transition-all hover:-translate-y-0.5 hover:border-primary/50 hover:shadow-float"
            >
              <span className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-control bg-surface-subtle text-primary transition-colors group-hover:bg-primary group-hover:text-primary-fg">
                <Icon size={18} />
              </span>
              <span className="flex flex-1 flex-col gap-xxs">
                <span className="flex items-center justify-between gap-xs text-headline-sm text-fg">
                  <span>{title}</span>
                  <ArrowRightIcon size={15} className="text-fg-muted transition-transform group-hover:translate-x-0.5 group-hover:text-primary" />
                </span>
                <span className="text-body-sm text-fg-muted">{description}</span>
              </span>
            </Link>
          ))}
        </div>
      </section>
    </div>
  );
}
