# EV-128 (event-service) — Kế hoạch thực thi (Plan)

## 1. Thứ tự thực hiện

| Bước | Tầng / Phân hệ | Nội dung | Ràng buộc |
|---|---|---|---|
| 1 | `libs/go/idem` | Tách helper nhỏ (`identityParam`, `encodeStored`, `decodeStored`) trong `postgres.go`; thêm `sql.go` (`SQLStore`, `NewSQLStore(db *sql.DB)`) tái sử dụng nguyên SQL queries; thêm `sql_test.go` với `database/sql/driver` stub | Không đổi public API của `PostgresStore`; không thêm dependency vào `libs/go/go.mod` |
| 2 | `services/event/internal/adapter/http` | Thêm `WithIdempotency(store idem.Store, log *slog.Logger)` (hoặc `WithIdempotencyMiddleware`) và `requireIdempotent` / `requireIdempotentWithMaxBody` (fail-closed `503` khi `store == nil`); bọc toàn bộ 13 route POST/PUT trong `router.go` (riêng `/image` dùng `MaxBody = domain.MaxEventImageBytes + (1 << 20)`) | Giữ nguyên `h.require(...)` chạy TRƯỚC `idem.Middleware`; không đổi route GET, health, metrics, `/internal/*` |
| 3 | `services/event/cmd/server/main.go` | Import `libs/go/idem`, khi `db != nil` gọi `.WithIdempotency(idem.NewSQLStore(db), log)` | Không ảnh hưởng `lib/pq` kết nối thẳng `:5432`, outbox relay, sale opener, OTEL |
| 4 | Tests (`services/event/internal/adapter/http/`) | Cập nhật các test hiện có gắn `memIdemStore` + header `Idempotency-Key` cho route POST/PUT; thêm `idempotency_test.go` kiểm tra đủ AC-2..AC-6 (13 route, fail-closed, authz trước idem, replay, 409, 422, 5xx abandon, upload ảnh > 1 MiB) | Không thêm `.skip`/`.only`/`.todo`/`.fixme`; không nới lỏng assertion |
| 5 | Gates & Evidence | Chạy `archlint`, `go vet`, `go test`, `golangci-lint`, `check-domain-coverage.sh`, ghi raw output vào `evidence.md` và cập nhật `traceability.md` | Mọi gate bắt buộc PASS thật |
| 6 | Adversarial Review | Kiểm tra `git diff develop...HEAD` theo 9 mục bất biến, ghi `code-review.md` | Sửa hết Blocker/Major nếu có |

## 2. Danh sách File thay đổi

### Thêm mới
- `libs/go/idem/sql.go`
- `libs/go/idem/sql_test.go`
- `services/event/internal/adapter/http/idempotency_test.go`
- `apps/web/src/lib/organizer-service.idempotency.test.ts`
- `docs/workflow/EV-128-event-idempotency-key/{baseline.md,spec.md,plan.md,traceability.md,evidence.md,code-review.md}`

### Được phép sửa
- `libs/go/idem/postgres.go` (chỉ tách helper dùng chung cho `sql.go`, không đổi hành vi)
- `services/event/internal/adapter/http/handler.go` (thêm field `idemStore`, `idemLog` và method `WithIdempotency`)
- `services/event/internal/adapter/http/auth.go` (thêm helper `requireIdempotent` / `idempotentHandler`)
- `services/event/internal/adapter/http/router.go` (gắn `requireIdempotent` cho 13 route POST/PUT)
- `services/event/cmd/server/main.go` (wire `idem.NewSQLStore(db)`)
- `services/event/internal/adapter/http/{handler_test.go,authz_test.go,handler_failures_test.go,media_test.go,report_test.go}`
- `apps/web/src/lib/organizer-service.ts` (tự gắn và quản lý `Idempotency-Key` trong helper `call` cho method ghi)

### TUYỆT ĐỐI CẤM SỬA
- `services/event/internal/domain/*`, `services/event/internal/app/*`, `services/event/internal/port/*`
- `migrations/*`
- `tools/archlint/checker.go` (`legacyAppAllowlist`)
- `libs/go/go.mod`, `services/event/go.mod`, `go.work`, `apps/web/package.json`, `apps/web/package-lock.json`
- `.github/scripts/*`
- `services/ticketing/*`, `services/payment/*`, `services/gateway/*`
- `apps/web/vitest.config.ts`, `apps/web/src/lib/organizer-service.contract.test.ts`, `apps/web/src/lib/organizer-service.test.ts`

## 3. Contracts

```go
// libs/go/idem/sql.go
type SQLStore struct{ db *sql.DB }
func NewSQLStore(db *sql.DB) *SQLStore
// Implement idem.Store:
//   Begin(ctx context.Context, req Request, ttl, lease time.Duration) (Outcome, error)
//   Complete(ctx context.Context, req Request, token string, res Response) error
//   Abandon(ctx context.Context, req Request, token string) error

// services/event/internal/adapter/http/handler.go
func (h *EventHandler) WithIdempotency(store idem.Store, log *slog.Logger) *EventHandler
// - store == nil -> fail-closed 503 ("idempotency middleware is not configured") tren 13 route POST/PUT
// - Identity: r.Header.Get(authx.HeaderIdentityID)
// - /api/v1/events/{id}/image: idem.WithMaxBody(domain.MaxEventImageBytes + (1 << 20))
// - Thu tu: h.require(h.wrapIdempotent(handler, opts...), roles...)
```

## 4. Kế hoạch kiểm chứng (Gate theo bảng 2.2)

- [x] `cd tools && go vet ./... && go test -count=1 ./... && go run ./cmd/archlint -root ..`
- [x] `cd libs/go && go vet ./... && go test ./idem/... -count=1`
- [x] `cd services/event && go vet ./... && go test ./... -count=1`
- [x] Coverage `services/event/internal/domain` + `internal/app` ≥ 70% (`99.5%`)
- [x] `golangci-lint run ./...` trên `libs/go/idem` và `services/event` HTTP/server (0 logic issues mới)
- [x] `bash .github/scripts/gates.sh` (`apps/web` C4.1–C4.5)
- [ ] `go test -tags=integration` cho `libs/go/idem` (chưa bổ sung test `SQLStore` vào `integration_test.go`; đã bù bằng kiểm chứng `lib/pq` + Postgres 16 thật)
