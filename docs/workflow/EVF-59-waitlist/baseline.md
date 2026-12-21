# EVF-59 (EV-146) — Baseline (Trạng thái trước khi thay đổi)

- Ngày chụp: 2026-12-21
- Base branch / commit: `develop` @ `ac799f5f9a71ffb86cf5c2ad9b7f102e03ca7577`
- Branch làm việc: `feature/EV-146-waitlist`
- Phân hệ / loại task (theo bảng 2.2 `09-Quy_trinh_vibe_coding.md`): Go Hot-path/Service (`waitingroom`, `gateway`) + DB Migration (`migrations/`) + Frontend (`apps/web`)
- Working tree khi bắt đầu: sạch (chỉ có file untracked `09-Quy_trinh_vibe_coding.md`)

## 1. Bối cảnh đã triển khai sẵn
- PR #82 (`29cb83f`, nhánh `feature/EV-146-sold-out-signal`) đã merge vào `develop` với phần tín hiệu `SOLD_OUT`:
  - `ticketing`: `SoldOutWatcher` đặt `meta.stock_zero` / `meta.sold_out` trên Redis.
  - `waitingroom`: `admit.lua`, `join.lua`, `status.lua`, SSE đóng luồng khi `SOLD_OUT`.
  - `web`: `WaitingRoom` hiển thị `QueueStatusPanel state="SOLD_OUT"` và không poll; `QueueStatusPanel` đã có prop tùy chọn `onJoinWaitlist`.
- Phần còn thiếu của EVF-59 (`BR-Q6`) là **đăng ký waitlist** (DB migration + API `waitingroom` + route `gateway` + nối UI `onJoinWaitlist` ở `apps/web`).

## 2. Kết quả chạy test hiện tại (Baseline)
- **Web (`apps/web`):**
  - Lệnh: `cd apps\web; npm test -- --run src/components/queue/waiting-room.test.tsx`
  - Kết quả: `Test Files 1 passed (1) | Tests 8 passed (8)`
  - Lưu ý môi trường sandbox Windows: Vitest in cảnh báo `EPERM: open 'C:\Users\ADMIN\package.json'` khi resolve module `jsdom` hướng lên thư mục cha, làm exit code 1 dù 8/8 test PASS.
- **Go (`services/waitingroom`, `services/gateway`):**
  - Không có `go.exe` trên PATH hoặc `C:\Program Files\Go\bin` của máy hiện tại.
  - `docker` CLI có sẵn (`29.9.3`, Go `1.26.10`) nhưng sandbox chặn truy cập pipe `npipe:////./pipe/docker_engine` và `wsl --list`. Sẽ ghi rõ ở `evidence.md` nếu cần kiểm tra Go test ngoài sandbox / qua CI Linux.

## 3. Test / Gate có thể bị ảnh hưởng
| File / Suite | Mục tiêu assert | Ràng buộc |
|---|---|---|
| `services/waitingroom/internal/adapter/http/handler_test.go` | Auth, OTP, queue token, SOLD_OUT join | Không được làm gãy |
| `services/waitingroom/internal/adapter/http/ops_handler_test.go` | Ops API & RBAC | Không được làm gãy |
| `services/gateway/internal/proxy/ops_routes_test.go` | Ma trận role và route gateway | Không được làm gãy |
| `apps/web/src/components/queue/waiting-room.test.tsx` | Luồng WaitingRoom, SOLD_OUT không poll | Không được làm gãy |
| `apps/web/src/components/queue/queue-status-panel.test.tsx` | `onJoinWaitlist` render có điều kiện | Không được sửa/làm gãy |

## 4. Ngưỡng bắt buộc
- Go `internal/domain/` + `internal/app/`: ≥ 70%
- Web `apps/web`: lines/functions/statements ≥ 70%, branches ≥ 60%
- `archlint`: 0 vi phạm kiến trúc hexagonal-lite
