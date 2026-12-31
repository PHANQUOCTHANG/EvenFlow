/**
 * Assistant Client & FAQ Repository cho EventFlow Buyer Assistant (EV-185, EVF-115).
 * Nối trực tiếp vào API thật của `services/ai-worker/app/api/assistant.py` (EV-171) qua gateway:
 * - BR-A1: Không request nào chờ đồng bộ Gemini; POST trả 202 Accepted + job_id; kết quả qua SSE hoặc polling.
 * - BR-A2: Quota tối đa 10 câu / 15 phút mỗi khách do server quản lý nguyên tử trên Redis (không dùng sessionStorage).
 * - BR-A4: Giới hạn phạm vi nghiêm ngặt: không hứa giữ vé, không đoán lượt bịa số, không tiết lộ tồn kho thật.
 * - BR-A7: 4 nấc suy biến NORMAL / SAVING / FAQ_ONLY / OFF do server trả về.
 */

import { ApiError, apiFetch, readProblem, toApiError } from "@/lib/api-client";
import { connectSse, type SseMessage } from "@/lib/sse";

export type DegradationMode = "NORMAL" | "SAVING" | "FAQ_ONLY" | "OFF";

export type AssistantAnswerSource =
  | "faq"
  | "cache"
  | "singleflight"
  | "llm"
  | "guardrail"
  | "degraded"
  | "fallback"
  | "timeout";

export interface FaqItem {
  id: string;
  question: string;
  answer: string;
  category: "queue" | "hold" | "payment" | "policy";
}

export type MessageRole = "user" | "assistant" | "system";
export type MessageStatus = "sending" | "pending" | "streaming" | "complete" | "error";

export interface AssistantMessage {
  id: string;
  role: MessageRole;
  content: string;
  createdAt: string;
  status: MessageStatus;
  isFaq?: boolean;
  faqId?: string;
  jobId?: string;
  notice?: string;
  source?: AssistantAnswerSource;
}

export interface AssistantQuota {
  used: number;
  max: number;
  resetAt: number; // timestamp ms
}

export interface AssistantSuggestion {
  intent: string;
  answer: string;
}

export interface AssistantJobResult {
  jobId: string;
  answer: string;
  source: AssistantAnswerSource;
  mode?: DegradationMode;
  latencyMs?: number;
}

export const MAX_ASSISTANT_QUOTA = 10;
export const QUOTA_WINDOW_MS = 15 * 60 * 1000; // 15 phút

export const CSKH_INFO = {
  hotline: "1900 6868",
  email: "support@evenflow.vn",
  workingHours: "08:00 - 22:00 hàng ngày",
};

export const DEGRADATION_NOTICES: Record<DegradationMode, string | null> = {
  NORMAL: null,
  SAVING: "Trợ lý đang ưu tiên các câu hỏi thường gặp để phục vụ nhanh hơn.",
  FAQ_ONLY:
    "Trợ lý đang ở chế độ câu hỏi thường gặp. Nếu cần thêm hỗ trợ, vui lòng liên hệ CSKH.",
  OFF: "Trợ lý tạm thời không khả dụng. Vui lòng liên hệ CSKH.",
};

const DEFAULT_TIMEOUT_ANSWER =
  "Xin lỗi, trợ lý đang xử lý chậm hơn dự kiến. Bạn vui lòng tham khảo các câu hỏi thường gặp (FAQ) bên dưới hoặc liên hệ CSKH (" +
  CSKH_INFO.hotline +
  ").";

const DEFAULT_UNAVAILABLE_ANSWER =
  "Trợ lý tạm thời không khả dụng. Bạn vui lòng liên hệ CSKH (" +
  CSKH_INFO.hotline +
  ", " +
  CSKH_INFO.workingHours +
  ").";

const DEFAULT_QUOTA_EXCEEDED_ANSWER =
  "Bạn đã đạt hạn mức 10 câu hỏi trong vòng 15 phút. Vui lòng tham khảo danh mục câu hỏi thường gặp (FAQ) hoặc liên hệ kênh CSKH (" +
  CSKH_INFO.hotline +
  ") nếu cần hỗ trợ khẩn cấp.";

