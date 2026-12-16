"use client";

/** Danh sách sự kiện cho war room (ops-warroom AC-26). Tải ở client: token nằm ở trình duyệt. */

import Link from "next/link";
import { useCallback, useEffect, useMemo, useState } from "react";

import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ArrowRightIcon, SearchIcon } from "@/components/ui/icons";
import { Spinner } from "@/components/ui/spinner";
import { cn } from "@/lib/cn";
import { listOpsEvents, saleStateLabel, type OpsEventListItem } from "@/lib/ops-service";

type ListState =
  | { status: "loading" }
  | { status: "error" }
  | { status: "ready"; events: OpsEventListItem[] };

type OpsFilter = "ALL" | "ON_SALE" | "OTHER";

export function OpsEventsClient() {
  const [state, setState] = useState<ListState>({ status: "loading" });
  const [attempt, setAttempt] = useState(0);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<OpsFilter>("ALL");

  const load = useCallback(async () => {
    setState({ status: "loading" });
    try {
      setState({ status: "ready", events: await listOpsEvents() });
    } catch {
      setState({ status: "error" });
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load, attempt]);

  const filteredEvents = useMemo(() => {
    if (state.status !== "ready") return [];
    const q = query.trim().toLowerCase();
    return state.events.filter((event) => {
      if (filter === "ON_SALE" && event.saleState !== "ON_SALE") return false;
      if (filter === "OTHER" && event.saleState === "ON_SALE") return false;
      if (!q) return true;
      return (
        event.eventTitle.toLowerCase().includes(q) ||
        event.eventId.toLowerCase().includes(q)
      );
    });
  }, [state, query, filter]);

  if (state.status === "loading") {
    return (
      <div className="flex items-center gap-sm py-md text-fg-muted">
        <Spinner size="md" />
        <span>Đang tải danh sách sự kiện</span>
      </div>
    );
  }

  if (state.status === "error") {
    return (
      <div className="space-y-md">
        <Alert variant="error" title="Không tải được danh sách sự kiện">
          Kiểm tra kết nối rồi thử lại.
        </Alert>
        <Button variant="secondary" onClick={() => setAttempt((n) => n + 1)}>
          Thử lại
        </Button>
      </div>
    );
  }

  if (state.events.length === 0) {
    return <p className="text-body-md text-fg-muted">Chưa có sự kiện nào đang hoặc sắp mở bán</p>;
  }

  return (
    <div className="space-y-md">
      <div className="flex flex-col gap-sm rounded-card border border-border bg-surface p-md shadow-card sm:flex-row sm:items-center sm:justify-between">
        <div className="relative flex-1 sm:max-w-sm">
          <SearchIcon
            size={16}
            className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-fg-muted"
          />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            aria-label="Tìm sự kiện trong war room"
            placeholder="Tìm theo tên hoặc mã sự kiện..."
            className="ef-focus-ring h-11 w-full rounded-control border border-border-strong bg-surface pl-9 pr-md text-body-md text-fg placeholder:text-fg-muted"
          />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-sm">
          <div className="flex items-center gap-xs" role="group" aria-label="Lọc trạng thái sự kiện">
            {[
              { id: "ALL" as const, label: "Tất cả" },
              { id: "ON_SALE" as const, label: "Đang mở bán" },
              { id: "OTHER" as const, label: "Khác" },
            ].map((item) => {
              const active = filter === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  aria-pressed={active}
                  onClick={() => setFilter(item.id)}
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

          <span className="text-body-sm text-fg-muted tabular-nums">
            Hiển thị <strong className="text-fg">{filteredEvents.length}</strong> /{" "}
            {state.events.length} sự kiện
          </span>
        </div>
      </div>

      {filteredEvents.length === 0 ? (
        <Card className="p-lg text-center space-y-sm">
          <p className="text-body-md font-medium text-fg">Không tìm thấy sự kiện phù hợp.</p>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setQuery("");
              setFilter("ALL");
            }}
          >
            Xoá bộ lọc
          </Button>
        </Card>
      ) : (
        <ul className="space-y-sm">
          {filteredEvents.map((event) => (
            <li key={event.eventId}>
              <Card className="p-0 transition-colors hover:border-primary/50">
                <Link
                  href={`/ops/events/${event.eventId}`}
                  className="ef-focus-ring flex items-center justify-between gap-md rounded-card p-md hover:bg-surface-subtle"
                >
                  <span className="font-semibold text-fg">{event.eventTitle}</span>
                  <span className="flex shrink-0 items-center gap-sm">
                    <Badge variant={event.saleState === "ON_SALE" ? "admitted" : "neutral"}>
                      {saleStateLabel(event.saleState)}
                    </Badge>
                    <ArrowRightIcon size={16} className="text-fg-muted" />
                  </span>
                </Link>
              </Card>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
