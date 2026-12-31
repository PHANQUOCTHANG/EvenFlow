import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { EventActionPanel } from "@/components/event/event-action-panel";
import { EventStageTiers } from "@/components/event/event-stage-tiers";
import { LobbyNotice } from "@/components/event/lobby-notice";
import { TICKET_TIERS_HEADING_ID } from "@/components/event/ticket-tier-list";
import { Alert, Badge, type BadgeVariant } from "@/components/ui";
import { CalendarIcon, MapPinIcon } from "@/components/ui/icons";
import { getEventBySlug } from "@/lib/event-service";
import { toEpochMs } from "@/lib/server-time";

export const revalidate = 60;

interface PageProps {
  params: Promise<{ slug: string }>;
}

/** Khong doc backend luc build: trang sinh theo yeu cau dau tien roi ISR (revalidate = 60). */
export async function generateStaticParams() {
  return [];
}

/** Ton kho chi mang tinh goi y: fetch availability bao lam moi 10s (trang van revalidate = 60). */
const FETCH_OPTS = { revalidate: 10 } as const;

export async function generateMetadata({
  params,
}: PageProps): Promise<Metadata> {
  const { slug } = await params;
  // Backend loi: dung metadata chung, khong lam hong trang.
  const event = await getEventBySlug(slug, FETCH_OPTS).catch(() => null);

  if (!event) {
    return {
      title: "Không tìm thấy sự kiện | EventFlow",
    };
  }

  return {
    title: `${event.title} | EventFlow`,
    description: event.description,
    openGraph: {
      title: event.title,
      description: event.description,
      type: "website",
    },
  };
}

const STATE_BADGE: Record<string, { label: string; variant: BadgeVariant }> = {
  SCHEDULED: { label: "Chưa mở bán", variant: "pending" },
  ON_SALE: { label: "Đang mở bán", variant: "admitted" },
  SOLD_OUT: { label: "Hết vé", variant: "soldout" },
  CLOSED: { label: "Đã đóng bán", variant: "neutral" },
  COMPLETED: { label: "Đã kết thúc", variant: "neutral" },
  CANCELLED: { label: "Đã huỷ", variant: "failed" },
};