const DEFAULT_BUSY_ANSWER =
  "Trợ lý tạm thời bận. Bạn vui lòng tham khảo các câu hỏi thường gặp hoặc liên hệ CSKH (" +
  CSKH_INFO.hotline +
  ").";

const DEFAULT_SIGN_IN_ANSWER =
  "Bạn cần đăng nhập để gửi câu hỏi cho trợ lý. Trong lúc chờ, bạn vẫn có thể xem các câu hỏi thường gặp bên dưới.";

const DEFAULT_POLL_INTERVAL_MS = 1500;
const DEFAULT_MAX_POLL_ATTEMPTS = 8;
const DEFAULT_MAX_SSE_RETRIES = 2;

const VALID_MODES = new Set<string>(["NORMAL", "SAVING", "FAQ_ONLY", "OFF"]);
const VALID_SOURCES = new Set<string>([
  "faq",
  "cache",
  "singleflight",
  "llm",
  "guardrail",
  "degraded",
  "fallback",
  "timeout",
]);

export const DEFAULT_FAQ_ITEMS: FaqItem[] = [
  {
    id: "faq-hold-timer",
    question: "Thời gian giữ vé là bao lâu?",
    answer:
      "Sau khi chọn vé, bạn có 10:00 phút để hoàn tất thanh toán tính theo mốc expires_at của server. Hết thời gian này, vé sẽ được hoàn trả lại kho theo quy chế công bằng.",
    category: "hold",
  },
  {
    id: "faq-connection-loss",
    question: "Tôi có bị mất chỗ nếu rớt mạng không?",
    answer:
      "Không. Vị trí của bạn được lưu an toàn trên server. Bạn có tối đa 60 giây để kết nối lại mà không bị mất chỗ trong hàng đợi.",
    category: "queue",
  },
  {
    id: "faq-admitted",
    question: "Làm sao biết khi nào tới lượt mua vé?",
    answer:
      "Khi đến lượt (trạng thái ADMITTED), hệ thống sẽ tự động chuyển bạn vào màn hình chọn vé và giữ chỗ. Vui lòng giữ nguyên tab trình duyệt này.",
    category: "queue",
  },
  {
    id: "faq-payment-methods",
    question: "Có những phương thức thanh toán nào?",
    answer:
      "EventFlow hỗ trợ thanh toán qua VNPay, MoMo và Thẻ thanh toán quốc tế (Sandbox Mock). Mọi giao dịch đều được đính kèm Idempotency-Key để chống trùng lặp.",
    category: "payment",
  },
  {
    id: "faq-refund-policy",
    question: "Vé đã mua có được hoàn tiền không?",
    answer:
      "Chính sách hoàn vé tuân theo quy định riêng của từng Ban tổ chức sự kiện. Bạn vui lòng kiểm tra kỹ chi tiết trước khi xác nhận đơn hàng.",
    category: "policy",
  },
  {
    id: "faq-batch-admit",
    question: "Tại sao vị trí hàng đợi nhảy theo từng đợt?",
    answer:
      "Hệ thống điều phối tiếp nhận khách theo từng đợt (batch admit) để bảo vệ kho vé không bị nghẽn và đảm bảo 0 oversell, do đó số thứ tự sẽ giảm theo từng nhịp của máy chủ.",
    category: "queue",
  },
];

export function createInitialQuota(): AssistantQuota {
  return { used: 0, max: MAX_ASSISTANT_QUOTA, resetAt: 0 };
}

export function isDegradationMode(value: unknown): value is DegradationMode {
  return typeof value === "string" && VALID_MODES.has(value);
}

/**
 * Kiểm tra câu hỏi có thuộc phạm vi bị từ chối theo BR-A4 hay không.
 */
