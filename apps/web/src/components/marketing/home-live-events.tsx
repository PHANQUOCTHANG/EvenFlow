"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";

import { EventCard } from "@/components/event/event-card";
import { ArrowRightIcon, SparklesIcon } from "@/components/ui/icons";
import { getAllPublicEvents } from "@/lib/event-service";
import type { EventDetailSnapshot, EventStatus } from "@/lib/types/event";

const STATUS_PRIORITY: Record<EventStatus, number> = {
  ON_SALE: 0,
  SCHEDULED: 1,
  SOLD_OUT: 2,
  CLOSED: 3,
  COMPLETED: 4,
  CANCELLED: 5,
  DRAFT: 6,
  PENDING_REVIEW: 7,
  REJECTED: 8,
};

/** Tai toi da 3 su kien that sau khi mount tren trinh duyet (khong chan SSR/ISR). */
export function HomeLiveEvents() {
  const [events, setEvents] = useState<EventDetailSnapshot[] | null>(null);

  useEffect(() => {
    let cancelled = false;
    getAllPublicEvents()
      .then((list) => {
        if (!cancelled) {
          setEvents(Array.isArray(list) ? list : []);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setEvents([]);
        }
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const featured = useMemo(() => {
    if (!events) return [];
    return [...events]
      .sort((a, b) => STATUS_PRIORITY[a.state] - STATUS_PRIORITY[b.state])
      .slice(0, 3);
  }, [events]);

  return (
    <section aria-labelledby="home-live-events-heading" className="space-y-lg">
      <div className="flex flex-wrap items-end justify-between gap-md">
        <div className="space-y-xs">
          <p className="inline-flex items-center gap-xs text-label-md font-semibold uppercase tracking-wider text-primary">
            <span aria-hidden="true" className="relative flex h-2 w-2">
              <span className="ef-heartbeat-ping absolute inline-flex h-full w-full rounded-full bg-success" />
              <span className="relative inline-flex h-2 w-2 rounded-full bg-success" />
            </span>
            <SparklesIcon size={15} />
            <span>Tâm điểm mở bán</span>
          </p>
          <h2 id="home-live-events-heading" className="text-headline-lg font-bold text-fg">
            Sự kiện đang và sắp mở cổng
          </h2>
        </div>

        <Link
          href="/events"
          className="ef-focus-ring inline-flex min-h-11 items-center gap-xs rounded-control border border-border-strong bg-surface px-md py-xs text-label-md text-fg transition-colors hover:bg-surface-subtle"
        >
          <span>Xem tất cả sự kiện</span>
          <ArrowRightIcon size={15} />
        </Link>
      </div>

      {events === null ? (
        <div
          aria-label="Đang tải sự kiện nổi bật"
          className="grid grid-cols-1 gap-lg md:grid-cols-2 lg:grid-cols-3"
        >
          {[0, 1, 2].map((slot) => (
            <div
              key={slot}
              className="h-64 animate-pulse rounded-card border border-border bg-surface p-lg"
            >
              <div className="mb-md h-5 w-24 rounded-full bg-surface-subtle" />
              <div className="mb-sm h-6 w-4/5 rounded-control bg-surface-subtle" />
              <div className="mb-md h-4 w-3/5 rounded-control bg-surface-subtle" />
              <div className="mt-auto h-10 w-full rounded-control bg-surface-subtle" />
            </div>
          ))}
        </div>
      ) : featured.length > 0 ? (
        <div className="grid grid-cols-1 gap-lg md:grid-cols-2 lg:grid-cols-3">
          {featured.map((event) => (
            <EventCard
              key={event.id}
              title={event.title}
              venue={event.venue}
              startsAt={event.startsAt}
              state={event.state}
              href={`/events/${event.slug}`}
            />
          ))}
        </div>
      ) : (
        <div className="flex flex-col items-start justify-between gap-md rounded-panel border border-border bg-surface p-lg shadow-card sm:flex-row sm:items-center">
          <div className="space-y-xxs">
            <p className="text-headline-sm font-semibold text-fg">
              Lịch mở bán luôn được cập nhật theo thời gian thực
            </p>
            <p className="text-body-sm text-fg-muted">
              Truy cập danh sách sự kiện để theo dõi giờ xáo trộn T0 và đặt vé chính thức.
            </p>
          </div>
          <Link
            href="/events"
            className="ef-focus-ring inline-flex min-h-11 shrink-0 items-center gap-xs rounded-control bg-primary px-lg py-sm text-label-lg text-primary-fg transition-colors hover:bg-primary-hover"
          >
            <span>Khám phá sự kiện</span>
            <ArrowRightIcon size={16} />
          </Link>
        </div>
      )}
    </section>
  );
}