function formatVenueTime(value: string): string {
  const ms = toEpochMs(value);
  if (ms === null) return value;
  const shifted = new Date(ms + 7 * 60 * 60_000);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(shifted.getUTCDate())}/${pad(shifted.getUTCMonth() + 1)}/${shifted.getUTCFullYear()} ${pad(shifted.getUTCHours())}:${pad(shifted.getUTCMinutes())}`;
}

export default async function EventDetailPage({ params }: PageProps) {
  const { slug } = await params;
  let event: Awaited<ReturnType<typeof getEventBySlug>>;
  try {
    event = await getEventBySlug(slug, FETCH_OPTS);
  } catch {
    // Mang / 5xx / timeout: hien trang loi co lien ket thu lai, khong nem ra ngoai render.
    return (
      <div className="py-xl" lang="vi">
        <Alert variant="error" title="Không tải được sự kiện">
          Hệ thống đang bận hoặc mất kết nối. Vui lòng{" "}
          <Link href={`/events/${encodeURIComponent(slug)}`} className="underline">
            thử lại
          </Link>{" "}
          sau ít phút.
        </Alert>
      </div>
    );
  }

  if (!event) {
    notFound();
  }

  const badgeInfo = STATE_BADGE[event.state] ?? {
    label: event.state,
    variant: "neutral" as BadgeVariant,
  };

  // Cung dieu kien voi TicketTierList (khong co hang ve thi khong render h2).
  const hasTiers = Array.isArray(event.tiers) && event.tiers.length > 0;

  return (
    <article className="py-xl">
      {/* Editorial Orbital Hero Banner */}
      <header className="relative mb-xl overflow-hidden rounded-panel border border-border bg-cosmos-bg p-lg text-cosmos-fg shadow-float sm:p-xl">
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0"
          style={{
            background:
              "radial-gradient(circle at 82% 20%, rgba(91, 85, 231, 0.3), transparent 52%), radial-gradient(circle at 18% 85%, rgba(69, 199, 138, 0.16), transparent 48%)",
          }}
        />
        <div className="relative z-10">
          <div className="mb-sm flex flex-wrap items-center gap-sm">
            <Badge variant={badgeInfo.variant}>{badgeInfo.label}</Badge>
            <span className="inline-flex items-center gap-xs text-body-sm text-cosmos-fg-muted">
              <MapPinIcon size={14} />
              <span>Địa điểm: {event.venue}</span>
            </span>
          </div>

          <h1 className="mb-md text-headline-xl font-bold text-cosmos-fg">
            {event.title}
          </h1>

          <div className="mb-lg flex flex-wrap gap-md text-body-md text-cosmos-fg-muted">
            <div className="inline-flex items-center gap-xs rounded-control border border-white/15 bg-white/5 px-sm py-xs">
              <CalendarIcon size={15} />
              <span className="font-medium text-cosmos-fg">Thời gian diễn ra: </span>
              <time dateTime={event.startsAt} className="tabular-nums">
                {formatVenueTime(event.startsAt)}
              </time>
            </div>
            <div className="inline-flex items-center gap-xs rounded-control border border-white/15 bg-white/5 px-sm py-xs">
              <CalendarIcon size={15} />
              <span className="font-medium text-cosmos-fg">Mở bán lúc: </span>
              <time dateTime={event.saleStartAt} className="tabular-nums">
                {formatVenueTime(event.saleStartAt)}
              </time>
            </div>
          </div>

          <p className="max-w-3xl text-body-lg leading-relaxed text-cosmos-fg-muted">
            {event.description}
          </p>

          <div className="mt-lg flex flex-wrap gap-xs pt-sm border-t border-white/10">
            <a
              href="#sale-action-panel"
              className="ef-focus-ring inline-flex min-h-9 items-center rounded-full border border-white/20 bg-white/10 px-md py-xxs text-label-md text-cosmos-fg transition-colors hover:bg-white/15"
            >
              Vào hàng chờ
            </a>
            <a
              href="#fair-queue-rules"
              className="ef-focus-ring inline-flex min-h-9 items-center rounded-full border border-white/20 bg-white/10 px-md py-xxs text-label-md text-cosmos-fg transition-colors hover:bg-white/15"
            >
              Quy chế công bằng
            </a>
            {hasTiers ? (
              <a
                href={`#${TICKET_TIERS_HEADING_ID}`}
                className="ef-focus-ring inline-flex min-h-9 items-center rounded-full border border-white/20 bg-white/10 px-md py-xxs text-label-md text-cosmos-fg transition-colors hover:bg-white/15"
              >
                Sơ đồ &amp; hạng vé
              </a>
            ) : null}
          </div>
        </div>
      </header>

      {/* Fair Queue Lobby notice (BR-Q1) */}
      <div id="fair-queue-rules" className="mb-xl scroll-mt-20">
        <LobbyNotice />
      </div>

      {/* Ticket Action Panel with Countdown & Jitter (BR-O2, BR-Q5) */}
      <div id="sale-action-panel" className="sticky bottom-3 z-30 mb-2xl scroll-mt-20 md:static">
        <EventActionPanel
          eventId={event.id}
          state={event.state}
          saleStartAt={event.saleStartAt}
        />
      </div>

      {/* Ticket Tiers (BR-A4) */}
      {/* Chi tro aria-labelledby khi TicketTierList that su render h2#ticket-tiers-heading (co hang ve);
        * neu khong id khong ton tai va axe bao aria-valid-attr-value. */}
      <section aria-labelledby={hasTiers ? TICKET_TIERS_HEADING_ID : undefined}>
        <EventStageTiers tiers={event.tiers} headingId={TICKET_TIERS_HEADING_ID} />
      </section>
      {hasTiers ? (
        <p className="mt-md text-body-sm text-fg-muted" lang="vi" data-testid="availability-note">
          Tình trạng vé chỉ mang tính tham khảo và có thể thay đổi; hạng vé &ldquo;Chưa rõ tình trạng&rdquo; đang
          được cập nhật.
        </p>
      ) : null}
    </article>
  );
}
