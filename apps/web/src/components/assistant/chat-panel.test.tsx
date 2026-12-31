import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { afterEach, describe, it, expect, vi } from "vitest";
import { ChatPanel } from "./chat-panel";
import { DEFAULT_FAQ_ITEMS } from "@/lib/assistant-client";

function sseResponse(frames: string[], status = 200): Response {
  const encoder = new TextEncoder();
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const frame of frames) {
        controller.enqueue(encoder.encode(frame));
      }
      controller.close();
    },
  });
  return new Response(stream, {
    status,
    headers: { "Content-Type": "text/event-stream" },
  });
}

describe("ChatPanel component (EV-185, AC-1..AC-6)", () => {
  const eventId = "ev-chat-panel-test";

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("render welcome state, nhãn 'AI hỗ trợ' và tiêu đề khi mở", () => {
    const handleClose = vi.fn();
    render(
      <ChatPanel
        eventId={eventId}
        eventTitle="Live Concert Anh Trai"
        isOpen={true}
        onClose={handleClose}
      />
    );

    expect(screen.getByRole("heading", { name: "Trợ lý EventFlow" })).toBeDefined();
    expect(screen.getAllByText("AI hỗ trợ").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText("Live Concert Anh Trai")).toBeDefined();
    expect(screen.getByRole("region", { name: "Bảng điều khiển trợ lý AI" })).toBeDefined();
    expect(screen.getByText(/Xin chào! Tôi là Trợ lý EventFlow/)).toBeDefined();
  });

  it("không render gì khi isOpen là false", () => {
    const handleClose = vi.fn();
    render(<ChatPanel eventId={eventId} isOpen={false} onClose={handleClose} />);

    expect(screen.queryByText("Trợ lý EventFlow")).toBeNull();
  });

  it("gọi onClose khi bấm nút đóng hoặc bấm phím Escape", () => {
    const handleClose = vi.fn();
    render(<ChatPanel eventId={eventId} isOpen={true} onClose={handleClose} />);

    const closeBtn = screen.getByRole("button", { name: "Đóng bảng trợ lý" });
    fireEvent.click(closeBtn);
    expect(handleClose).toHaveBeenCalledTimes(1);

    fireEvent.keyDown(window, { key: "Escape" });
    expect(handleClose).toHaveBeenCalledTimes(2);
  });

  it("ở chế độ FAQ_ONLY: hiển thị thông báo rõ ràng, không báo lỗi kỹ thuật và vô hiệu hóa ô input", () => {
    const handleClose = vi.fn();
    render(
      <ChatPanel
        eventId={eventId}
        isOpen={true}
        onClose={handleClose}
        initialMode="FAQ_ONLY"
      />
    );

    expect(
      screen.getAllByText(
        /Trợ lý đang ở chế độ câu hỏi thường gặp. Nếu cần thêm hỗ trợ, vui lòng liên hệ CSKH./
      ).length
    ).toBeGreaterThanOrEqual(1);

    expect(screen.queryByText(/429/)).toBeNull();
    expect(screen.queryByText(/500/)).toBeNull();

    const input = screen.getByPlaceholderText(/Đang ở chế độ FAQ/);
    expect(input).toBeDisabled();
  });

  it("ở chế độ OFF: ẩn trợ lý hoàn toàn và hiển thị thông tin kênh CSKH", () => {
    const handleClose = vi.fn();
    render(
      <ChatPanel eventId={eventId} isOpen={true} onClose={handleClose} initialMode="OFF" />
    );

    expect(screen.getByText("Trợ lý AI đang tạm ngưng")).toBeDefined();
    expect(screen.getByText(/1900 6868/)).toBeDefined();
    expect(screen.getByText(/support@evenflow.vn/)).toBeDefined();
    expect(screen.queryByLabelText("Nội dung câu hỏi")).toBeNull();
  });

  it("ở chế độ SAVING: vô hiệu hóa ô input tự do, cho phép chọn FAQ chips", () => {
    const handleClose = vi.fn();
    render(
      <ChatPanel eventId={eventId} isOpen={true} onClose={handleClose} initialMode="SAVING" />
    );

    expect(
      screen.getAllByText(/Trợ lý đang ưu tiên các câu hỏi thường gặp/).length
    ).toBeGreaterThanOrEqual(1);
    const input = screen.getByPlaceholderText(/Đang ở chế độ FAQ/);
    expect(input).toBeDisabled();

    const faqChip = screen.getByText(DEFAULT_FAQ_ITEMS[0].question);
    expect(faqChip).toBeDefined();
  });

  it("click FAQ chip sẽ đẩy câu hỏi và câu trả lời vào luồng chat", async () => {
    const handleClose = vi.fn();
    render(<ChatPanel eventId={eventId} isOpen={true} onClose={handleClose} />);

    const firstFaq = DEFAULT_FAQ_ITEMS[0];
    const chipBtn = screen.getByText(firstFaq.question);
    fireEvent.click(chipBtn);

    await waitFor(() => {
      expect(screen.getAllByText(firstFaq.question).length).toBeGreaterThanOrEqual(2);
      expect(screen.getByText(firstFaq.answer)).toBeDefined();
    });
  });

  it("gửi câu hỏi tự do qua API 202 + SSE, truyền queueToken và cập nhật quota từ server", async () => {
    const fetchSpy = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "queued",
            job_id: "job-panel-1",
            poll_url: "/v1/assistant/messages/job-panel-1",
            stream_url: "/v1/assistant/messages/job-panel-1/stream",
            quota: { used: 1, max: 10, reset_at: Date.now() + 900_000 },
          }),
          { status: 202, headers: { "Content-Type": "application/json" } }
        )
      )
      .mockResolvedValueOnce(
        sseResponse([
          'event: answer\ndata: {"job_id":"job-panel-1","answer":"Vé không hỗ trợ đổi tên sau khi phát hành.","source":"llm","mode":"NORMAL","latency_ms":30}\n\n',
        ])
      );

    render(
      <ChatPanel
        eventId={eventId}
        queueToken="qt-panel-1"
        isOpen={true}
        onClose={vi.fn()}
      />
    );

    const input = screen.getByPlaceholderText(/Đặt câu hỏi về sự kiện/);
    const submitBtn = screen.getByRole("button", { name: "Gửi" });

    fireEvent.change(input, { target: { value: "Tôi cần hỏi thông tin đổi vé" } });
    fireEvent.click(submitBtn);

    await waitFor(() => {
      expect(screen.getByText("Vé không hỗ trợ đổi tên sau khi phát hành.")).toBeDefined();
      expect(screen.getByText("Lượt: 9/10")).toBeDefined();
    });

    expect(JSON.parse(String(fetchSpy.mock.calls[0][1]?.body))).toEqual({
      question: "Tôi cần hỏi thông tin đổi vé",
      queue_token: "qt-panel-1",
    });
  });

  it("phản hồi 200 unavailable từ server tự chuyển panel sang màn OFF/CSKH", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          status: "unavailable",
          answer: "Trợ lý tạm ngưng.",
          mode: "OFF",
        }),
        { status: 200, headers: { "Content-Type": "application/json" } }
      )
    );

    render(<ChatPanel eventId={eventId} isOpen={true} onClose={vi.fn()} />);

    fireEvent.change(screen.getByPlaceholderText(/Đặt câu hỏi về sự kiện/), {
      target: { value: "Hỏi khi server tắt" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Gửi" }));

    await waitFor(() => {
      expect(screen.getByText("Trợ lý AI đang tạm ngưng")).toBeDefined();
      expect(screen.getByText(/1900 6868/)).toBeDefined();
      expect(screen.queryByLabelText("Nội dung câu hỏi")).toBeNull();
    });
  });

  it("phản hồi 200 quota_exceeded từ server khoá input và hiển thị Lượt: 0/10", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          status: "quota_exceeded",
          answer: "Bạn đã hỏi 10 câu trong 15 phút. Liên hệ CSKH.",
          suggestions: [],
          quota: { used: 10, max: 10, reset_at: Date.now() + 900_000 },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } }
      )
    );

    render(<ChatPanel eventId={eventId} isOpen={true} onClose={vi.fn()} />);

    fireEvent.change(screen.getByPlaceholderText(/Đặt câu hỏi về sự kiện/), {
      target: { value: "Câu hỏi vượt hạn mức" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Gửi" }));

    await waitFor(() => {
      expect(screen.getByText("Lượt: 0/10")).toBeDefined();
      expect(
        screen.getByText(/Bạn đã dùng hết 10 câu hỏi trong phiên 15 phút/)
      ).toBeDefined();
      expect(screen.getByPlaceholderText(/Đã dùng hết 10 lượt hỏi/)).toBeDisabled();
    });
  });

  it("SSE trả mode FAQ_ONLY tự chuyển panel sang banner Chỉ FAQ và khoá ô input", async () => {
    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "queued",
            job_id: "job-faq-mode",
            poll_url: "/v1/assistant/messages/job-faq-mode",
            stream_url: "/v1/assistant/messages/job-faq-mode/stream",
            quota: { used: 2, max: 10, reset_at: Date.now() + 900_000 },
          }),
          { status: 202 }
        )
      )
      .mockResolvedValueOnce(
        sseResponse([
          'event: answer\ndata: {"job_id":"job-faq-mode","answer":"Chuyển sang FAQ.","source":"degraded","mode":"FAQ_ONLY","latency_ms":10}\n\n',
        ])
      );

    render(<ChatPanel eventId={eventId} isOpen={true} onClose={vi.fn()} />);

    fireEvent.change(screen.getByPlaceholderText(/Đặt câu hỏi về sự kiện/), {
      target: { value: "Hỏi lúc tải cao" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Gửi" }));

    await waitFor(() => {
      expect(screen.getByText("Chỉ FAQ")).toBeDefined();
      expect(screen.getByRole("alert")).toBeDefined();
      expect(screen.getByPlaceholderText(/Đang ở chế độ FAQ/)).toBeDisabled();
    });
  });
});
