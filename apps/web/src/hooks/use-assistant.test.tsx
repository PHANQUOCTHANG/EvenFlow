import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DEFAULT_FAQ_ITEMS } from "@/lib/assistant-client";
import { useAssistant } from "./use-assistant";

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

describe("useAssistant hook (EV-185 real API)", () => {
  const eventId = "ev-hook-test";

  beforeEach(() => {
    window.sessionStorage.clear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
    window.sessionStorage.clear();
  });

  it("khởi tạo state in-memory mặc định, không gọi API và không ghi sessionStorage", () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    const { result } = renderHook(() => useAssistant({ eventId }));

    expect(result.current.mode).toBe("NORMAL");
    expect(result.current.messages).toHaveLength(1);
    expect(result.current.messages[0].content).toContain("Trợ lý EventFlow");
    expect(result.current.quota).toEqual({ used: 0, max: 10, resetAt: 0 });
    expect(result.current.suggestions).toEqual([]);
    expect(result.current.isPending).toBe(false);
    expect(result.current.isStreaming).toBe(false);
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(window.sessionStorage.length).toBe(0);
  });

  it("askFaq thêm câu hỏi và câu trả lời FAQ ngay lập tức, không gọi API và không trừ quota", async () => {
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    const { result } = renderHook(() => useAssistant({ eventId }));

    const faq = DEFAULT_FAQ_ITEMS[0];
    await act(async () => {
      await result.current.askFaq(faq);
    });

    expect(result.current.messages).toHaveLength(3);
    expect(result.current.messages[1].content).toBe(faq.question);
    expect(result.current.messages[2].content).toBe(faq.answer);
    expect(result.current.messages[2].isFaq).toBe(true);
    expect(result.current.quota.used).toBe(0);
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it("sendMessage gọi POST 202 + SSE thật (chunk + answer), truyền queue_token và cập nhật quota từ server", async () => {
    const resetAt = Date.now() + 900_000;
    const fetchSpy = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "queued",
            job_id: "job-real-1",
            poll_url: "/v1/assistant/messages/job-real-1",
            stream_url: "/v1/assistant/messages/job-real-1/stream",
            quota: { used: 4, max: 10, reset_at: resetAt },
          }),
          { status: 202, headers: { "Content-Type": "application/json" } }
        )
      )
      .mockResolvedValueOnce(
        sseResponse([
          ": ping\n\n",
          'event: chunk\ndata: {"chunk":"Bạn được "}\n\n',
          'event: answer\ndata: {"job_id":"job-real-1","answer":"Bạn được mang nước suối.","source":"llm","mode":"NORMAL","latency_ms":42}\n\n',
        ])
      );

    const { result } = renderHook(() =>
      useAssistant({ eventId, queueToken: "qt-hook-1", enableStreaming: true })
    );

    await act(async () => {
      await result.current.sendMessage("Có mang nước uống không?");
    });

    expect(fetchSpy).toHaveBeenCalledTimes(2);
    expect(JSON.parse(String(fetchSpy.mock.calls[0][1]?.body))).toEqual({
      question: "Có mang nước uống không?",
      queue_token: "qt-hook-1",
    });
    expect(String(fetchSpy.mock.calls[1][0])).toContain("/v1/assistant/messages/job-real-1/stream");

    expect(result.current.quota).toEqual({ used: 4, max: 10, resetAt });
    expect(result.current.isPending).toBe(false);
    expect(result.current.isStreaming).toBe(false);
    const lastMsg = result.current.messages[result.current.messages.length - 1];
    expect(lastMsg.role).toBe("assistant");
    expect(lastMsg.status).toBe("complete");
    expect(lastMsg.content).toBe("Bạn được mang nước suối.");
    expect(lastMsg.source).toBe("llm");
    expect(window.sessionStorage.length).toBe(0);
  });

  it("xử lý SSE event: timeout và hiển thị câu trả lời dự phòng", async () => {
    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "queued",
            job_id: "job-timeout",
            poll_url: "/v1/assistant/messages/job-timeout",
            stream_url: "/v1/assistant/messages/job-timeout/stream",
            quota: { used: 1, max: 10, reset_at: 1000 },
          }),
          { status: 202 }
        )
      )
      .mockResolvedValueOnce(
        sseResponse([
          'event: timeout\ndata: {"job_id":"job-timeout","answer":"Hết thời gian chờ, vui lòng liên hệ CSKH.","source":"timeout"}\n\n',
        ])
      );

    const { result } = renderHook(() => useAssistant({ eventId, enableStreaming: true }));

    await act(async () => {
      await result.current.sendMessage("Câu hỏi chậm");
    });

    const lastMsg = result.current.messages[result.current.messages.length - 1];
    expect(lastMsg.status).toBe("complete");
    expect(lastMsg.source).toBe("timeout");
    expect(lastMsg.content).toContain("CSKH");
    expect(result.current.isPending).toBe(false);
    expect(result.current.isStreaming).toBe(false);
  });

  it("enableStreaming: false dùng polling thật GET /v1/assistant/messages/{job_id} và đồng bộ mode server", async () => {
    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "queued",
            job_id: "job-poll-1",
            poll_url: "/v1/assistant/messages/job-poll-1",
            stream_url: "/v1/assistant/messages/job-poll-1/stream",
            quota: { used: 2, max: 10, reset_at: 2000 },
          }),
          { status: 202 }
        )
      )
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "done",
            job_id: "job-poll-1",
            answer: "Hệ thống đang ưu tiên FAQ.",
            source: "faq",
            mode: "FAQ_ONLY",
            latency_ms: 15,
          }),
          { status: 200 }
        )
      );

    const { result } = renderHook(() => useAssistant({ eventId, enableStreaming: false }));

    await act(async () => {
      await result.current.sendMessage("Hỏi quy chế đổi vé");
    });

    expect(result.current.mode).toBe("FAQ_ONLY");
    expect(result.current.quota.used).toBe(2);
    const lastMsg = result.current.messages[result.current.messages.length - 1];
    expect(lastMsg.status).toBe("complete");
    expect(lastMsg.isFaq).toBe(true);
    expect(lastMsg.content).toBe("Hệ thống đang ưu tiên FAQ.");
    expect(lastMsg.notice).toContain("câu hỏi thường gặp");
  });

  it("200 quota_exceeded đồng bộ quota=10/10 và lưu suggestions từ server", async () => {
    const resetAt = Date.now() + 500_000;
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          status: "quota_exceeded",
          answer: "Bạn đã hỏi 10 câu trong 15 phút. Vui lòng liên hệ CSKH.",
          suggestions: [{ intent: "hold", answer: "Giữ vé 10 phút." }],
          quota: { used: 10, max: 10, reset_at: resetAt },
        }),
        { status: 200 }
      )
    );

    const { result } = renderHook(() => useAssistant({ eventId }));

    await act(async () => {
      await result.current.sendMessage("Câu hỏi thứ 11");
    });

    expect(result.current.quota).toEqual({ used: 10, max: 10, resetAt });
    expect(result.current.suggestions).toEqual([{ intent: "hold", answer: "Giữ vé 10 phút." }]);
    const lastMsg = result.current.messages[result.current.messages.length - 1];
    expect(lastMsg.content).toContain("CSKH");
  });

  it("200 unavailable đồng bộ mode sang OFF", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          status: "unavailable",
          answer: "Trợ lý tạm ngưng. Liên hệ CSKH.",
          mode: "OFF",
        }),
        { status: 200 }
      )
    );

    const { result } = renderHook(() => useAssistant({ eventId }));

    await act(async () => {
      await result.current.sendMessage("Xin chào");
    });

    expect(result.current.mode).toBe("OFF");
    const lastMsg = result.current.messages[result.current.messages.length - 1];
    expect(lastMsg.content).toContain("CSKH");
  });

  it("SSE rơi về polling lỗi thì hiện thông báo thân thiện và đặt error", async () => {
    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "queued",
            job_id: "job-err",
            poll_url: "/v1/assistant/messages/job-err",
            stream_url: "/v1/assistant/messages/job-err/stream",
            quota: { used: 1, max: 10, reset_at: 1000 },
          }),
          { status: 202 }
        )
      )
      .mockResolvedValueOnce(new Response(null, { status: 400 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ status: 404 }), { status: 404 }));

    const { result } = renderHook(() => useAssistant({ eventId, enableStreaming: true }));

    await act(async () => {
      await result.current.sendMessage("Câu hỏi lỗi");
    });

    expect(result.current.error).toBe("Lỗi kết nối");
    expect(result.current.isPending).toBe(false);
    expect(result.current.isStreaming).toBe(false);
    const lastMsg = result.current.messages[result.current.messages.length - 1];
    expect(lastMsg.status).toBe("error");
    expect(lastMsg.content).toContain("1900 6868");
  });

  it("chuyển nấc suy biến bằng setMode chèn system message và clearHistory/resetQuota hoạt động", () => {
    const { result } = renderHook(() => useAssistant({ eventId }));

    act(() => {
      result.current.setMode("SAVING");
    });

    expect(result.current.mode).toBe("SAVING");
    expect(result.current.messages[result.current.messages.length - 1].role).toBe("system");

    act(() => {
      result.current.clearHistory();
      result.current.resetQuota();
    });

    expect(result.current.messages).toHaveLength(1);
    expect(result.current.quota).toEqual({ used: 0, max: 10, resetAt: 0 });
    expect(result.current.suggestions).toEqual([]);
  });

  it("huỷ request đang bay khi unmount mà không gây lỗi state", async () => {
    let capturedSignal: AbortSignal | undefined;
    vi.spyOn(globalThis, "fetch").mockImplementationOnce(async (_url, init) => {
      capturedSignal = init?.signal ?? undefined;
      return new Promise<Response>(() => {
        // Giữ pending cho tới khi unmount abort
      });
    });

    const { result, unmount } = renderHook(() => useAssistant({ eventId }));

    act(() => {
      void result.current.sendMessage("Câu hỏi đang gửi");
    });

    unmount();
    expect(capturedSignal?.aborted).toBe(true);
  });
});
