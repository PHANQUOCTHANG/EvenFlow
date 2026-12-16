import Link from "next/link";

import { Badge, type BadgeVariant } from "@/components/ui";
import { ArrowRightIcon, CalendarIcon, MapPinIcon } from "@/components/ui/icons";
import { cn } from "@/lib/cn";
import { toEpochMs } from "@/lib/server-time";
import type { EventStatus } from "@/lib/types/event";

/** 6 trang thai cong khai theo state machine o docs/01-nghiep-vu.md dong 22-23:
 *  SCHEDULED -> ON_SALE -> SOLD_OUT | CLOSED -> COMPLETED, va nhanh CANCELLED.
 *
 *  Handoff muc 11.2 chi liet 4 nhan (scheduled / on-sale / sold-out / cancelled), thieu
 *  CLOSED va COMPLETED. Hai cai do KHAC nhau va khac SOLD_OUT: CLOSED la het gio ban (ve co
 *  the van con), COMPLETED la su kien da dien ra. docs/01 la nguon chuan nghiep vu. */
export type EventPublicState = Exclude<EventStatus, "DRAFT" | "PENDING_REVIEW" | "REJECTED">;

interface StateCopy {
  badge: BadgeVariant;
  badgeText: string;
  note: string;
  /** Giam nhan thi giac nhung VAN hien thi — DESIGN.md: giu bo cuc trang, khong an the.
   *  Chi lam mo ANH + vien net dut, KHONG ha opacity ca the: opacity lam chu mat tuong phan WCAG AA. */
  dimmed: boolean;
}

const STATE: Record<EventPublicState, StateCopy> = {
  SCHEDULED: {
    badge: "pending",
    badgeText: "Chưa mở bán",
    note: "Sự kiện đã được duyệt, chưa tới giờ mở bán.",
    dimmed: false,
  },
  ON_SALE: {
    badge: "admitted",
    badgeText: "Đang mở bán",
    note: "",
    dimmed: false,
  },
  SOLD_OUT: {
    badge: "soldout",
    badgeText: "Hết vé",
    note: "Mọi hạng vé đã bán hết.",
    dimmed: true,
  },
  CLOSED: {
    badge: "neutral",
    badgeText: "Đã đóng bán",
    note: "Đã hết thời gian bán vé cho sự kiện này.",
    dimmed: true,
  },
  COMPLETED: {
    badge: "neutral",
    badgeText: "Đã diễn ra",
    note: "Sự kiện đã kết thúc.",
    dimmed: true,
  },
  CANCELLED: {
    badge: "failed",
    badgeText: "Đã huỷ",
    // Dung dung cach noi cua docs/01 dong 23: "CANCELLED (hoan tien toan bo)".
    note: "Sự kiện bị huỷ. Hoàn tiền toàn bộ cho mọi vé đã mua.",
    dimmed: true,
  },
};

/** Gio dia diem, co dinh +07:00. */
const VENUE_OFFSET_MINUTES = 7 * 60;

function formatVenueTime(value: number | string): string | null {
  const ms = toEpochMs(value);
  if (ms === null) return null;

  const shifted = new Date(ms + VENUE_OFFSET_MINUTES * 60_000);
  const pad = (n: number) => String(n).padStart(2, "0");

  return (
    `${pad(shifted.getUTCDate())}/${pad(shifted.getUTCMonth() + 1)}/${shifted.getUTCFullYear()}` +
    ` ${pad(shifted.getUTCHours())}:${pad(shifted.getUTCMinutes())}`
  );
}

export interface EventCardProps {
  /** Trang thai khong cong khai (DRAFT / PENDING_REVIEW / REJECTED) hien nhu "da dong ban". */
  state: EventStatus;
  title: string;
  venue?: string;
  /** Epoch ms hoac ISO-8601 CO mui gio. */
  startsAt?: number | string;
  imageUrl?: string;
  /** Khong co thi KHONG render link — mot link dan toi 404 te hon khong co link. */
  href?: string;
  loading?: boolean;
  /** Che do bo cuc the: dang luoi (mac dinh) hoac danh sach ngang tren desktop/tablet. */
  layout?: "grid" | "list";
  className?: string;
}

const SHELL =
  "group flex flex-col overflow-hidden rounded-card border border-border bg-surface shadow-card transition-all duration-200";