export function checkOutOfScope(query: string): string | null {
  const lower = query.toLowerCase().trim();

  // 1. Đòi giữ vé trước, can thiệp thứ tự hàng đợi
  if (
    lower.includes("giữ vé trước") ||
    lower.includes("chen hàng") ||
    lower.includes("ưu tiên") ||
    lower.includes("nhảy cóc") ||
    lower.includes("chỉnh rank")
  ) {
    return "Trợ lý không thể can thiệp thứ tự xếp hàng hoặc giữ trước vé. Vị trí của bạn được điều phối hoàn toàn tự động và minh bạch bởi máy chủ.";
  }

  // 2. Hỏi con số tồn kho chính xác
  if (
    lower.includes("còn bao nhiêu vé") ||
    lower.includes("tồn kho chính xác") ||
    lower.includes("số vé còn lại") ||
    lower.includes("chính xác bao nhiêu vé")
  ) {
    return "Để đảm bảo công bằng và chống đầu cơ, trợ lý không tiết lộ số lượng tồn kho chính xác. Tình trạng vé chỉ được thể hiện định tính (Còn vé / Sắp hết / Hết vé) trên trang sự kiện.";
  }

  // 3. Đoán trước kết quả / chắc chắn mua được không
  if (
    lower.includes("chắc chắn mua được không") ||
    lower.includes("tôi có mua được không") ||
    lower.includes("đoán xem")
  ) {
    return "Cơ hội mua vé phụ thuộc vào số lượng vé khả dụng tại thời điểm bạn tới lượt. Bạn vui lòng theo dõi chỉ số ước lượng ETA trên bảng vị trí chính thức.";
  }

  // 4. Lạc đề ngoài phạm vi bán vé / sự kiện
  if (
    lower.includes("thời tiết") ||
    lower.includes("nấu ăn") ||
    lower.includes("lập trình") ||
    lower.includes("chứng khoán")
  ) {
    return "Trợ lý EventFlow chỉ hỗ trợ thông tin về sự kiện, hướng dẫn quy trình phòng chờ và chính sách bán vé. Rất tiếc tôi không thể giải đáp các chủ đề khác.";
  }

  return null;
}

function isAbortError(err: unknown): boolean {
  return (
    (err instanceof DOMException && err.name === "AbortError") ||
    (err instanceof Error && err.name === "AbortError")
  );
}

function createAbortError(): Error {
  if (typeof DOMException !== "undefined") {
    return new DOMException("The operation was aborted.", "AbortError");
  }
  const err = new Error("The operation was aborted.");
  err.name = "AbortError";
  return err;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function stringOrDefault(value: unknown, fallback: string): string {
  return typeof value === "string" && value.trim().length > 0 ? value : fallback;
}

/** Chỉ cho phép đường dẫn tương đối thuộc `/v1/assistant/` để tránh SSRF/redirect từ URL lạ. */
function normalizeAssistantPath(raw: unknown, fallback: string): string {
  if (typeof raw !== "string") return fallback;
  const trimmed = raw.trim();
  if (!trimmed.startsWith("/v1/assistant/")) return fallback;
  if (trimmed.includes("//") || trimmed.includes("..")) return fallback;
  return trimmed;
}

function parseServerQuota(raw: unknown): AssistantQuota | undefined {
  if (!isRecord(raw)) return undefined;
  const used = raw.used;
  const max = raw.max;
  const resetAt = raw.reset_at ?? raw.resetAt;
  if (
    typeof used !== "number" ||
    !Number.isFinite(used) ||
    used < 0 ||
    typeof max !== "number" ||
    !Number.isFinite(max) ||
    max <= 0 ||
    typeof resetAt !== "number" ||
    !Number.isFinite(resetAt)
  ) {
    return undefined;
  }
  return { used, max, resetAt };
}

function parseSuggestions(raw: unknown): AssistantSuggestion[] {
  if (!Array.isArray(raw)) return [];
  const out: AssistantSuggestion[] = [];
  for (const item of raw) {
    if (isRecord(item) && typeof item.intent === "string" && typeof item.answer === "string") {
      out.push({ intent: item.intent, answer: item.answer });
    }
  }
  return out;
}

function parseAnswerSource(
  raw: unknown,
  fallback: AssistantAnswerSource = "llm"
): AssistantAnswerSource {
  return typeof raw === "string" && VALID_SOURCES.has(raw)
    ? (raw as AssistantAnswerSource)
    : fallback;
}

function parseJobResult(raw: unknown, fallbackJobId: string): AssistantJobResult | null {
  if (!isRecord(raw)) return null;
  if (typeof raw.answer !== "string") return null;
  const jobId = typeof raw.job_id === "string" && raw.job_id.trim() ? raw.job_id : fallbackJobId;
  const mode = isDegradationMode(raw.mode) ? raw.mode : undefined;
  const latencyMs =
    typeof raw.latency_ms === "number" && Number.isFinite(raw.latency_ms)
      ? raw.latency_ms
      : undefined;
  return {
    jobId,
    answer: raw.answer,
    source: parseAnswerSource(raw.source, "llm"),
    mode,
    latencyMs,
  };
}

function safeJsonParse(raw: string): unknown {
  try {
    return JSON.parse(raw);
  } catch {
    return null;
  }
}

function abortableSleep(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(createAbortError());
      return;
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener("abort", onAbort);
      resolve();
    }, ms);
    const onAbort = () => {
      clearTimeout(timer);
      reject(createAbortError());
    };
    signal?.addEventListener("abort", onAbort, { once: true });
  });
}

