# [EV-185] — Nối trợ lý AI phía Web vào API thật (202 + SSE + quota & mode từ server) (Spec)

| Thuộc tính | Chi tiết |
|---|---|
| Jira | EV-185 (user request ghi `EV-EV-185`; mã backlog **EVF-115**) — 5 SP — Priority: **P1** |
| Tier | **Standard / High-concurrency UI** |
| Base Commit | `develop` @ `70c312f` |
| Branch | `feature/EV-185-assistant-real-api` |
| Business Rules | **BR-A1** (202 Accepted + `job_id`, SSE/polling, không đồng bộ Gemini), **BR-A2** (quota 10 câu / 15 phút từ server), **BR-A4** (từ chối ngoài phạm vi, cấm hứa giữ vé/bịa số), **BR-A7** (4 nấc suy biến `NORMAL` / `SAVING` / `FAQ_ONLY` / `OFF`) |
| Phụ thuộc | EV-171 (`services/ai-worker/app/api/assistant.py`), `services/gateway/internal/proxy/routes.go` |

> Hồ sơ lịch sử của UI drawer ban đầu nằm ở `docs/workflow/EV-185/` (không ghi đè). Thư mục này ghi lại phần nối API thật.

## 1. Bối cảnh & Hiện trạng

Backend `services/ai-worker/app/api/assistant.py` (EV-171) đã sẵn sàng qua gateway:
- `POST /v1/events/{event_id}/assistant/messages` trả `202 Accepted` (`status: "queued"`, `job_id`, `poll_url`, `stream_url`, `quota`) hoặc `200 OK` (`quota_exceeded` / `unavailable`).
- `GET /v1/assistant/messages/{job_id}/stream` trả SSE (`: ping`, `event: answer`, `event: timeout`).
- `GET /v1/assistant/messages/{job_id}` trả `202 pending` hoặc `200 done`.

Trong khi đó phía Web vẫn giả lập:
- `apps/web/src/lib/assistant-client.ts`: tự sinh `job_${Date.now()}_...`, giả lập stream bằng `setTimeout(25ms)`, và lưu/tăng quota trong `window.sessionStorage` (`ef:assistant:quota:${eventId}`).
- `apps/web/src/hooks/use-assistant.ts`: đọc/reset quota từ `sessionStorage`, gọi hàm stream giả, không truyền `queue_token`, không đồng bộ `quota` và `mode` từ phản hồi server, không có abort/cleanup khi unmount.
- `apps/web/src/components/assistant/chat-panel.tsx` & `waiting-room.tsx`: chưa truyền `queueToken` vào `useAssistant`.
- `tests/e2e/specs/assistant-chat.spec.ts`: đang seed `sessionStorage` thay vì mock API trợ lý thật.

## 2. Tiêu chí nghiệm thu (Acceptance Criteria)

- **AC-1 — Gửi câu hỏi qua API thật (`202 Accepted + job_id`)**:
  - `POST /v1/events/{event_id}/assistant/messages` đi qua `apiFetch` (tự gắn `Authorization: Bearer`, không gửi `X-Identity-Id` hay header ngoài CORS allowlist của gateway).
  - Body gửi `{ question, queue_token }`.
  - Xử lý `202 Accepted` (`job_id`, `poll_url`, `stream_url`, `quota`), tuyệt đối không tự sinh `job_${Date.now()}`.
- **AC-2 — SSE stream thật + polling fallback**:
  - Dùng `connectSse` từ `@/lib/sse` để đọc `stream_url`: xử lý `event: answer`, `event: timeout`, tùy chọn `event: chunk`/`event: delta`, và bỏ qua heartbeat `: ping`.
  - Không còn giả lập `setTimeout(25ms)`.
  - Nếu SSE kết thúc không có sự kiện terminal (`fatal`, `gave-up`, `ended`) thì tự fallback sang polling `GET {poll_url}` (`202 pending` → `200 done`).
  - Khi `enableStreaming: false`, dùng polling thật `pollAssistantJobUntilDone`.
