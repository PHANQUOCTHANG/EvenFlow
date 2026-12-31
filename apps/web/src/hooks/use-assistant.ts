"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import {
  type AssistantJobResult,
  type AssistantJobStreamHandle,
  type AssistantMessage,
  type AssistantQuota,
  type AssistantSuggestion,
  type DegradationMode,
  type FaqItem,
  CSKH_INFO,
  DEGRADATION_NOTICES,
  createInitialQuota,
  isDegradationMode,
  pollAssistantJobUntilDone,
  sendAssistantMessage,
  streamAssistantJob,
} from "@/lib/assistant-client";

export interface UseAssistantOptions {
  eventId: string;
  queueToken?: string | null;
  initialMode?: DegradationMode;
  enableStreaming?: boolean;
}

export interface UseAssistantReturn {
  messages: AssistantMessage[];
  mode: DegradationMode;
  quota: AssistantQuota;
  suggestions: AssistantSuggestion[];
  isPending: boolean;
  isStreaming: boolean;
  error: string | null;
  sendMessage: (question: string) => Promise<void>;
  askFaq: (faq: FaqItem) => Promise<void>;
  setMode: (mode: DegradationMode) => void;
  resetQuota: () => void;
  clearHistory: () => void;
}

const welcomeMessage = (mode: DegradationMode): AssistantMessage => ({
  id: "welcome-msg",
  role: "assistant",
  content:
    "Xin chào! Tôi là Trợ lý EventFlow. Tôi có thể giải đáp các quy chế phòng chờ, thời gian giữ vé 10:00 và hướng dẫn quy trình thanh toán.",
  createdAt: new Date().toISOString(),
  status: "complete",
  notice: DEGRADATION_NOTICES[mode] ?? undefined,
});

const FRIENDLY_ERROR_ANSWER =
  "Không thể kết nối tới dịch vụ trợ lý. Bạn vui lòng thử lại, tham khảo danh mục FAQ hoặc liên hệ CSKH (" +
  CSKH_INFO.hotline +
  ").";

function isAbortError(err: unknown): boolean {
  return (
    (err instanceof DOMException && err.name === "AbortError") ||
    (err instanceof Error && err.name === "AbortError")
  );
}

