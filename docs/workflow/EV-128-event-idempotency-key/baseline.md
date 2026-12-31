# EV-128 (event-service) — Baseline (Trạng thái trước khi thay đổi)

- Ngày chụp: 2026-12-22
- Base branch / commit: `develop` @ `fc001fcc009e3d7f6f8a0b380244ab63fec20596`
- Branch thực thi: `feature/EV-128-event-idempotency-key` (nhánh `feature/EV-128-idempotency-key` đã merge ở PR #57 cho `libs/go/idem` + `ticketing`)
- Phân hệ / loại task (theo bảng 2.2 `09-Quy_trinh_vibe_coding.md`): **Go service thường** (`libs/go`, `services/event`)
- Working tree: có file untracked `09-Quy_trinh_vibe_coding.md` (không liên quan task, giữ nguyên)

## 1. Kết quả chạy test hiện tại

### `libs/go/idem`
- Lệnh (qua Docker `golang:1.26-alpine` với cache `evenflow-go-build` / `evenflow-pkg-mod`):
  ```bash
  go test ./idem/... -count=1
  ```
- Kết quả:
  ```text
  ok  	github.com/eventflow/eventflow/libs/go/idem	0.018s
  ```

### `services/event`
- Lệnh:
  ```bash
  go test ./... -count=1
  ```
- Kết quả:
  ```text
  ?   	github.com/eventflow/eventflow/services/event/cmd/prewarm	[no test files]
  ?   	github.com/eventflow/eventflow/services/event/cmd/server	[no test files]
  ok  	github.com/eventflow/eventflow/services/event/internal/adapter/http	0.145s
  ok  	github.com/eventflow/eventflow/services/event/internal/adapter/media	0.369s
  ?   	github.com/eventflow/eventflow/services/event/internal/adapter/postgres	[no test files]
  ok  	github.com/eventflow/eventflow/services/event/internal/app	0.019s
  ok  	github.com/eventflow/eventflow/services/event/internal/domain	0.028s
  ?   	github.com/eventflow/eventflow/services/event/internal/port	[no test files]
  ok  	github.com/eventflow/eventflow/services/event/internal/prewarm	0.126s
  ok  	github.com/eventflow/eventflow/services/event/internal/worker	0.032s
  ```
- Nhận định: Toàn bộ unit test hiện có đều PASS (0 failed). Lưu ý môi trường Windows không có `go` trên PATH, sử dụng container `golang:1.26-alpine` (không có cgo/gcc cho `-race` mặc định; nếu chạy `-race` sẽ kiểm tra thêm bằng toolchain có gcc nếu cần).

## 2. Test / Gate có thể bị ảnh hưởng

| File / Suite | Mục tiêu assert | Ràng buộc |
|---|---|---|
| `services/event/internal/adapter/http/handler_test.go` | CRUD sự kiện, submit, approve, reject, moderation callback | Cập nhật helper gắn test `idem.Store` + gửi `Idempotency-Key` cho route POST/PUT |
| `services/event/internal/adapter/http/authz_test.go` | Ma trận phân quyền EV-114 (401/403/audit) | Giữ nguyên assertion 401/403 trước `idem`, gắn `Idempotency-Key` khi test role hợp lệ |
| `services/event/internal/adapter/http/handler_failures_test.go` | Lỗi hạ tầng 500, UUID hỏng 400, JSON hỏng 400, giả danh body 403, optional usecase | Gắn `Idempotency-Key` và test `idem` store để giữ nguyên mọi case |
| `services/event/internal/adapter/http/media_test.go` | Upload ảnh multipart PNG (415/413/201) và presign (403/200) | Gắn `Idempotency-Key` và kiểm giới hạn max body cho `/image` (≤ 6 MiB) |
| `services/event/internal/adapter/http/report_test.go` | RBAC report, `POST /close`, `POST /report`, `/internal/*` | Gắn `Idempotency-Key` cho `POST /close` và `POST /report`; giữ `/internal/*` hoạt động |
| `services/event/internal/adapter/http/prewarm_test.go`, `readiness_test.go`, `metrics_test.go` | Route đọc & health/metrics | Không yêu cầu `Idempotency-Key` |

## 3. Ngưỡng bắt buộc

- Go `internal/domain/` + `internal/app/`: ≥ 70% (`check-domain-coverage.sh`)
- `archlint`: 0 vi phạm hexagonal-lite
- `go vet ./...`: 0 lỗi
- `golangci-lint` (kiểm `libs/go` và `services/event`): kiểm tra sạch trên code mới/sửa
