import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  CSKH_INFO,
  DEFAULT_FAQ_ITEMS,
  MAX_ASSISTANT_QUOTA,
  checkOutOfScope,
  createInitialQuota,
  isDegradationMode,
  pollAssistantJob,
  pollAssistantJobUntilDone,
  sendAssistantMessage,
  streamAssistantJob,
} from "./assistant-client";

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

describe("assistant-client (EV-185 real API)", () => {
  const eventId = "ev-test-123";

  beforeEach(() => {
    window.sessionStorage.clear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
    window.sessionStorage.clear();
  });

  describe("1. Helpers & FAQ tức thì 0 token", () => {
    it("khởi tạo quota mặc định in-memory và không ghi sessionStorage", () => {
      const q = createInitialQuota();
      expect(q).toEqual({ used: 0, max: MAX_ASSISTANT_QUOTA, resetAt: 0 });
      expect(window.sessionStorage.length).toBe(0);
    });

    it("kiểm tra hợp lệ DegradationMode", () => {
      expect(isDegradationMode("NORMAL")).toBe(true);
      expect(isDegradationMode("SAVING")).toBe(true);
      expect(isDegradationMode("FAQ_ONLY")).toBe(true);
      expect(isDegradationMode("OFF")).toBe(true);
      expect(isDegradationMode("UNKNOWN")).toBe(false);
      expect(isDegradationMode(null)).toBe(false);
    });

    it("có đầy đủ các câu hỏi thường gặp trọng tâm theo nghiệp vụ", () => {
      expect(DEFAULT_FAQ_ITEMS.length).toBeGreaterThanOrEqual(5);
      const holdFaq = DEFAULT_FAQ_ITEMS.find((f) => f.id === "faq-hold-timer");
      expect(holdFaq?.answer).toContain("10:00");
      expect(holdFaq?.answer).toContain("expires_at");
    });

    it("click FAQ chip trả ngay tại chỗ và không gọi fetch", async () => {
      const fetchSpy = vi.spyOn(globalThis, "fetch");
      const res = await sendAssistantMessage({
        eventId,
        question: "Thời gian giữ vé là bao lâu?",
        mode: "NORMAL",
        faqId: "faq-hold-timer",
      });

      expect(res.accepted).toBe(true);
      expect(res.status).toBe("faq");
      expect(res.isFaq).toBe(true);
      expect(res.immediateAnswer).toContain("10:00 phút");
      expect(fetchSpy).not.toHaveBeenCalled();
      expect(window.sessionStorage.length).toBe(0);
    });
  });

  describe("2. Chặn sớm ngoài phạm vi (BR-A4) & nấc suy biến local", () => {
    it("từ chối yêu cầu giữ vé trước, tồn kho chính xác, đoán lượt và lạc đề", () => {
      expect(checkOutOfScope("Làm sao để giữ vé trước cho tôi?")).toContain(
        "không thể can thiệp thứ tự"
      );
      expect(checkOutOfScope("Kho còn chính xác bao nhiêu vé VIP?")).toContain(
        "không tiết lộ số lượng tồn kho chính xác"
      );
      expect(checkOutOfScope("Tôi có mua được không?")).toContain("ETA");
      expect(checkOutOfScope("Hôm nay thời tiết thế nào?")).toContain(
        "chỉ hỗ trợ thông tin về sự kiện"
      );
      expect(checkOutOfScope("Sự kiện có cho đổi vé không?")).toBeNull();
    });

    it("câu hỏi ngoài phạm vi không gọi HTTP và không đụng sessionStorage", async () => {
      const fetchSpy = vi.spyOn(globalThis, "fetch");
      const res = await sendAssistantMessage({
        eventId,
        question: "Giữ vé trước cho mình",
        mode: "NORMAL",
      });

      expect(res.accepted).toBe(true);
      expect(res.status).toBe("out_of_scope");
      expect(res.outOfScopeRefusal).toBe(true);
      expect(fetchSpy).not.toHaveBeenCalled();
      expect(window.sessionStorage.length).toBe(0);
    });

    it("OFF / FAQ_ONLY / SAVING xử lý thân thiện không gọi fetch và không lộ 429/500", async () => {
      const fetchSpy = vi.spyOn(globalThis, "fetch");

      const off = await sendAssistantMessage({ eventId, question: "Hi", mode: "OFF" });
      expect(off.accepted).toBe(false);
      expect(off.status).toBe("unavailable");
      expect(off.mode).toBe("OFF");
      expect(off.notice).toContain("CSKH");
      expect(CSKH_INFO.hotline).toBe("1900 6868");

      const faqOnly = await sendAssistantMessage({
        eventId,
        question: "Cho tôi hỏi giờ mở cửa",
        mode: "FAQ_ONLY",
      });
      expect(faqOnly.accepted).toBe(true);
      expect(faqOnly.status).toBe("faq");
      expect(faqOnly.isFaq).toBe(true);
      expect(faqOnly.immediateAnswer).not.toMatch(/429|500|503/);

      const saving = await sendAssistantMessage({
        eventId,
        question: "Thời gian giữ vé là bao lâu?",
        mode: "SAVING",
      });
      expect(saving.accepted).toBe(true);
      expect(saving.isFaq).toBe(true);
      expect(saving.notice).toContain("ưu tiên các câu hỏi thường gặp");
      expect(fetchSpy).not.toHaveBeenCalled();
    });
  });

  describe("3. Gửi câu hỏi tới API thật POST /v1/events/{id}/assistant/messages", () => {
    it("gửi question + queue_token, không gửi X-Identity-Id, nhận 202 + job_id + quota", async () => {
      const resetAt = Date.now() + 900_000;
      const fetchSpy = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "queued",
            job_id: "uuid-job-1",
            poll_url: "/v1/assistant/messages/uuid-job-1",
            stream_url: "/v1/assistant/messages/uuid-job-1/stream",
            quota: { used: 3, max: 10, reset_at: resetAt },
          }),
          { status: 202, headers: { "Content-Type": "application/json" } }
        )
      );

      const res = await sendAssistantMessage({
        eventId,
        question: "  Có mang nước vào không?  ",
        mode: "NORMAL",
        queueToken: "qt-abc",
      });

      expect(fetchSpy).toHaveBeenCalledTimes(1);
      const [url, init] = fetchSpy.mock.calls[0];
      expect(String(url)).toContain(`/v1/events/${eventId}/assistant/messages`);
      expect(init?.method).toBe("POST");
      const headers = new Headers(init?.headers);
      expect(headers.get("X-Identity-Id")).toBeNull();
      expect(JSON.parse(String(init?.body))).toEqual({
        question: "Có mang nước vào không?",
        queue_token: "qt-abc",
      });

      expect(res).toEqual({
        accepted: true,
        status: "queued",
        jobId: "uuid-job-1",
        pollUrl: "/v1/assistant/messages/uuid-job-1",
        streamUrl: "/v1/assistant/messages/uuid-job-1/stream",
        quota: { used: 3, max: 10, resetAt },
        mode: undefined,
      });
      expect(window.sessionStorage.length).toBe(0);
    });

    it("fallback URL an toàn nếu server trả stream_url/poll_url ngoài /v1/assistant/", async () => {
      vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "queued",
            job_id: "job-safe",
            poll_url: "https://evil.example/poll",
            stream_url: "/v1/assistant/../admin/mode",
            quota: { used: 1, max: 10, reset_at: 1000 },
          }),
          { status: 202, headers: { "Content-Type": "application/json" } }
        )
      );

      const res = await sendAssistantMessage({
        eventId,
        question: "Câu hỏi kiểm tra đường dẫn",
      });

      expect(res.pollUrl).toBe("/v1/assistant/messages/job-safe");
      expect(res.streamUrl).toBe("/v1/assistant/messages/job-safe/stream");
    });

    it("200 quota_exceeded trả suggestions, quota từ server và không ném lỗi", async () => {
      const resetAt = Date.now() + 600_000;
      vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "quota_exceeded",
            answer: "Bạn đã hỏi 10 câu trong 15 phút. Liên hệ CSKH.",
            suggestions: [{ intent: "hold", answer: "Giữ vé 10 phút." }],
            quota: { used: 10, max: 10, reset_at: resetAt },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      );

      const res = await sendAssistantMessage({ eventId, question: "Câu thứ 11" });
      expect(res.accepted).toBe(false);
      expect(res.status).toBe("quota_exceeded");
      expect(res.rateLimited).toBe(true);
      expect(res.quota).toEqual({ used: 10, max: 10, resetAt });
      expect(res.suggestions).toEqual([{ intent: "hold", answer: "Giữ vé 10 phút." }]);
      expect(res.immediateAnswer).toContain("CSKH");
    });

    it("200 unavailable trả mode OFF từ server", async () => {
      vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            status: "unavailable",
            answer: "Trợ lý tạm ngưng, vui lòng liên hệ CSKH.",
            mode: "OFF",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      );

      const res = await sendAssistantMessage({ eventId, question: "Xin chào" });
      expect(res.accepted).toBe(false);
      expect(res.status).toBe("unavailable");
      expect(res.mode).toBe("OFF");
      expect(res.immediateAnswer).toContain("CSKH");
    });

    it("ánh xạ lỗi 401, 422, 429, 503 và lỗi mạng thành thông điệp thân thiện không lộ mã lỗi", async () => {
      const fetchSpy = vi
        .spyOn(globalThis, "fetch")
        .mockResolvedValueOnce(
          new Response(JSON.stringify({ title: "Thieu danh tinh", status: 401 }), { status: 401 })
        )
        .mockResolvedValueOnce(
          new Response(
            JSON.stringify({ title: "Cau hoi khong hop le", status: 422, detail: "Tối đa 500 ký tự." }),
            { status: 422 }
          )
        )
        .mockResolvedValueOnce(new Response(JSON.stringify({ status: 429 }), { status: 429 }))
        .mockResolvedValueOnce(new Response(JSON.stringify({ status: 503 }), { status: 503 }))
        .mockRejectedValueOnce(new TypeError("offline"));

      const r401 = await sendAssistantMessage({ eventId, question: "Hỏi 1" });
      expect(r401.status).toBe("error");
      expect(r401.immediateAnswer).toContain("đăng nhập");

      const r422 = await sendAssistantMessage({ eventId, question: "Hỏi 2" });
      expect(r422.status).toBe("error");
      expect(r422.immediateAnswer).toBe("Tối đa 500 ký tự.");

      const r429 = await sendAssistantMessage({ eventId, question: "Hỏi 3" });
      expect(r429.status).toBe("error");
      expect(r429.immediateAnswer).toContain(CSKH_INFO.hotline);
      expect(r429.immediateAnswer).not.toContain("429");

      const r503 = await sendAssistantMessage({ eventId, question: "Hỏi 4" });
      expect(r503.status).toBe("error");
      expect(r503.immediateAnswer).toContain(CSKH_INFO.hotline);
      expect(r503.immediateAnswer).not.toContain("503");

      const rNet = await sendAssistantMessage({ eventId, question: "Hỏi 5" });
      expect(rNet.status).toBe("error");
      expect(rNet.immediateAnswer).toContain(CSKH_INFO.hotline);

      expect(fetchSpy).toHaveBeenCalledTimes(5);
    });

    it("ném lại AbortError khi signal bị huỷ", async () => {
      const ac = new AbortController();
      vi.spyOn(globalThis, "fetch").mockImplementationOnce(async () => {
        ac.abort();
        throw new DOMException("aborted", "AbortError");
      });

      await expect(
        sendAssistantMessage({ eventId, question: "Hỏi huỷ", signal: ac.signal })
      ).rejects.toMatchObject({ name: "AbortError" });
    });

    it("xử lý body JSON hỏng hoặc thiếu job_id ở 202 thành lỗi thân thiện", async () => {
      vi.spyOn(globalThis, "fetch")
        .mockResolvedValueOnce(new Response("not-json", { status: 202 }))
        .mockResolvedValueOnce(new Response(JSON.stringify(["bad"]), { status: 200 }))
        .mockResolvedValueOnce(new Response(JSON.stringify({ status: "unknown" }), { status: 200 }));

      for (let i = 0; i < 3; i++) {
        const res = await sendAssistantMessage({ eventId, question: `Hỏi ${i}` });
        expect(res.accepted).toBe(false);
        expect(res.status).toBe("error");
        expect(res.immediateAnswer).toContain(CSKH_INFO.hotline);
      }
    });
  });

  describe("4. SSE stream thật & Polling fallback", () => {
    it("streamAssistantJob nhận : ping, chunk, answer và đóng stream", async () => {
      vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
        sseResponse([
          ": ping\n\n",
          'event: chunk\ndata: {"chunk":"Chào "}\n\n',
          'event: delta\ndata: {"delta":"bạn!"}\n\n',
          'event: answer\ndata: {"job_id":"j1","answer":"Chào bạn!","source":"llm","mode":"NORMAL","latency_ms":55}\n\n',
        ])
      );

      const chunks: string[] = [];
      const onComplete = vi.fn();
      const onOpen = vi.fn();

      const handle = streamAssistantJob("j1", { onOpen, onChunk: (c) => chunks.push(c), onComplete });
      await handle.done;

      expect(onOpen).toHaveBeenCalledTimes(1);
      expect(chunks).toEqual(["Chào ", "bạn!"]);
      expect(onComplete).toHaveBeenCalledWith({
        jobId: "j1",
        answer: "Chào bạn!",
        source: "llm",
        mode: "NORMAL",
        latencyMs: 55,
      });
    });

    it("streamAssistantJob xử lý event: timeout", async () => {
      vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
        sseResponse([
          'event: timeout\ndata: {"job_id":"j2","answer":"Quá hạn, vui lòng liên hệ CSKH.","source":"timeout"}\n\n',
        ])
      );

      const onTimeout = vi.fn();
      const onComplete = vi.fn();
      const handle = streamAssistantJob("j2", { onComplete, onTimeout });
      await handle.done;

      expect(onComplete).not.toHaveBeenCalled();
      expect(onTimeout).toHaveBeenCalledWith({
        jobId: "j2",
        answer: "Quá hạn, vui lòng liên hệ CSKH.",
        source: "timeout",
      });
    });

    it("streamAssistantJob tự fallback sang polling khi SSE lỗi 404/fatal hoặc đóng sớm", async () => {
      const fetchSpy = vi
        .spyOn(globalThis, "fetch")
        .mockResolvedValueOnce(new Response(null, { status: 400 }))
        .mockResolvedValueOnce(
          new Response(JSON.stringify({ status: "pending", job_id: "j3" }), { status: 202 })
        )
        .mockResolvedValueOnce(
          new Response(
            JSON.stringify({
              status: "done",
              job_id: "j3",
              answer: "Kết quả từ polling",
              source: "cache",
              mode: "SAVING",
              latency_ms: 120,
            }),
            { status: 200 }
          )
        );

      const onComplete = vi.fn();
      const handle = streamAssistantJob(
        "j3",
        { onComplete },
        { pollIntervalMs: 1, maxPollAttempts: 3 }
      );
      await handle.done;

      expect(fetchSpy).toHaveBeenCalledTimes(3);
      expect(onComplete).toHaveBeenCalledWith({
        jobId: "j3",
        answer: "Kết quả từ polling",
        source: "cache",
        mode: "SAVING",
        latencyMs: 120,
      });
    });

    it("pollAssistantJob trả pending/done và ném ApiError khi 404", async () => {
      vi.spyOn(globalThis, "fetch")
        .mockResolvedValueOnce(
          new Response(JSON.stringify({ status: "pending", job_id: "j4" }), { status: 202 })
        )
        .mockResolvedValueOnce(
          new Response(
            JSON.stringify({
              status: "done",
              job_id: "j4",
              answer: "Đã xong",
              source: "faq",
              mode: "NORMAL",
            }),
            { status: 200 }
          )
        )
        .mockResolvedValueOnce(
          new Response(JSON.stringify({ title: "Not found", status: 404 }), { status: 404 })
        );

      await expect(pollAssistantJob("j4")).resolves.toEqual({ status: "pending", jobId: "j4" });
      await expect(pollAssistantJob("j4")).resolves.toEqual({
        status: "done",
        result: {
          jobId: "j4",
          answer: "Đã xong",
          source: "faq",
          mode: "NORMAL",
          latencyMs: undefined,
        },
      });
      await expect(pollAssistantJob("j4")).rejects.toMatchObject({ status: 404 });
    });

    it("pollAssistantJobUntilDone trả timeout khi hết số lần thử", async () => {
      vi.spyOn(globalThis, "fetch").mockResolvedValue(
        new Response(JSON.stringify({ status: "pending", job_id: "j5" }), { status: 202 })
      );

      const result = await pollAssistantJobUntilDone("j5", {
        pollIntervalMs: 1,
        maxPollAttempts: 2,
      });
      expect(result.source).toBe("timeout");
      expect(result.answer).toContain(CSKH_INFO.hotline);
    });

    it("streamAssistantJob gọi onError khi polling fallback thất bại", async () => {
      vi.spyOn(globalThis, "fetch")
        .mockResolvedValueOnce(new Response(null, { status: 400 }))
        .mockResolvedValueOnce(new Response(JSON.stringify({ status: 404 }), { status: 404 }));

      const onError = vi.fn();
      const handle = streamAssistantJob("j6", { onComplete: vi.fn(), onError });
      await handle.done;
      expect(onError).toHaveBeenCalledTimes(1);
    });

    it("streamAssistantJob đóng sạch khi caller abort bằng signal", async () => {
      const ac = new AbortController();
      ac.abort();
      const fetchSpy = vi.spyOn(globalThis, "fetch");

      const handle = streamAssistantJob("j7", { onComplete: vi.fn() }, { signal: ac.signal });
      await handle.done;
      expect(fetchSpy).not.toHaveBeenCalled();
    });
  });
});