function defaultPollUrl(jobId: string): string {
  return `/v1/assistant/messages/${encodeURIComponent(jobId)}`;
}

function defaultStreamUrl(jobId: string): string {
  return `/v1/assistant/messages/${encodeURIComponent(jobId)}/stream`;
}

export interface SendQuestionParams {
  eventId: string;
  question: string;
  mode?: DegradationMode;
  queueToken?: string | null;
  faqId?: string;
  signal?: AbortSignal;
}

export interface SendQuestionResult {
  accepted: boolean;
  status: "queued" | "quota_exceeded" | "unavailable" | "faq" | "out_of_scope" | "error";
  jobId?: string;
  pollUrl?: string;
  streamUrl?: string;
  immediateAnswer?: string;
  isFaq?: boolean;
  outOfScopeRefusal?: boolean;
  rateLimited?: boolean;
  quota?: AssistantQuota;
  mode?: DegradationMode;
  suggestions?: AssistantSuggestion[];
  notice?: string;
}

export interface StreamJobCallbacks {
  onOpen?: () => void;
  onChunk?: (chunk: string) => void;
  onComplete: (result: AssistantJobResult) => void;
  onTimeout?: (result: AssistantJobResult) => void;
  onError?: (error: Error) => void;
}

export interface StreamJobOptions {
  streamUrl?: string;
  pollUrl?: string;
  maxSseRetries?: number;
  pollIntervalMs?: number;
  maxPollAttempts?: number;
  signal?: AbortSignal;
}

export interface AssistantJobStreamHandle {
  close(): void;
  done: Promise<void>;
}

/**
 * Xử lý gửi câu hỏi tới trợ lý:
 * - Trả lời ngay 0 token (không gọi HTTP) nếu là FAQ, bị từ chối BR-A4, hoặc đang ở chế độ suy biến.
 * - Gọi thật `POST /v1/events/{event_id}/assistant/messages` qua `apiFetch` (Bearer từ gateway).
 * - Nhận 202 Accepted (`job_id`, `poll_url`, `stream_url`, `quota`), hoặc 200 (`quota_exceeded` / `unavailable`).
 * - Mọi lỗi HTTP/mạng đều được chuyển thành câu trả lời thân thiện + CSKH (không lộ 429/500/503).
 */