- **AC-3 — Quota & mode lấy từ server**:
  - Xoá toàn bộ logic `sessionStorage` quota (`getStoredQuota`, `incrementStoredQuota`, `resetStoredQuota`, `ef:assistant:quota:*`).
  - Quota khởi tạo in-memory (`used: 0, max: MAX_ASSISTANT_QUOTA, resetAt: 0`) — **không** gọi thêm API khi mount vì backend chưa có endpoint GET status riêng và `waiting-room.test.tsx` chỉ mock 1 fetch.
  - Đồng bộ `quota` từ server ở cả phản hồi `202 queued` và `200 quota_exceeded`.
  - Đồng bộ `mode` từ phản hồi server ở `200 unavailable` (`OFF`), trường `mode` tuỳ chọn ở `202`, và `mode` trong SSE/poll result (`NORMAL` / `SAVING` / `FAQ_ONLY` / `OFF`).
- **AC-4 — Bảo toàn trải nghiệm BR-A2 / BR-A4 / BR-A7 (Negative & Edge Cases)**:
  - Bấm FAQ chip trả lời ngay tại chỗ (0 token, 0 HTTP call).
  - `checkOutOfScope` chặn trước các câu hỏi rõ ràng ngoài phạm vi BR-A4 (0 quota, 0 HTTP call).
  - Ở chế độ `SAVING` / `FAQ_ONLY` / `OFF`, giữ nguyên hành vi không gọi LLM và hiển thị notice thân thiện.
  - Mọi lỗi HTTP (`401`, `400`, `422`, `429`, `5xx`) hoặc lỗi mạng trả thông điệp tiếng Việt thân thiện + gợi ý FAQ/CSKH (`1900 6868`), tuyệt đối không lộ mã kỹ thuật `429`/`500`/`503` cho khách.
- **AC-5 — Vòng đời tài nguyên & an toàn**:
  - Hủy (abort/close) request POST, SSE stream và polling khi unmount, đổi `eventId`, hoặc gọi `clearHistory()`.
  - Kiểm tra `stream_url` / `poll_url` từ server phải bắt đầu bằng `/v1/assistant/` và không chứa `..` hay `//`.
  - Truyền `queueToken` từ `WaitingRoom` → `ChatPanel` → `useAssistant` → `POST`.
- **AC-6 — Chất lượng & E2E**:
  - Unit test bao phủ toàn bộ luồng mới (0 `.skip`/`.only`/`.todo`/`.fixme`).
  - `bash .github/scripts/gates.sh` (C4.1–C4.5) PASS.
  - `tests/e2e/specs/assistant-chat.spec.ts` cập nhật để mock API trợ lý thật (`202` + SSE + `quota_exceeded`), không còn seed `sessionStorage` quota, không dùng `waitForTimeout`.

## 3. Ranh giới (Scope)

- **In Scope**:
  - `apps/web/src/lib/assistant-client.ts` & `apps/web/src/lib/assistant-client.test.ts`
  - `apps/web/src/hooks/use-assistant.ts` & `apps/web/src/hooks/use-assistant.test.tsx`
  - `apps/web/src/components/assistant/chat-panel.tsx` & `apps/web/src/components/assistant/chat-panel.test.tsx`
  - `apps/web/src/components/queue/waiting-room.tsx` (chỉ truyền prop `queueToken={token}` cho `ChatPanel`)
  - `tests/e2e/specs/assistant-chat.spec.ts`
  - Hồ sơ `docs/workflow/EV-185-assistant-real-api/*`
- **Out of Scope**:
  - Không sửa `services/ai-worker/**` hay `services/gateway/**`.
  - Không thêm endpoint backend mới (vd GET `/assistant/status`).
  - Không sửa `apps/web/src/lib/sse.ts`, `apps/web/src/lib/api-client.ts`, `apps/web/vitest.config.ts`, `.github/scripts/gates.sh`.
  - Không sửa `09-Quy_trinh_vibe_coding.md` và không commit file này.
