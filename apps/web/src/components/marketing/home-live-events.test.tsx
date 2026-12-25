import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import * as eventService from "@/lib/event-service";
import type { EventDetailSnapshot } from "@/lib/types/event";

import { HomeLiveEvents } from "./home-live-events";

const makeEvent = (over: Partial<EventDetailSnapshot>): EventDetailSnapshot =>
  ({
    id: "evt-1",
    slug: "su-kien-1",
    title: "Sự kiện 1",
    description: "",
    venue: "Hà Nội",
    startsAt: "2026-12-01T12:00:00Z",
    saleStartAt: "2026-11-01T03:00:00Z",
    state: "ON_SALE",
    maxPerOrder: 4,
    tiers: [],
    ...over,
  }) as EventDetailSnapshot;

afterEach(() => {
  vi.restoreAllMocks();
});

describe("HomeLiveEvents", () => {
  it("uu tien su kien ON_SALE va hien toi da 3 the su kien", async () => {
    vi.spyOn(eventService, "getAllPublicEvents").mockResolvedValue([
      makeEvent({ id: "1", slug: "het-ve", title: "Sold Out Show", state: "SOLD_OUT" }),
      makeEvent({ id: "2", slug: "sap-mo", title: "Scheduled Show", state: "SCHEDULED" }),
      makeEvent({ id: "3", slug: "mo-ban-1", title: "On Sale One", state: "ON_SALE" }),
      makeEvent({ id: "4", slug: "mo-ban-2", title: "On Sale Two", state: "ON_SALE" }),
    ]);

    render(<HomeLiveEvents />);

    await waitFor(() => {
      expect(screen.getByText("On Sale One")).toBeInTheDocument();
    });

    const detailLinks = screen.getAllByRole("link", { name: /Xem chi tiết/i });
    expect(detailLinks).toHaveLength(3);
    expect(detailLinks.map((el) => el.getAttribute("href"))).toEqual([
      "/events/mo-ban-1",
      "/events/mo-ban-2",
      "/events/sap-mo",
    ]);
  });

  it("hien CTA du phong than thien khi danh sach rong hoac API loi", async () => {
    vi.spyOn(eventService, "getAllPublicEvents").mockRejectedValue(new Error("offline"));

    render(<HomeLiveEvents />);

    await waitFor(() => {
      expect(screen.getByRole("link", { name: /Khám phá sự kiện/i })).toHaveAttribute(
        "href",
        "/events",
      );
    });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});