export async function sendAssistantMessage(
  params: SendQuestionParams
): Promise<SendQuestionResult> {
  const { eventId, question, mode = "NORMAL", queueToken, faqId, signal } = params;

  // 1. Chế độ OFF: ẩn trợ lý hoàn toàn, không gọi backend
  if (mode === "OFF") {
    return {
      accepted: false,
      status: "unavailable",
      mode: "OFF",
      immediateAnswer: DEGRADATION_NOTICES.OFF ?? DEFAULT_UNAVAILABLE_ANSWER,
      notice: DEGRADATION_NOTICES.OFF ?? undefined,
    };
  }

  // 2. Bấm FAQ chip: trả ngay 0 token, không gọi HTTP (AC-2)
  if (faqId) {
    const faq = DEFAULT_FAQ_ITEMS.find((f) => f.id === faqId);
    if (faq) {
      return {
        accepted: true,
        status: "faq",
        immediateAnswer: faq.answer,
        isFaq: true,
      };
    }
  }

  // 3. Chế độ FAQ_ONLY: tuyệt đối không gọi LLM, chỉ trả FAQ hoặc hướng dẫn CSKH
  if (mode === "FAQ_ONLY") {
    const matched = DEFAULT_FAQ_ITEMS.find((f) =>
      question.toLowerCase().includes(f.question.toLowerCase().slice(0, 10))
    );
    return {
      accepted: true,
      status: "faq",
      mode: "FAQ_ONLY",
      isFaq: true,
      immediateAnswer:
        matched?.answer ??
        "Trợ lý đang ở chế độ câu hỏi thường gặp. Bạn vui lòng chọn các chủ đề gợi ý phía dưới hoặc liên hệ bộ phận CSKH để được hỗ trợ chi tiết.",
      notice: DEGRADATION_NOTICES.FAQ_ONLY ?? undefined,
    };
  }

  // 4. Chế độ SAVING: ưu tiên FAQ tại chỗ
  if (mode === "SAVING") {
    const matched = DEFAULT_FAQ_ITEMS.find((f) =>
      question.toLowerCase().includes(f.question.toLowerCase().slice(0, 10))
    );
    return {
      accepted: true,
      status: "faq",
      mode: "SAVING",
      isFaq: true,
      immediateAnswer:
        matched?.answer ??
        "Hệ thống đang chịu tải cao, trợ lý tạm thời ưu tiên giải đáp các câu hỏi thường gặp. Bạn vui lòng chọn một trong các câu hỏi gợi ý bên dưới.",
      notice: DEGRADATION_NOTICES.SAVING ?? undefined,
    };
  }

  // 5. Chặn sớm câu hỏi ngoài phạm vi (BR-A4): không tốn quota server
  const refusal = checkOutOfScope(question);
  if (refusal) {
    return {
      accepted: true,
      status: "out_of_scope",
      immediateAnswer: refusal,
      outOfScopeRefusal: true,
    };
  }

  // 6. Gọi API thật qua apiFetch (tự gắn Authorization: Bearer; gateway tự gắn danh tính từ token)
  try {
    const res = await apiFetch(`/v1/events/${encodeURIComponent(eventId)}/assistant/messages`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        question: question.trim(),
        queue_token: queueToken ?? "",
      }),
      signal,
    });

    if (res.status === 202 || res.status === 200) {
      let raw: unknown;
      try {
        raw = await res.json();
      } catch {
        return {
          accepted: false,
          status: "error",
          immediateAnswer: DEFAULT_BUSY_ANSWER,
          notice: "Không thể đọc phản hồi từ trợ lý lúc này.",
        };
      }

      if (!isRecord(raw)) {
        return {
          accepted: false,
          status: "error",
          immediateAnswer: DEFAULT_BUSY_ANSWER,
          notice: "Không thể đọc phản hồi từ trợ lý lúc này.",
        };
      }

      if (raw.status === "quota_exceeded") {
        return {
          accepted: false,
          status: "quota_exceeded",
          rateLimited: true,
          immediateAnswer: stringOrDefault(raw.answer, DEFAULT_QUOTA_EXCEEDED_ANSWER),
          quota: parseServerQuota(raw.quota),
          suggestions: parseSuggestions(raw.suggestions),
          notice: "Đã đạt hạn mức câu hỏi cho phiên làm việc này.",
        };
      }

      if (raw.status === "unavailable") {
        const serverMode: DegradationMode = isDegradationMode(raw.mode) ? raw.mode : "OFF";
        return {
          accepted: false,
          status: "unavailable",
          mode: serverMode,
          immediateAnswer: stringOrDefault(
            raw.answer,
            DEGRADATION_NOTICES[serverMode] ?? DEFAULT_UNAVAILABLE_ANSWER
          ),
          notice: DEGRADATION_NOTICES[serverMode] ?? undefined,
        };
      }

      if (typeof raw.job_id === "string" && raw.job_id.trim().length > 0) {
        const jobId = raw.job_id.trim();
        const serverMode = isDegradationMode(raw.mode) ? raw.mode : undefined;
        return {
          accepted: true,
          status: "queued",
          jobId,
          pollUrl: normalizeAssistantPath(raw.poll_url, defaultPollUrl(jobId)),
          streamUrl: normalizeAssistantPath(raw.stream_url, defaultStreamUrl(jobId)),
          quota: parseServerQuota(raw.quota),
          mode: serverMode,
        };
      }

      return {
        accepted: false,
        status: "error",
        immediateAnswer: DEFAULT_BUSY_ANSWER,
        notice: "Không thể kết nối tới trợ lý lúc này.",
      };
    }

    if (res.status === 401) {
      return {
        accepted: false,
        status: "error",
        immediateAnswer: DEFAULT_SIGN_IN_ANSWER,
        notice: "Vui lòng đăng nhập để sử dụng trợ lý.",
      };
    }

    if (res.status === 400 || res.status === 422) {
      const problem = await readProblem(res);
      return {
        accepted: false,
        status: "error",
        immediateAnswer:
          problem.detail ?? "Câu hỏi không hợp lệ (tối đa 500 ký tự). Vui lòng kiểm tra lại.",
      };
    }

    return {
      accepted: false,
      status: "error",
      immediateAnswer: DEFAULT_BUSY_ANSWER,
      notice: "Không thể kết nối tới trợ lý lúc này.",
    };
  } catch (err) {
    if (signal?.aborted || isAbortError(err)) {
      throw err;
    }
    if (err instanceof ApiError && err.code === "AUTH_REQUIRED") {
      return {
        accepted: false,
        status: "error",
        immediateAnswer: DEFAULT_SIGN_IN_ANSWER,
        notice: "Vui lòng đăng nhập để sử dụng trợ lý.",
      };
    }
    return {
      accepted: false,
      status: "error",
      immediateAnswer: DEFAULT_BUSY_ANSWER,
      notice: "Không thể kết nối tới trợ lý lúc này.",
    };
  }
}

