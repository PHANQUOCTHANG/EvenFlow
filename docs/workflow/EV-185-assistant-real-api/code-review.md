# [EV-185] — Biên bản Code Review độc lập

- Reviewer: AI Senior Auditor
- Diff reviewed: `develop...HEAD` (working tree trên `feature/EV-185-assistant-real-api`)
- Trạng thái: **PASS**

## 1. Checklist Bất biến EventFlow

- [x] Zero oversell (`BR-O1`) không bị suy yếu (N/A — không chạm `ticketing` / `waitingroom` / Lua)
- [x] Không sửa DB ngoài transaction; không gọi 3rd-party sync trong HTTP/DB tx (Web gọi async `202` + SSE/polling)
- [x] Idempotency (`BR-O5`, `BR-O6`, `BR-O7`) đảm bảo (N/A — không đổi API ghi ticketing/payment)
- [x] Leader fencing (`BR-Q5.1`) giữ nguyên (N/A)
- [x] Trust boundary gateway & không lộ port / secret: đi qua `apiFetch` (`Authorization: Bearer`), **không** gửi `X-Identity-*` (đã xác minh bởi `real-api.contract.test.ts`), **không** gửi header ngoài CORS allowlist của gateway; kiểm `normalizeAssistantPath` chỉ chấp nhận `/v1/assistant/` không có `..` hoặc `//`.
- [x] Structured JSON log / không log PII thô: không thêm `console.log` chứa câu hỏi hay token.
- [x] AI guardrails (`BR-A1..A7`) & Web contracts:
  - Đã xoá toàn bộ `job_${Date.now()}`, `setTimeout(25ms)` fake stream, và `sessionStorage` quota (`getStoredQuota`/`incrementStoredQuota`/`resetStoredQuota`).
  - Dùng `apiFetch` + `connectSse` thật, fallback polling `GET /v1/assistant/messages/{job_id}`, đồng bộ `quota` và `mode` từ server.
  - Không thêm HTTP fetch khi mount (`waiting-room.test.tsx` vẫn xanh nguyên vẹn).
  - `/api/healthz`, `/api/readyz` vẫn dynamic (`C4.3` OK), `__eventflowWebReadiness__` còn nguyên (`C4.5` OK).
  - Không có mã lỗi thô (`429`/`500`/`503`) lộ ra UI khách hàng.
- [x] Không có `.skip`/`.only`/`.todo`/`.fixme` mới (`C4.2` OK); coverage toàn bộ `apps/web` đạt `96.1%` lines/stmts, `91.16%` branches, `92.76%` funcs.
- [x] Phạm vi file đúng 100% `plan.md`: không sửa `services/ai-worker/**`, `services/gateway/**`, `vitest.config.ts`, `gates.sh`, `sse.ts`, `api-client.ts`, `waiting-room.test.tsx`, `waiting-room.edges.test.tsx`, hay `09-Quy_trinh_vibe_coding.md`.

## 2. Findings

### BLOCKER
- **Đã phát hiện & đã sửa trong Pha 4**: `apps/web/src/lib/assistant-client.ts:480` chứa comment có literal `X-Identity-Id`, làm fail `src/real-api.contract.test.ts`. Đã đổi comment thành "gateway tự gắn danh tính từ token", sau đó `real-api.contract.test.ts` (9/9) và toàn bộ `gates.sh` đều PASS.

### MAJOR / MINOR
- **MINOR (ghi nhận, ngoài scope)**: `tests/e2e/node_modules` chưa được cài cục bộ nên chưa chạy trực tiếp Playwright spec trong môi trường này; đã kiểm hygiene sạch và chờ CI `e2e-web.yml` chạy khi mở PR.
- **MINOR (ghi nhận, ngoài scope)**: `services/ai-worker/app/api/assistant.py` chưa có endpoint `GET /v1/events/{event_id}/assistant/status` để nạp quota/mode trước khi khách gửi câu hỏi đầu tiên. Hiện UI khởi tạo in-memory (`used: 0, max: 10`) và đồng bộ ngay từ câu trả lời đầu tiên của server (`202` / `200 quota_exceeded` / `200 unavailable` / SSE `mode`).
- **MINOR (ghi nhận, ngoài scope)**: `tests/selenium/tests/test_assistant.py` đang đánh dấu `@pytest.mark.stubbed` và seed `sessionStorage` theo bản cũ; không thuộc phạm vi `plan.md` nên chưa chỉnh sửa.
