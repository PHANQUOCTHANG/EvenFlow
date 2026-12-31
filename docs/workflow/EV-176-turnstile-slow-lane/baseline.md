# EV-176 — Baseline (Trạng thái trước khi thay đổi)

- Ngày chụp: 2026-12-23
- Base branch / commit: `develop` @ `9618704`
- Branch: `feature/EV-176-turnstile-slow-lane`
- Phân hệ / loại task (theo bảng 2.2 `09-Quy_trinh_vibe_coding.md`): Go Hot-path / Concurrency (`services/waitingroom`) + Frontend (`apps/web`)
- Working tree: Có file untracked `09-Quy_trinh_vibe_coding.md` (không thuộc scope, không stage/commit)

## 1. Kết quả chạy test hiện tại

- **`services/antibot`** (`docker run ... golang:1.26-alpine sh -c "go test ./... -count=1"`):
  - Kết quả: **6/6 package PASS, 0 failed** (`cmd/server`, `internal/adapter/postgres`, `internal/adapter/redis`, `internal/port` không có file test).
  - Exit code: `0` (Duration: `2m32s`).
- **`services/waitingroom`** (`docker run ... golang:1.26-alpine sh -c "go test ./... -count=1"`):
  - Kết quả: **7/7 package PASS, 0 failed** (`cmd/controller`, `cmd/server`, `internal/adapter/redis` không có unit test file; integration test nằm dưới `test/`).
  - Exit code: `0` (Duration: `3m11s`).
- **`apps/web`** (`npm test`):
  - Kết quả: **221 passed (221) test files, 2813 passed (2813) tests, 0 failed, 0 skipped**.
  - Lưu ý môi trường: trong Windows sandbox có cảnh báo `EPERM` khi Vitest thăm dò `C:\Users\ADMIN\package.json` khiến process trả exit code 1 dù toàn bộ 221 test file đều PASS. Gate chính thức Pha 4 sẽ chạy qua `bash .github/scripts/gates.sh` sạch.

> Ghi chú toolchain: Máy dev không cài `go` trực tiếp trên PATH nên Go tests/vet/archlint chạy bằng container `golang:1.26-alpine` (giống EV-173). Image `golang:1.26-alpine` có `CGO_ENABLED=0` nên `-race` không chạy trực tiếp được trên Alpine.

## 2. Test / Gate có thể bị ảnh hưởng

| File / Suite | Mục tiêu assert | Ràng buộc |
|---|---|---|
| `services/waitingroom/internal/adapter/antibot/client_test.go` | Map payload, omit optional fields, fail-open | Giữ fail-open khi lỗi, bổ sung check `slowLane` |
| `services/waitingroom/internal/adapter/http/status_stream_test.go` | ETag 304, BotGuard allow/challenge/block/fail-open, SSE | Cập nhật `stubBotGuard` theo signature mới |
| `services/waitingroom/internal/adapter/http/handler_test.go` | OTP/device guard, signed queue token, SOLD_OUT | Không được làm gãy |
| `apps/web/src/components/queue/waiting-room.wp2.test.tsx` | 403 `otp-required`, `device-required`, `forbidden` chung | Giữ nguyên thông điệp 403 chung (`FORBIDDEN`) |
| `apps/web/src/components/queue/waiting-room.edges.test.tsx` | Generic 403 & lỗi mạng | Không được làm gãy |
| `apps/web/src/components/event/event-action-panel.test.tsx` | Nút, countdown, jitter, i18n `vi`/`en` | Không render thêm phần tử khi thiếu site key |
| `apps/web/src/lib/i18n/messages.test.ts` | Khóa `vi` === `en`, format dấu chấm | Mọi key mới phải khớp `/^[a-zA-Z0-9]+(\.[a-zA-Z0-9]+)+$/` |

## 3. Ngưỡng bắt buộc

- Go `internal/domain/` + `internal/app/` (`services/waitingroom`): **≥ 70%**
- Web `apps/web`: **lines/functions/statements ≥ 70%, branches ≥ 60%**
