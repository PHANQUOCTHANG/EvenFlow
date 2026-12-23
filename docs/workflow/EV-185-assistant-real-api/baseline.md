# [EV-185] — Baseline (Trạng thái trước khi thay đổi)

- Ngày chụp: 2026-12-23
- Base branch / commit: `develop` @ `70c312f`
- Branch mới: `feature/EV-185-assistant-real-api`
- Phân hệ / loại task (theo bảng 2.2 `09-Quy_trinh_vibe_coding.md`): Frontend (`apps/web`) + Playwright E2E spec (`tests/e2e/specs/assistant-chat.spec.ts`)
- Working tree trước khi sửa: Có file untracked `09-Quy_trinh_vibe_coding.md` (không thuộc scope, tuyệt đối không stage/commit)

## 1. Kết quả chạy test hiện tại

### 1.1 Suite liên quan trực tiếp (`apps/web`)
- Lệnh: `Set-Location apps\web; npm test -- --run src/lib/assistant-client.test.ts src/hooks/use-assistant.test.tsx src/components/assistant/chat-panel.test.tsx src/components/assistant/faq-chips.test.tsx src/components/assistant/streaming-message.test.tsx src/components/assistant/assistant-panel.test.tsx`
- Kết quả: **6 passed (6) test files, 216 passed (216) tests, 0 failed, 0 skipped** (Duration: `22.96s`).

### 1.2 Toàn bộ `apps/web`
- Lệnh: `Set-Location apps\web; npm test`
- Kết quả: **Test Files 224 passed (224), Tests 2831 passed (2831), 0 failed, 0 skipped** (Duration: `626.90s`).
- Lưu ý môi trường: Trong Windows sandbox có lỗi `EPERM: operation not permitted, open 'C:\Users\ADMIN\package.json'` khi Vitest thăm dò thư mục cha, khiến exit code là `1` dù toàn bộ 224/224 test file (2831/2831 test) đều PASS. Gate chính thức ở Pha 4 sẽ chạy qua `bash .github/scripts/gates.sh`.
- Nhận định: Test hiện có đều xanh. Mọi test fail sau này là lỗi hồi quy.

## 2. Test / Gate có thể bị ảnh hưởng

| File / Suite | Mục tiêu assert | Ràng buộc |
|---|---|---|
| `apps/web/src/lib/assistant-client.test.ts` | Client trợ lý | Cập nhật để kiểm thử API `202`, SSE thật, polling fallback, lỗi thân thiện |
| `apps/web/src/hooks/use-assistant.test.tsx` | Hook trợ lý | Cập nhật để kiểm thử quota/mode server, `queueToken`, abort cleanup |
| `apps/web/src/components/assistant/chat-panel.test.tsx` | UI drawer `ChatPanel` | Cập nhật mock fetch cho luồng gửi câu hỏi mở & thêm test server mode/quota |
| `apps/web/src/components/queue/waiting-room.test.tsx` | Tích hợp phòng chờ & mở `ChatPanel` | Không được làm gãy (chỉ mock 1 fetch queue status khi mở panel) |
| `apps/web/src/components/queue/waiting-room.edges.test.tsx` | Edge states phòng chờ | Không được làm gãy |
| `apps/web/src/components/assistant/assistant-panel.test.tsx` | Component `AssistantPanel` độc lập | Không được làm gãy (180 tests) |
| `apps/web/src/lib/sse.test.ts` | Parser & `connectSse` | Không được sửa hoặc làm gãy |
| `tests/e2e/specs/assistant-chat.spec.ts` | E2E drawer trợ lý | Cập nhật mock API `202` + SSE + `200 quota_exceeded`, bỏ `sessionStorage` |

## 3. Ngưỡng bắt buộc
- Web `apps/web`: **lines/functions/statements ≥ 70%, branches ≥ 60%** (`vitest.config.ts`)
- Gate chính thức: `bash .github/scripts/gates.sh` (C4.1–C4.5)
- Cấm thêm `.skip`/`.only`/`.todo`/`.fixme`/`.skipIf`/`.runIf` mới