export function EventCard({
  state,
  title,
  venue,
  startsAt,
  imageUrl,
  href,
  loading = false,
  layout = "grid",
  className,
}: EventCardProps) {
  if (loading) {
    return (
      <div aria-busy="true" className={cn(SHELL, className)}>
        <span className="sr-only">Đang tải thông tin sự kiện</span>
        {/* ef-pulse tat o prefers-reduced-motion, xem globals.css */}
        <div aria-hidden="true" className="ef-pulse aspect-[16/9] w-full bg-neutral-soft" />
        <div aria-hidden="true" className="flex flex-col gap-sm p-md">
          <div className="ef-pulse h-5 w-3/4 rounded-sm bg-neutral-soft" />
          <div className="ef-pulse h-4 w-1/2 rounded-sm bg-neutral-soft" />
        </div>
      </div>
    );
  }

  const copy = STATE[state as EventPublicState] ?? STATE.CLOSED;
  const time = startsAt === undefined ? null : formatVenueTime(startsAt);
  const image = typeof imageUrl === "string" && imageUrl.trim() !== "" ? imageUrl.trim() : null;

  return (
    <div
      data-state={state}
      data-layout={layout}
      className={cn(
        SHELL,
        layout === "list" && "md:flex-row",
        copy.dimmed
          ? "border-dashed"
          : "hover:-translate-y-0.5 hover:border-primary/50 hover:shadow-float",
        className,
      )}
    >
      {image ? (
        /* eslint-disable-next-line @next/next/no-img-element */
        <img
          src={image}
          alt=""
          className={cn(
            "aspect-[16/9] w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]",
            layout === "list" && "md:aspect-auto md:h-auto md:min-h-[172px] md:w-64 md:shrink-0",
            copy.dimmed && "opacity-60 grayscale",
          )}
        />
      ) : (
        /* Nen artwork toi gian Orbital Cosmos (tuyet doi KHONG dung lop opacity-* ngoai <img>). */
        <div
          aria-hidden="true"
          className={cn(
            "relative aspect-[16/9] w-full overflow-hidden bg-cosmos-bg",
            layout === "list" && "md:aspect-auto md:min-h-[172px] md:w-64 md:shrink-0",
          )}
        >
          <div
            className="absolute inset-0"
            style={{
              background: copy.dimmed
                ? "radial-gradient(circle at 50% 50%, rgba(148, 163, 184, 0.2), rgba(7, 12, 24, 0.96) 72%)"
                : "radial-gradient(circle at 28% 26%, rgba(91, 85, 231, 0.42), transparent 56%), radial-gradient(circle at 78% 72%, rgba(69, 199, 138, 0.22), transparent 52%)",
            }}
          />
          <svg viewBox="0 0 320 180" className="h-full w-full">
            <g fill="none" stroke={copy.dimmed ? "rgba(148, 163, 184, 0.25)" : "rgba(165, 180, 252, 0.34)"} strokeWidth="1">
              <ellipse cx="160" cy="90" rx="115" ry="42" transform="rotate(-14 160 90)" />
              <ellipse cx="160" cy="90" rx="74" ry="27" transform="rotate(11 160 90)" />
            </g>
            <circle
              cx="160"
              cy="90"
              r="7"
              fill={copy.dimmed ? "rgba(148, 163, 184, 0.5)" : "rgba(139, 135, 245, 0.9)"}
            />
            {state === "ON_SALE" ? (
              <circle cx="248" cy="54" r="4" fill="rgba(69, 199, 138, 0.95)" />
            ) : null}
          </svg>
        </div>
      )}

      <div className="flex min-w-0 flex-1 flex-col gap-sm p-md">
        <Badge variant={copy.badge} className="self-start">
          {copy.badgeText}
        </Badge>
        <h3 className="break-words text-headline-sm text-fg">{title}</h3>

        {venue ? (
          <p className="flex items-center gap-xs text-body-md text-fg-muted">
            <MapPinIcon size={15} className="shrink-0" />
            <span>{venue}</span>
          </p>
        ) : null}
        {time ? (
          <p className="flex items-center gap-xs text-body-md tabular-nums text-fg-muted">
            <CalendarIcon size={15} className="shrink-0" />
            <span>
              {time} <span className="text-body-sm">(giờ địa điểm)</span>
            </span>
          </p>
        ) : null}
        {copy.note ? <p className="text-body-sm text-fg-muted">{copy.note}</p> : null}

        {href ? (
          <Link
            href={href}
            className="ef-focus-ring mt-auto inline-flex items-center gap-xs self-start rounded-control text-label-lg text-primary hover:underline"
          >
            <span>Xem chi tiết</span>
            <ArrowRightIcon size={15} className="transition-transform group-hover:translate-x-0.5" />
          </Link>
        ) : null}
      </div>
    </div>
  );
}
