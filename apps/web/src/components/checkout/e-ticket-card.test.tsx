import { render, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { ETicketCard, ticketShortCode } from "./e-ticket-card";

const BASE = {
  ticketId: "abcdef12-3456",
  qrPayload: "QR.SIGNED.1",
  status: "ISSUED",
  eventTitle: "AXEA Music Festival",
  venue: "SVĐ Quân Khu 7",
  tierName: "GA Standard",
  orderId: "ord-123",
};

/** QR duoc ve bat dong bo: doi xong de khong ro ri cap nhat state ra ngoai act(). */
async function renderCard(props: Partial<typeof BASE> = {}) {
  const view = render(<ETicketCard {...BASE} {...props} />);
  await waitFor(() => expect(view.container.querySelector('[data-qr-state="loading"]')).toBeNull());
  return view;
}

describe("ETicketCard", () => {
  it("ma ngan = 8 ky tu dau, viet hoa", () => {
    expect(ticketShortCode("abcdef12-3456")).toBe("ABCDEF12");
  });

  it("hien su kien, dia diem, hang ve, ma ve, ma don va QR tu payload that", async () => {
    const { container } = await renderCard();
    const card = screen.getByRole("article", { name: "Vé ABCDEF12" });

    expect(within(card).getByRole("heading", { level: 4, name: "AXEA Music Festival" })).toBeInTheDocument();
    expect(within(card).getByText("SVĐ Quân Khu 7")).toBeInTheDocument();
    expect(within(card).getByText("GA Standard")).toBeInTheDocument();
    expect(within(card).getByText("ABCDEF12")).toBeInTheDocument();
    expect(within(card).getByText("ord-123")).toBeInTheDocument();
    expect(within(card).getByText("Đã phát hành")).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "Mã QR vé ABCDEF12" })).toBeInTheDocument();
    expect(container.querySelector('[data-qr-payload="QR.SIGNED.1"]')).not.toBeNull();
  });

  it("khong bia du lieu: thieu ten su kien / dia diem thi an dong do", async () => {
    await renderCard({ eventTitle: "", venue: "" });
    expect(screen.queryByRole("heading", { level: 4 })).toBeNull();
    expect(screen.queryByText("SVĐ Quân Khu 7")).toBeNull();
  });

  it("trang thai khac ISSUED: hien dung trang thai server, khong ghi 'Đã phát hành'", async () => {
    await renderCard({ status: "CHECKED_IN" });
    expect(screen.getByText("CHECKED_IN")).toBeInTheDocument();
    expect(screen.queryByText("Đã phát hành")).toBeNull();
  });
});