export function useAssistant({
  eventId,
  queueToken = null,
  initialMode = "NORMAL",
  enableStreaming = true,
}: UseAssistantOptions): UseAssistantReturn {
  const [mode, setModeState] = useState<DegradationMode>(initialMode);
  const [messages, setMessages] = useState<AssistantMessage[]>([welcomeMessage(initialMode)]);
  const [quota, setQuotaState] = useState<AssistantQuota>(() => createInitialQuota());
  const [suggestions, setSuggestions] = useState<AssistantSuggestion[]>([]);
  const [isPending, setIsPending] = useState(false);
  const [isStreaming, setIsStreaming] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const modeRef = useRef<DegradationMode>(initialMode);
  const activeStreamRef = useRef<AssistantJobStreamHandle | null>(null);
  const activeAbortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    modeRef.current = mode;
  }, [mode]);

  const cancelActiveJob = useCallback(() => {
    if (activeAbortRef.current) {
      activeAbortRef.current.abort();
      activeAbortRef.current = null;
    }
    if (activeStreamRef.current) {
      activeStreamRef.current.close();
      activeStreamRef.current = null;
    }
  }, []);

  // Reset in-memory quota & huỷ job đang chạy khi đổi sự kiện hoặc unmount
  useEffect(() => {
    setQuotaState(createInitialQuota());
    setSuggestions([]);
    setIsPending(false);
    setIsStreaming(false);
    setError(null);
    return () => {
      cancelActiveJob();
    };
  }, [eventId, cancelActiveJob]);

  // Đồng bộ khi initialMode thay đổi từ props (phục vụ demo / switch nấc Ops)
  useEffect(() => {
    setModeState(initialMode);
    modeRef.current = initialMode;
    setMessages([welcomeMessage(initialMode)]);
  }, [initialMode]);

  const syncServerMode = useCallback((serverMode?: DegradationMode) => {
    if (!serverMode || !isDegradationMode(serverMode)) return;
    modeRef.current = serverMode;
    setModeState(serverMode);
  }, []);

  const setMode = useCallback((newMode: DegradationMode) => {
    modeRef.current = newMode;
    setModeState(newMode);
    const notice = DEGRADATION_NOTICES[newMode];
    if (notice) {
      setMessages((prev) => [
        ...prev,
        {
          id: `sys-${Date.now()}`,
          role: "system",
          content: notice,
          createdAt: new Date().toISOString(),
          status: "complete",
        },
      ]);
    }
  }, []);

  const resetQuotaAction = useCallback(() => {
    setQuotaState(createInitialQuota());
    setSuggestions([]);
  }, []);

  const clearHistory = useCallback(() => {
    cancelActiveJob();
    setMessages([welcomeMessage(modeRef.current)]);
    setSuggestions([]);
    setIsPending(false);
    setIsStreaming(false);
    setError(null);
  }, [cancelActiveJob]);

  const askFaq = useCallback(async (faq: FaqItem) => {
    setError(null);
    const now = Date.now();
    const userMsg: AssistantMessage = {
      id: `user-${now}`,
      role: "user",
      content: faq.question,
      createdAt: new Date(now).toISOString(),
      status: "complete",
    };

    const assistantMsg: AssistantMessage = {
      id: `faq-${now}`,
      role: "assistant",
      content: faq.answer,
      createdAt: new Date(now).toISOString(),
      status: "complete",
      isFaq: true,
      faqId: faq.id,
    };

    setMessages((prev) => [...prev, userMsg, assistantMsg]);
  }, []);

  const sendMessage = useCallback(
    async (text: string) => {
      const trimmed = text.trim();
      if (!trimmed || isPending || isStreaming) return;

      cancelActiveJob();
      const controller = new AbortController();
      activeAbortRef.current = controller;

      setError(null);
      const userMsgId = `user-${Date.now()}`;
      const userMsg: AssistantMessage = {
        id: userMsgId,
        role: "user",
        content: trimmed,
        createdAt: new Date().toISOString(),
        status: "complete",
      };

      setMessages((prev) => [...prev, userMsg]);
      setIsPending(true);

      let assistantMsgId: string | null = null;

      try {
        const result = await sendAssistantMessage({
          eventId,
          question: trimmed,
          mode: modeRef.current,
          queueToken,
          signal: controller.signal,
        });

        if (controller.signal.aborted) return;

        if (result.quota) {
          setQuotaState(result.quota);
        }
        if (result.mode) {
          syncServerMode(result.mode);
        }
        if (result.suggestions) {
          setSuggestions(result.suggestions);
        }

        // 1. Trả lời ngay (FAQ, từ chối ngoài phạm vi, hết quota, suy biến OFF, hoặc lỗi thân thiện)
        if (result.immediateAnswer) {
          const isError = result.status === "error";
          const immediateMsg: AssistantMessage = {
            id: `assist-${Date.now()}`,
            role: "assistant",
            content: result.immediateAnswer,
            createdAt: new Date().toISOString(),
            status: isError ? "error" : "complete",
            isFaq: result.isFaq,
            notice: result.notice,
          };
          setMessages((prev) => [...prev, immediateMsg]);
          if (isError) {
            setError("Lỗi kết nối");
          }
          setIsPending(false);
          return;
        }

        // 2. Phản hồi bất đồng bộ (202 Accepted + job_id) qua SSE thật hoặc polling
        if (result.status === "queued" && result.jobId) {
          assistantMsgId = `assist-${Date.now()}`;
          const targetId = assistantMsgId;
          const initialAssistantMsg: AssistantMessage = {
            id: targetId,
            role: "assistant",
            content: "",
            createdAt: new Date().toISOString(),
            status: "pending",
            jobId: result.jobId,
          };
          setMessages((prev) => [...prev, initialAssistantMsg]);

          const applyJobResult = (jobResult: AssistantJobResult) => {
            if (controller.signal.aborted) return;
            if (jobResult.mode) {
              syncServerMode(jobResult.mode);
            }
            const notice =
              jobResult.mode && jobResult.mode !== "NORMAL"
                ? (DEGRADATION_NOTICES[jobResult.mode] ?? undefined)
                : undefined;

            setMessages((prev) =>
              prev.map((m) =>
                m.id === targetId
                  ? {
                      ...m,
                      content: jobResult.answer,
                      status: "complete",
                      isFaq: jobResult.source === "faq",
                      source: jobResult.source,
                      notice,
                    }
                  : m
              )
            );
            setIsStreaming(false);
            setIsPending(false);
          };

          if (enableStreaming) {
            setIsStreaming(true);
            const handle = streamAssistantJob(
              result.jobId,
              {
                onChunk: (chunk) => {
                  if (controller.signal.aborted) return;
                  setMessages((prev) =>
                    prev.map((m) =>
                      m.id === targetId
                        ? { ...m, content: m.content + chunk, status: "streaming" }
                        : m
                    )
                  );
                },
                onComplete: applyJobResult,
                onTimeout: applyJobResult,
                onError: () => {
                  if (controller.signal.aborted) return;
                  setMessages((prev) =>
                    prev.map((m) =>
                      m.id === targetId
                        ? { ...m, content: FRIENDLY_ERROR_ANSWER, status: "error" }
                        : m
                    )
                  );
                  setError("Lỗi kết nối");
                  setIsStreaming(false);
                  setIsPending(false);
                },
              },
              {
                streamUrl: result.streamUrl,
                pollUrl: result.pollUrl,
                signal: controller.signal,
              }
            );
            activeStreamRef.current = handle;
            await handle.done;
          } else {
            const jobResult = await pollAssistantJobUntilDone(result.jobId, {
              pollUrl: result.pollUrl,
              signal: controller.signal,
            });
            applyJobResult(jobResult);
          }
          return;
        }

        setIsPending(false);
      } catch (err) {
        if (controller.signal.aborted || isAbortError(err)) {
          setIsPending(false);
          setIsStreaming(false);
          return;
        }
        if (assistantMsgId) {
          const targetId = assistantMsgId;
          setMessages((prev) =>
            prev.map((m) =>
              m.id === targetId ? { ...m, content: FRIENDLY_ERROR_ANSWER, status: "error" } : m
            )
          );
        } else {
          setMessages((prev) => [
            ...prev,
            {
              id: `err-${Date.now()}`,
              role: "assistant",
              content: FRIENDLY_ERROR_ANSWER,
              createdAt: new Date().toISOString(),
              status: "error",
            },
          ]);
        }
        setError("Lỗi kết nối");
        setIsPending(false);
        setIsStreaming(false);
      } finally {
        if (activeAbortRef.current === controller) {
          activeAbortRef.current = null;
          activeStreamRef.current = null;
        }
      }
    },
    [eventId, queueToken, isPending, isStreaming, enableStreaming, cancelActiveJob, syncServerMode]
  );

  return {
    messages,
    mode,
    quota,
    suggestions,
    isPending,
    isStreaming,
    error,
    sendMessage,
    askFaq,
    setMode,
    resetQuota: resetQuotaAction,
    clearHistory,
  };
}
