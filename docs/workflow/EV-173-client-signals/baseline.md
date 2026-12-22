# EV-173 — Baseline (Trạng thái trước khi thay đổi)

- Ngày chụp: 2026-12-22
- Base branch / commit: `develop` @ `b986447` (`Merge pull request #139 from PHANQUOCTHANG/feature/EV-128-event-idempotency-key`)
- Nhánh mới: `feature/EV-173-client-signals`
- Phân hệ / loại task (theo bảng 2.2): Frontend (`apps/web`) + Go service thường (`services/ticketing` optional `BotGuard` + `internal/adapter/antibot`) + E2E spec (`tests/e2e/specs/buy-flow.spec.ts`)
- Working tree: Có file untracked `09-Quy_trinh_vibe_coding.md` (giữ nguyên, không sửa, không stage).

## 1. Kết quả chạy test hiện tại

### Web (`apps/web`)
- Lệnh: `cd apps\web; npm test`
- Kết quả: `Test Files  218 passed (218) | Tests  2796 passed (2796)` (0 failed, 0 skipped).
- Lưu ý môi trường sandbox Windows: vitest in lỗi `EPERM: operation not permitted, open 'C:\Users\ADMIN\package.json'` ở bước dò package gốc ngoài workspace khiến exit code = 1 dù toàn bộ 2796 test đều PASS. Chạy lại qua `BypassSandbox: true` ở Pha 4 để xác nhận exit code 0 sạch.
- Targeted baseline: `src/lib/device.test.ts` (5), `src/lib/queue-client.test.ts` (8), `src/components/queue/waiting-room.test.tsx` (12), `src/lib/hold-client.test.ts` (14), `src/lib/hold-client.contract.test.ts` (23) — `62 passed (62)`.

### Backend Go (`services/ticketing`)
- Lệnh: `cd services\ticketing; go test -race -count=1 ./...`
- Ghi chú môi trường: `go` không nằm trong `PATH` của Windows host; sẽ kiểm tra chạy qua WSL / Docker image `golang` ở Pha 4.

## 2. Test / Gate có thể bị ảnh hưởng

| File / Suite | Mục tiêu assert | Ràng buộc |
|---|---|---|
| `apps/web/src/components/queue/waiting-room.test.tsx` | Join/status/rejoin/SOLD_OUT/waitlist | Không được làm gãy, không được sửa |
| `apps/web/src/lib/queue-client.test.ts` & `.contract.test.ts` | Jitter, payload `{ signals }`, error mapping | Không được làm gãy, không được sửa |
| `apps/web/src/lib/hold-client.test.ts` & `.contract.test.ts` | `Idempotency-Key`, `X-Queue-Token`, body `{ ticket_type_id, quantity }` khi không truyền `signals`, error mapping | Không được làm gãy, không được sửa |
| `apps/web/src/components/checkout/checkout-view.test.tsx` | Checkout UI, `requestHold`, payment URL | Không được làm gãy, không được sửa |
| `apps/web/src/hooks/use-hold-timer.test.tsx` | Hold timer lifecycle, `requestHold`, BR-O2/BR-O5 | Không được làm gãy, không được sửa |
| `services/ticketing/internal/adapter/http/handler_test.go` | `Idempotency-Key`, hold creation | Không được làm gãy |

## 3. Ngưỡng bắt buộc

- Go `internal/domain/` + `internal/app/`: ≥ 70%
- Web `apps/web`: lines/functions/statements ≥ 70%, branches ≥ 60%
- C4.2: không thêm `.skip` / `.only` / `.todo` / `.fixme` / `.skipIf` / `.runIf` mới
- C4.3 & C4.5: `/api/healthz`, `/api/readyz` không prerender tĩnh; giữ `__eventflowWebReadiness__`