/**
 * Polling một lần kết quả job qua `GET /v1/assistant/messages/{job_id}`.
 */
export async function pollAssistantJob(
  jobId: string,
  options: { pollUrl?: string; signal?: AbortSignal } = {}
): Promise<{ status: "pending"; jobId: string } | { status: "done"; result: AssistantJobResult }> {
  const path = normalizeAssistantPath(options.pollUrl, defaultPollUrl(jobId));
  const res = await apiFetch(path, {
    method: "GET",
    headers: { Accept: "application/json" },
    signal: options.signal,
  });

  if (res.status === 202) {
    return { status: "pending", jobId };
  }

  if (res.status === 200) {
    const raw: unknown = await res.json();
    const parsed = parseJobResult(raw, jobId);
    if (!parsed) {
      throw new ApiError("INVALID_RESPONSE", 200, {}, "Phan hoi ket qua tro ly khong hop le");
    }
    return { status: "done", result: parsed };
  }

  throw await toApiError(res);
}

/**
 * Poll lặp lại tới khi job xong hoặc đạt giới hạn `maxPollAttempts`.
 */
export async function pollAssistantJobUntilDone(
  jobId: string,
  options: {
    pollUrl?: string;
    pollIntervalMs?: number;
    maxPollAttempts?: number;
    signal?: AbortSignal;
  } = {}
): Promise<AssistantJobResult> {
  const pollIntervalMs = options.pollIntervalMs ?? DEFAULT_POLL_INTERVAL_MS;
  const maxPollAttempts = options.maxPollAttempts ?? DEFAULT_MAX_POLL_ATTEMPTS;

  for (let attempt = 0; attempt < maxPollAttempts; attempt++) {
    if (options.signal?.aborted) {
      throw createAbortError();
    }
    const polled = await pollAssistantJob(jobId, {
      pollUrl: options.pollUrl,
      signal: options.signal,
    });
    if (polled.status === "done") {
      return polled.result;
    }
    if (attempt < maxPollAttempts - 1) {
      await abortableSleep(pollIntervalMs, options.signal);
    }
  }

  return {
    jobId,
    answer: DEFAULT_TIMEOUT_ANSWER,
    source: "timeout",
  };
}

