"use client";

import Link from "next/link";
import { useMemo, useState } from "react";

import { EventCard } from "@/components/event/event-card";
import { Alert, Button } from "@/components/ui";
import { SearchIcon } from "@/components/ui/icons";
import { cn } from "@/lib/cn";
import type { EventDetailSnapshot } from "@/lib/types/event";

export interface EventListViewProps {
  events: EventDetailSnapshot[];
  /** Co loi khi tai danh sach: hien error state (KHONG bao gio thay bang du lieu mau). */
  error?: boolean;
}

type StatusFilter = "ALL" | "ON_SALE" | "SCHEDULED" | "SOLD_OUT";

const STATUS_FILTERS: ReadonlyArray<{ id: StatusFilter; label: string }> = [
  { id: "ALL", label: "Tất cả" },
  { id: "ON_SALE", label: "Đang bán" },
  { id: "SCHEDULED", label: "Sắp mở bán" },
  // Giu nhan khac "Hết vé" de khong trung voi badge tren EventCard trong test tim kiem.
  { id: "SOLD_OUT", label: "Đã hết vé" },
];

/** Danh sach the su kien cong khai: co tim kiem, loc trang thai va 3 trang thai chuan (AC-17). */
export function EventListView({ events, error = false }: EventListViewProps) {
  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("ALL");

  const filteredEvents = useMemo(() => {
    const q = query.trim().toLowerCase();
    return events.filter((event) => {
      if (statusFilter !== "ALL" && event.state !== statusFilter) {
        return false;
      }
      if (!q) return true;
      return (
        event.title.toLowerCase().includes(q) ||
        event.venue.toLowerCase().includes(q)
      );
    });
  }, [events, query, statusFilter]);

  if (error) {
    return (
      <Alert variant="error" title="Không tải được danh sách sự kiện" lang="vi">
        Hệ thống đang bận hoặc mất kết nối.{" "}
        <Link href="/events" className="underline">
          Tải lại trang
        </Link>{" "}
        sau ít phút.
      </Alert>
    );
  }

  if (events.length === 0) {
    return (
      <p className="text-body-lg text-fg-muted" lang="vi">
        Hiện chưa có sự kiện nào đang mở bán. Vui lòng quay lại sau.
      </p>
    );
  }

  return (
    <div className="space-y-lg">
      {/* Thanh tim kiem & bo loc trang thai */}
      <div className="flex flex-col gap-md rounded-card border border-border bg-surface p-md shadow-card sm:flex-row sm:items-center sm:justify-between">
        <div className="relative flex-1 sm:max-w-sm">
          <SearchIcon
            size={16}
            className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-fg-muted"
          />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            aria-label="Tìm kiếm sự kiện"
            placeholder="Tìm theo tên sự kiện hoặc địa điểm..."
            className="ef-focus-ring h-11 w-full rounded-control border border-border-strong bg-surface pl-9 pr-md text-body-md text-fg placeholder:text-fg-muted"
          />
        </div>

        <div className="flex flex-wrap items-center gap-xs" role="group" aria-label="Lọc theo trạng thái mở bán">
          {STATUS_FILTERS.map((item) => {
            const active = statusFilter === item.id;
            return (
              <button
                key={item.id}
                type="button"
                aria-pressed={active}
                onClick={() => setStatusFilter(item.id)}
                className={cn(
                  "ef-focus-ring h-9 rounded-full border px-md text-label-md transition-colors",
                  active
                    ? "border-primary bg-primary text-primary-fg"
                    : "border-border bg-surface text-fg-muted hover:border-primary/40 hover:text-fg",
                )}
              >
                {item.label}
              </button>
            );
          })}
        </div>
      </div>

      {filteredEvents.length === 0 ? (
        <div className="flex flex-col items-center justify-center gap-sm rounded-panel border border-dashed border-border bg-surface p-xl text-center">
          <p className="text-body-lg text-fg">Không tìm thấy sự kiện phù hợp với bộ lọc.</p>
          <p className="text-body-sm text-fg-muted">Hãy thử từ khóa khác hoặc đặt lại bộ lọc.</p>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setQuery("");
              setStatusFilter("ALL");
            }}
          >
            Xoá bộ lọc
          </Button>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-lg md:grid-cols-2 lg:grid-cols-3">
          {filteredEvents.map((event) => (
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
      )}
    </div>
  );
}
