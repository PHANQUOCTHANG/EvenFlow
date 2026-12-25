import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { EventDetailSnapshot } from "@/lib/types/event";

import { EventListView } from "./event-list-view";

const ev = (over: Partial<EventDetailSnapshot>): EventDetailSnapshot =>
  ({
    id: "1",
    slug: "su-kien-1",
    title: "Sự kiện 1",
    description: "",
    venue: "Hà Nội",
    startsAt: "2026-12-01T12:00:00Z",
    saleStartAt: "2026-11-01T03:00:00Z",
    state: "ON_SALE",
    currency: "VND",
    maxPerOrder: 4,
    tiers: [],
    ...over,
  }) as EventDetailSnapshot;

describe("EventListView (AC-17)", () => {
  it("co du lieu: moi the co link toi /events/{slug}", () => {
    render(<EventListView events={[ev({}), ev({ id: "2", slug: "su-kien-2", title: "Sự kiện 2", state: "SOLD_OUT" })]} />);
    const links = screen.getAllByRole("link", { name: /Xem chi tiết/ });
    expect(links.map((l) => l.getAttribute("href"))).toEqual(["/events/su-kien-1", "/events/su-kien-2"]);
    expect(screen.getByText("Hết vé")).toBeInTheDocument();
  });

  it("rong: empty state, khong co alert", () => {
    render(<EventListView events={[]} />);
    expect(screen.getByText(/chưa có sự kiện nào/i)).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("loi: alert voi lien ket tai lai, ke ca khi con events", () => {
    render(<EventListView events={[ev({})]} error />);
    expect(screen.getByRole("alert")).toHaveTextContent(/Không tải được danh sách/);
    expect(screen.getByRole("link", { name: /tải lại trang/i })).toHaveAttribute("href", "/events");
    expect(screen.queryByText("Sự kiện 1")).not.toBeInTheDocument();
  });

  it("loc theo tu khoa va trang thai mo ban, cho phep xoa bo loc khi rong", () => {
    render(
      <EventListView
        events={[
          ev({ id: "1", title: "Concert Ha Noi", venue: "My Dinh", state: "ON_SALE" }),
          ev({ id: "2", title: "Tech Summit", venue: "Quan 1", state: "SCHEDULED" }),
          ev({ id: "3", title: "Acoustic Night", venue: "Da Lat", state: "SOLD_OUT" }),
        ]}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Sắp mở bán" }));
    expect(screen.getByText("Tech Summit")).toBeInTheDocument();
    expect(screen.queryByText("Concert Ha Noi")).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Tất cả" }));
    const search = screen.getByRole("searchbox", { name: "Tìm kiếm sự kiện" });
    fireEvent.change(search, { target: { value: "khong-ton-tai" } });

    expect(screen.getByText(/Không tìm thấy sự kiện phù hợp/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Xoá bộ lọc" }));
    expect(screen.getByText("Concert Ha Noi")).toBeInTheDocument();
    expect(screen.getByText("Acoustic Night")).toBeInTheDocument();
  });

  it("sap xep su kien va cap nhat bo dem ket qua", () => {
    render(
      <EventListView
        events={[
          ev({
            id: "1",
            slug: "z-show",
            title: "Zeta Live",
            startsAt: "2026-12-20T12:00:00Z",
            state: "ON_SALE",
          }),
          ev({
            id: "2",
            slug: "a-show",
            title: "Alpha Fest",
            startsAt: "2026-12-05T12:00:00Z",
            state: "SCHEDULED",
          }),
        ]}
      />,
    );

    const sortSelect = screen.getByRole("combobox", { name: "Sắp xếp sự kiện" });
    fireEvent.change(sortSelect, { target: { value: "soonest" } });
    const linksSoonest = screen.getAllByRole("link", { name: /Xem chi tiết/ });
    expect(linksSoonest.map((l) => l.getAttribute("href"))).toEqual([
      "/events/a-show",
      "/events/z-show",
    ]);

    fireEvent.change(sortSelect, { target: { value: "title-asc" } });
    const linksAlpha = screen.getAllByRole("link", { name: /Xem chi tiết/ });
    expect(linksAlpha.map((l) => l.getAttribute("href"))).toEqual([
      "/events/a-show",
      "/events/z-show",
    ]);
  });

  it("chuyen doi giua che do xem Luoi va Danh sach ma khong lam mat link su kien", () => {
    render(
      <EventListView
        events={[
          ev({ id: "1", slug: "show-1", title: "Show 1", state: "ON_SALE" }),
          ev({ id: "2", slug: "show-2", title: "Show 2", state: "SCHEDULED" }),
        ]}
      />,
    );

    const listBtn = screen.getByRole("button", { name: "Danh sách" });
    fireEvent.click(listBtn);
    expect(listBtn).toHaveAttribute("aria-pressed", "true");
    expect(document.querySelector('[data-layout="list"]')).toBeInTheDocument();

    const gridBtn = screen.getByRole("button", { name: "Lưới" });
    fireEvent.click(gridBtn);
    expect(gridBtn).toHaveAttribute("aria-pressed", "true");
    expect(document.querySelector('[data-layout="grid"]')).toBeInTheDocument();
  });
});