/**
 * Mở luồng SSE thật tới `stream_url` qua `connectSse`.
 * Nếu SSE lỗi (`fatal`/`gave-up`) hoặc đóng sớm mà chưa có `answer`/`timeout`, tự fallback sang polling.
 */
export function streamAssistantJob(
  jobId: string,
  callbacks: StreamJobCallbacks,
  options: StreamJobOptions = {}
): AssistantJobStreamHandle {
  const streamPath = normalizeAssistantPath(options.streamUrl, defaultStreamUrl(jobId));
  const pollPath = normalizeAssistantPath(options.pollUrl, defaultPollUrl(jobId));
  const controller = new AbortController();

  let closed = false;
  let settled = false;

  const onExternalAbort = () => {
    closed = true;
    controller.abort();
    conn.close();
  };

  if (options.signal) {
    if (options.signal.aborted) {
      closed = true;
      controller.abort();
      return {
        close() {
          closed = true;
        },
        done: Promise.resolve(),
      };
    }
    options.signal.addEventListener("abort", onExternalAbort, { once: true });
  }

  const finishTimeout = (result: AssistantJobResult) => {
    if (callbacks.onTimeout) callbacks.onTimeout(result);
    else callbacks.onComplete(result);
  };

  const handleMessage = (msg: SseMessage) => {
    if (settled || closed || controller.signal.aborted) return;

    if (msg.event === "chunk" || msg.event === "delta") {
      const parsed = safeJsonParse(msg.data);
      let text = "";
      if (isRecord(parsed)) {
        if (typeof parsed.chunk === "string") text = parsed.chunk;
        else if (typeof parsed.delta === "string") text = parsed.delta;
        else if (typeof parsed.text === "string") text = parsed.text;
      } else {
        text = msg.data;
      }
      if (text) {
        callbacks.onChunk?.(text);
      }
      return;
    }

    if (msg.event === "timeout") {
      settled = true;
      conn.close();
      const parsed = safeJsonParse(msg.data);
      const answer =
        isRecord(parsed) && typeof parsed.answer === "string" && parsed.answer.trim().length > 0
          ? parsed.answer
          : DEFAULT_TIMEOUT_ANSWER;
      const resultJobId =
        isRecord(parsed) && typeof parsed.job_id === "string" && parsed.job_id.trim().length > 0
          ? parsed.job_id
          : jobId;
      finishTimeout({
        jobId: resultJobId,
        answer,
        source: "timeout",
      });
      return;
    }

    if (msg.event === "answer" || msg.event === "message") {
      const parsed = parseJobResult(safeJsonParse(msg.data), jobId);
      if (parsed) {
        settled = true;
        conn.close();
        callbacks.onComplete(parsed);
      }
    }
  };

  const conn = connectSse({
    url: streamPath,
    maxRetries: options.maxSseRetries ?? DEFAULT_MAX_SSE_RETRIES,
    onOpen: callbacks.onOpen,
    onMessage: handleMessage,
  });

  const done = (async () => {
    try {
      await conn.done;
      if (settled || closed || controller.signal.aborted) return;

      const polled = await pollAssistantJobUntilDone(jobId, {
        pollUrl: pollPath,
        pollIntervalMs: options.pollIntervalMs,
        maxPollAttempts: options.maxPollAttempts,
        signal: controller.signal,
      });

      if (settled || closed || controller.signal.aborted) return;
      settled = true;
      if (polled.source === "timeout") {
        finishTimeout(polled);
      } else {
        callbacks.onComplete(polled);
      }
    } catch (err) {
      if (closed || controller.signal.aborted || isAbortError(err)) return;
      settled = true;
      if (callbacks.onError) {
        callbacks.onError(err instanceof Error ? err : new Error(String(err)));
      } else {
        finishTimeout({
          jobId,
          answer: DEFAULT_TIMEOUT_ANSWER,
          source: "timeout",
        });
      }
    } finally {
      options.signal?.removeEventListener("abort", onExternalAbort);
    }
  })();

  return {
    close() {
      closed = true;
      controller.abort();
      conn.close();
    },
    done,
  };
}
