import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import * as opsService from "@/lib/ops-service";

import { OpsEventsClient } from "./events-client";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("OpsEventsClient", () => {
  it("hien thi loi khi tai that bai va cho phep thu lai", async () => {
    const spy = vi
      .spyOn(opsService, "listOpsEvents")
      .mockRejectedValueOnce(new Error("network"))
      .mockResolvedValueOnce([]);

    render(<OpsEventsClient />);

    expect(screen.getByText("Đang tải danh sách sự kiện")).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent("Không tải được danh sách sự kiện");
    });

    fireEvent.click(screen.getByRole("button", { name: "Thử lại" }));

    await waitFor(() => {
      expect(screen.getByText("Chưa có sự kiện nào đang hoặc sắp mở bán")).toBeInTheDocument();
    });
    expect(spy).toHaveBeenCalledTimes(2);
  });

  it("loc theo tu khoa, trang thai va xoa bo loc", async () => {
    vi.spyOn(opsService, "listOpsEvents").mockResolvedValue([
      { eventId: "evt-1", eventTitle: "Rock Fest Live", saleState: "ON_SALE" },
      { eventId: "evt-2", eventTitle: "Indie Night", saleState: "SCHEDULED" },
    ]);

    render(<OpsEventsClient />);

    await waitFor(() => {
      expect(screen.getByText("Rock Fest Live")).toBeInTheDocument();
    });

    expect(screen.getByRole("link", { name: /Rock Fest Live/i })).toHaveAttribute(
      "href",
      "/ops/events/evt-1",
    );

    fireEvent.click(screen.getByRole("button", { name: "Đang mở bán" }));
    expect(screen.getByText("Rock Fest Live")).toBeInTheDocument();
    expect(screen.queryByText("Indie Night")).not.toBeInTheDocument();

    const search = screen.getByRole("searchbox", { name: "Tìm sự kiện trong war room" });
    fireEvent.change(search, { target: { value: "khong-khop" } });
    expect(screen.getByText("Không tìm thấy sự kiện phù hợp.")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Xoá bộ lọc" }));
    expect(screen.getByText("Rock Fest Live")).toBeInTheDocument();
    expect(screen.getByText("Indie Night")).toBeInTheDocument();
  });
});
