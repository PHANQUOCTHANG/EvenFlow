# [EV-185] — Kế hoạch thực thi (Plan)

## 1. Thứ tự thực hiện

| Bước | Tầng / Phân hệ | Nội dung | Ràng buộc |
|---|---|---|---|
| 1 | Git & Baseline | Tạo nhánh `feature/EV-185-assistant-real-api` từ `develop` @ `70c312f`, chạy `npm test` baseline, ghi `baseline.md`. | Không sửa code sản phẩm trước khi đo baseline. |
| 2 | Spec & Plan | Tạo `spec.md` và `plan.md` trong `docs/workflow/EV-185-assistant-real-api/`. | Khóa hợp đồng backend & danh sách file cấm sửa. |
| 3 | Web Client (`lib/`) | Refactor `assistant-client.ts` dùng `apiFetch` + `connectSse` + polling fallback; xoá toàn bộ `sessionStorage` quota và fake stream. Viết lại `assistant-client.test.ts`. | Không gửi `X-Identity-Id`; validate `stream_url`/`poll_url`. |
| 4 | Web Hook (`hooks/`) | Refactor `use-assistant.ts` quản lý quota/mode từ server (in-memory), truyền `queueToken`, hỗ trợ SSE + polling fallback + abort cleanup. Cập nhật `use-assistant.test.tsx`. | Không gọi HTTP khi mount. |
| 5 | Web UI (`components/`) | Truyền `queueToken` qua `ChatPanel` và `WaitingRoom`; clamp hiển thị quota `Math.max(0, max - used)`; cập nhật `chat-panel.test.tsx`. | Không làm gãy `waiting-room.test.tsx`. |
| 6 | E2E Spec | Cập nhật `tests/e2e/specs/assistant-chat.spec.ts` mock `POST 202`, `GET .../stream` SSE và `200 quota_exceeded`. | Không `sessionStorage`, không `waitForTimeout`, không `.skip/.only`. |
| 7 | Gates & Evidence | Chạy `bash .github/scripts/gates.sh` (C4.1–C4.5) + kiểm hygiene E2E, ghi `evidence.md` & `traceability.md`. | Báo nguyên văn log thật, không nới lỏng gate. |
| 8 | Review & Commit | Rà soát `git diff develop` theo 9 bất biến EventFlow, ghi `code-review.md`, commit tiếng Anh theo Conventional Commits. | Không push; không stage `09-Quy_trinh_vibe_coding.md`. |

## 2. Danh sách File thay đổi

### Thêm mới
- `docs/workflow/EV-185-assistant-real-api/baseline.md`
- `docs/workflow/EV-185-assistant-real-api/spec.md`
- `docs/workflow/EV-185-assistant-real-api/plan.md`
- `docs/workflow/EV-185-assistant-real-api/traceability.md`
- `docs/workflow/EV-185-assistant-real-api/evidence.md`
- `docs/workflow/EV-185-assistant-real-api/code-review.md`

### Được phép sửa
- `apps/web/src/lib/assistant-client.ts`
- `apps/web/src/lib/assistant-client.test.ts`
- `apps/web/src/hooks/use-assistant.ts`
- `apps/web/src/hooks/use-assistant.test.tsx`
- `apps/web/src/components/assistant/chat-panel.tsx`
- `apps/web/src/components/assistant/chat-panel.test.tsx`
- `apps/web/src/components/queue/waiting-room.tsx`
- `tests/e2e/specs/assistant-chat.spec.ts`

### TUYỆT ĐỐI CẤM SỬA
- `services/ai-worker/**`
- `services/gateway/**`
- `apps/web/vitest.config.ts`
- `.github/scripts/gates.sh`
- `apps/web/src/lib/sse.ts`
- `apps/web/src/lib/api-client.ts`
- `apps/web/src/components/queue/waiting-room.test.tsx`
- `apps/web/src/components/queue/waiting-room.edges.test.tsx`
- `docs/workflow/EV-185/**` (lịch sử)
- `09-Quy_trinh_vibe_coding.md` (untracked)

## 3. Contracts (HTTP / SSE / TypeScript)

### Backend HTTP (read-only từ `services/ai-worker/app/api/assistant.py`)
```text
POST /v1/events/{event_id}/assistant/messages
  Body: { "question": string, "queue_token": string }
  202:  { "status": "queued", "job_id": string, "poll_url": "/v1/assistant/messages/{job_id}",
          "stream_url": "/v1/assistant/messages/{job_id}/stream",
          "quota": { "used": number, "max": number, "reset_at": number } }
  200:  { "status": "quota_exceeded", "answer": string,
          "suggestions": [{ "intent": string, "answer": string }],
          "quota": { "used": number, "max": number, "reset_at": number } }
  200:  { "status": "unavailable", "answer": string, "mode": "OFF" }
  401/400/422/503: RFC 7807 application/problem+json

GET /v1/assistant/messages/{job_id}/stream  (Accept: text/event-stream)
  : ping
  event: answer  | data: { job_id, answer, source, mode, latency_ms }
  event: timeout | data: { job_id, answer, source: "timeout" }
  event: chunk/delta (optional forward-compatible)

GET /v1/assistant/messages/{job_id}
  202: { "status": "pending", "job_id": string }
  200: { "status": "done", "job_id": string, "answer": string, "source": string, "mode": string, "latency_ms": number }
  401/404: RFC 7807 application/problem+json
```

### TypeScript API (`apps/web/src/lib/assistant-client.ts`)
- Types: `AssistantAnswerSource`, `AssistantSuggestion`, `AssistantJobResult`, `SendQuestionParams`, `SendQuestionResult`, `StreamJobCallbacks`, `StreamJobOptions`, `AssistantJobStreamHandle`
- Functions: `createInitialQuota`, `isDegradationMode`, `sendAssistantMessage`, `pollAssistantJob`, `pollAssistantJobUntilDone`, `streamAssistantJob`
- Removed: `getStoredQuota`, `incrementStoredQuota`, `resetStoredQuota`, `streamJobResponse`

## 4. Kế hoạch kiểm chứng (Gate theo bảng 2.2)
- [ ] `bash .github/scripts/gates.sh` (C4.1–C4.5: lint, typecheck, test:coverage ≥70%/60%, build, no-skip check, no-prerender probe check, k8s dry-run/report, readiness bundle check)
- [ ] E2E hygiene grep (chặn `waitForTimeout`, `.skip`, `.only`, `.todo`, `.fixme`, `new Promise(...setTimeout...)`) trên `tests/e2e/specs/assistant-chat.spec.ts`
- [ ] Typecheck `tests/e2e` nếu có `node_modules`
