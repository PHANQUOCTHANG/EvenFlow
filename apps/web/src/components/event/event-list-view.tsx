"use client";

import Link from "next/link";
import { useMemo, useState } from "react";

import { EventCard } from "@/components/event/event-card";
import { Alert, Button } from "@/components/ui";
import {
  LayoutGridIcon,
  ListIcon,
  SearchIcon,
  SlidersHorizontalIcon,
} from "@/components/ui/icons";
import { cn } from "@/lib/cn";
import type { EventDetailSnapshot } from "@/lib/types/event";

export interface EventListViewProps {
  events: EventDetailSnapshot[];
  /** Co loi khi tai danh sach: hien error state (KHONG bao gio thay bang du lieu mau). */
  error?: boolean;
}

type StatusFilter = "ALL" | "ON_SALE" | "SCHEDULED" | "SOLD_OUT";
type SortOption = "default" | "soonest" | "sale-soonest" | "title-asc";
type ViewMode = "grid" | "list";

const STATUS_FILTERS: ReadonlyArray<{ id: StatusFilter; label: string }> = [
  { id: "ALL", label: "Tất cả" },
  { id: "ON_SALE", label: "Đang bán" },
  { id: "SCHEDULED", label: "Sắp mở bán" },
  // Giu nhan khac "Hết vé" de khong trung voi badge tren EventCard trong test tim kiem.
  { id: "SOLD_OUT", label: "Đã hết vé" },
];

const SORT_OPTIONS: ReadonlyArray<{ id: SortOption; label: string }> = [
  { id: "default", label: "Mặc định" },
  { id: "soonest", label: "Sắp diễn ra" },
  { id: "sale-soonest", label: "Mở bán sớm nhất" },
  { id: "title-asc", label: "Tên A–Z" },
];

function safeEpoch(iso: string): number {
  const ms = Date.parse(iso);
  return Number.isFinite(ms) ? ms : Number.MAX_SAFE_INTEGER;
}

/** Danh sach the su kien cong khai: co tim kiem, loc trang thai, sap xep va 3 trang thai chuan (AC-17). */
export function EventListView({ events, error = false }: EventListViewProps) {
  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("ALL");
  const [sortBy, setSortBy] = useState<SortOption>("default");
  const [viewMode, setViewMode] = useState<ViewMode>("grid");

  const filteredEvents = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = events.filter((event) => {
      if (statusFilter !== "ALL" && event.state !== statusFilter) {
        return false;
      }
      if (!q) return true;
      return (
        event.title.toLowerCase().includes(q) ||
        event.venue.toLowerCase().includes(q)
      );
    });

    if (sortBy === "soonest") {
      return [...list].sort((a, b) => safeEpoch(a.startsAt) - safeEpoch(b.startsAt));
    }
    if (sortBy === "sale-soonest") {
      return [...list].sort((a, b) => safeEpoch(a.saleStartAt) - safeEpoch(b.saleStartAt));
    }
    if (sortBy === "title-asc") {
      return [...list].sort((a, b) => a.title.localeCompare(b.title, "vi"));
    }
    return list;
  }, [events, query, statusFilter, sortBy]);

  const isDefaultUnfiltered =
    statusFilter === "ALL" && !query.trim() && sortBy === "default" && filteredEvents.length >= 3;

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
      {/* Thanh tim kiem, sap xep & bo loc trang thai */}
      <div className="flex flex-col gap-md rounded-card border border-border bg-surface p-md shadow-card">
        <div className="flex flex-col gap-sm sm:flex-row sm:items-center sm:justify-between">
          <div className="relative flex-1 sm:max-w-md">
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

          <div className="flex flex-wrap items-center gap-xs">
            <SlidersHorizontalIcon size={15} className="shrink-0 text-fg-muted" />
            <label htmlFor="event-sort-select" className="sr-only">
              Sắp xếp sự kiện
            </label>
            <select
              id="event-sort-select"
              aria-label="Sắp xếp sự kiện"
              value={sortBy}
              onChange={(e) => setSortBy(e.target.value as SortOption)}
              className="ef-focus-ring h-11 flex-1 rounded-control border border-border-strong bg-surface px-sm text-label-md text-fg sm:w-auto sm:flex-none"
            >
              {SORT_OPTIONS.map((option) => (
                <option key={option.id} value={option.id}>
                  {option.label}
                </option>
              ))}
            </select>

            <div
              role="group"
              aria-label="Chế độ hiển thị"
              className="inline-flex h-11 items-center rounded-control border border-border-strong bg-surface-subtle p-xxs"
            >
              <button
                type="button"
                aria-pressed={viewMode === "grid"}
                aria-label="Lưới"
                onClick={() => setViewMode("grid")}
                className={cn(
                  "ef-focus-ring inline-flex h-9 items-center gap-xs rounded-control px-sm text-label-sm transition-colors",
                  viewMode === "grid"
                    ? "bg-surface text-fg shadow-card"
                    : "text-fg-muted hover:text-fg",
                )}
              >
                <LayoutGridIcon size={15} />
                <span className="hidden sm:inline">Lưới</span>
              </button>
              <button
                type="button"
                aria-pressed={viewMode === "list"}
                aria-label="Danh sách"
                onClick={() => setViewMode("list")}
                className={cn(
                  "ef-focus-ring inline-flex h-9 items-center gap-xs rounded-control px-sm text-label-sm transition-colors",
                  viewMode === "list"
                    ? "bg-surface text-fg shadow-card"
                    : "text-fg-muted hover:text-fg",
                )}
              >
                <ListIcon size={15} />
                <span className="hidden sm:inline">Danh sách</span>
              </button>
            </div>
          </div>
        </div>

        <div className="flex flex-col gap-sm border-t border-border/60 pt-sm sm:flex-row sm:items-center sm:justify-between">
          <div className="-mx-xxs overflow-x-auto px-xxs pb-xxs sm:overflow-visible sm:pb-0">
            <div
              className="flex w-max items-center gap-xs sm:w-auto sm:flex-wrap"
              role="group"
              aria-label="Lọc theo trạng thái mở bán"
            >
              {STATUS_FILTERS.map((item) => {
                const active = statusFilter === item.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    aria-pressed={active}
                    onClick={() => setStatusFilter(item.id)}
                    className={cn(
                      "ef-focus-ring h-10 shrink-0 whitespace-nowrap rounded-full border px-md text-label-md transition-colors sm:h-9",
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

          <p className="text-body-sm text-fg-muted tabular-nums">
            Hiển thị <strong className="text-fg">{filteredEvents.length}</strong> / {events.length} sự kiện
          </p>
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
              setSortBy("default");
            }}
          >
            Xoá bộ lọc
          </Button>
        </div>
      ) : (
        <div
          className={
            viewMode === "list"
              ? "flex flex-col gap-md"
              : "grid grid-cols-1 gap-lg md:grid-cols-2 lg:grid-cols-3"
          }
        >
          {filteredEvents.map((event, idx) => {
            const isSpotlight =
              viewMode === "grid" && isDefaultUnfiltered && idx === 0 && event.state === "ON_SALE";
            return (
              <EventCard
                key={event.id}
                title={event.title}
                venue={event.venue}
                startsAt={event.startsAt}
                state={event.state}
                layout={viewMode}
                href={`/events/${event.slug}`}
                className={
                  isSpotlight ? "border-primary/45 ring-1 ring-primary/15 md:col-span-2" : undefined
                }
              />
            );
          })}
        </div>
      )}
    </div>
  );
}
