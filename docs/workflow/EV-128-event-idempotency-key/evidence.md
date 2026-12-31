# EV-128 (event-service) — Bằng chứng thực thi (Evidence)

> Môi trường chạy: Windows không có `go` trên PATH; toàn bộ lệnh Go/lint chạy trong container Docker cục bộ (`golang:1.26-alpine` và `golangci/golangci-lint:v2.12.2`) dùng cache `evenflow-go-build` và `evenflow-pkg-mod`. Lưu ý: `golang:1.26-alpine` không có `gcc`/cgo nên chưa chạy cờ `-race` cục bộ (CI sẽ chạy `-race`).

## 1. Archlint & Tools
Lệnh: `go vet ./... && go test -count=1 ./... && go run ./cmd/archlint -root ..` (trong `/src/tools`)
```text
ok  	github.com/eventflow/eventflow/tools/archlint	1.171s
?   	github.com/eventflow/eventflow/tools/cmd/archlint	[no test files]
?   	github.com/eventflow/eventflow/tools/cmd/newservice	[no test files]
ok  	github.com/eventflow/eventflow/tools/newservice	0.820s
archlint: OK
```

## 2. `libs/go/idem` — `go vet`, Unit Tests & Coverage
Lệnh: `go vet ./... && go test ./idem/... -v -count=1`
```text
=== RUN   TestSQLStore_Begin_AcquiredAndIdentityNull
--- PASS: TestSQLStore_Begin_AcquiredAndIdentityNull (0.00s)
=== RUN   TestSQLStore_Begin_ReplayInProgressMismatchAndRetry
--- PASS: TestSQLStore_Begin_ReplayInProgressMismatchAndRetry (0.00s)
=== RUN   TestSQLStore_Begin_Errors
--- PASS: TestSQLStore_Begin_Errors (0.00s)
    --- PASS: TestSQLStore_Begin_Errors/begin_error (0.00s)
    --- PASS: TestSQLStore_Begin_Errors/peek_error (0.00s)
    --- PASS: TestSQLStore_Begin_Errors/corrupt_json (0.00s)
    --- PASS: TestSQLStore_Begin_Errors/exhausted_attempts (0.00s)
=== RUN   TestSQLStore_CompleteAndAbandon
--- PASS: TestSQLStore_CompleteAndAbandon (0.00s)
    --- PASS: TestSQLStore_CompleteAndAbandon/complete_passes_JSON_string (0.00s)
    --- PASS: TestSQLStore_CompleteAndAbandon/complete_0_rows_returns_ErrLeaseLost (0.00s)
    --- PASS: TestSQLStore_CompleteAndAbandon/complete_exec_and_rowsAffected_errors (0.00s)
    --- PASS: TestSQLStore_CompleteAndAbandon/abandon (0.00s)
PASS
ok  	github.com/eventflow/eventflow/libs/go/idem	0.015s
```

Coverage: `go test -cover ./idem/...`
```text
ok  	github.com/eventflow/eventflow/libs/go/idem	0.012s	coverage: 98.5% of statements
```

## 3. `services/event` — `go vet`, Unit Tests, Build & Coverage
Lệnh: `go vet ./... && go test ./... -count=1 && go build -o /tmp/event-server ./cmd/server && go build -o /tmp/event-prewarm ./cmd/prewarm`
```text
?   	github.com/eventflow/eventflow/services/event/cmd/prewarm	[no test files]
?   	github.com/eventflow/eventflow/services/event/cmd/server	[no test files]
ok  	github.com/eventflow/eventflow/services/event/internal/adapter/http	0.248s
ok  	github.com/eventflow/eventflow/services/event/internal/adapter/media	0.365s
?   	github.com/eventflow/eventflow/services/event/internal/adapter/postgres	[no test files]
ok  	github.com/eventflow/eventflow/services/event/internal/app	0.010s
ok  	github.com/eventflow/eventflow/services/event/internal/domain	0.018s
?   	github.com/eventflow/eventflow/services/event/internal/port	[no test files]
ok  	github.com/eventflow/eventflow/services/event/internal/prewarm	0.164s
ok  	github.com/eventflow/eventflow/services/event/internal/worker	0.022s
```

Coverage `internal/domain/` + `internal/app/`:
```text
ok  	github.com/eventflow/eventflow/services/event/internal/domain	0.024s	coverage: 99.3% of statements
ok  	github.com/eventflow/eventflow/services/event/internal/app	0.010s	coverage: 99.7% of statements
total:											(statements)			99.5%
```

Coverage `internal/adapter/http/`:
```text
ok  	github.com/eventflow/eventflow/services/event/internal/adapter/http	0.275s	coverage: 93.2% of statements
```

## 4. `golangci-lint` (`golangci/golangci-lint:v2.12.2`)
- `libs/go`: `golangci-lint run ./idem/...` → **0 logic issues** (`sql.go` và `sql_test.go` đạt sạch cả `gofmt`; 6 cảnh báo `gofmt` còn lại do CRLF có sẵn trên working tree Windows ở file cũ).
- `services/event`: `golangci-lint run ./internal/adapter/http/... ./cmd/server/...` → **0 logic issues mới** (`idempotency_test.go` đạt sạch cả `gofmt`; 15 cảnh báo `gofmt` do CRLF trên file cũ và 1 `ineffassign` có sẵn tại `report_test.go:54`).

## 5. Kiểm chứng thực tế `lib/pq` + Postgres 16
Chạy script kiểm chứng `verify_sqlstore.go` từ `/src/services/event` kết nối container `postgres:16-alpine` có bảng `idempotency_keys`:
```text
PASS: lib/pq + Postgres 16 SQLStore live roundtrip (Acquired, InProgress, Complete, ErrLeaseLost, Replay exact bytes, Mismatch, Abandon, non-UUID NULL)
```
Container tạm `ef-idem-pg` đã được xóa sau khi kiểm chứng.

## 6. Frontend Gate (`apps/web` — `gates.sh` C4.1–C4.5)
Lệnh: `bash .github/scripts/gates.sh` *(trước đó đã xoá `apps/web/.next/types` cũ và chạy `npm install --prefer-offline --no-audit --no-fund --no-save` trong `apps/web` để đồng bộ `qrcode@1.5.4`, `@types/qrcode@1.5.6`, `next@15.5.28` từ lockfile — không đổi `package.json`/`package-lock.json`)*
```text
[gates] buoc 1/4 lint: (cd apps/web && npm run lint)
[gates]   OK buoc 1/4 lint
[gates] buoc 2/4 typecheck: (cd apps/web && npm run typecheck)
[gates]   OK buoc 2/4 typecheck
[gates] buoc 3/4 test:coverage: (cd apps/web && npm run test:coverage)
 Test Files  218 passed (218)
      Tests  2796 passed (2796)
   Duration  556.83s (transform 28.94s, setup 1236.73s, collect 167.22s, tests 345.45s, environment 3455.84s, prepare 359.75s)
All files          |   96.12 |       92 |   93.16 |   96.12 |
[gates]   OK buoc 3/4 test:coverage
[gates] buoc 4/4 build: (cd apps/web && npm run build)
[gates]   OK buoc 4/4 build
[gates] check C4.2: .skip/.only/it.todo moi them trong :(glob)apps/web/**/*.test.* :(glob)apps/web/**/*.spec.* :(glob)tests/e2e/**/*.test.* :(glob)tests/e2e/**/*.spec.* so voi BASE_REF
[gates]   BASE_REF=8b869bb2981a41a3393180b31e2a14e5cb95f6ec
[gates]   OK: khong co dong them nao chua .skip/.only/it.todo
[gates] check C4.3: /api/healthz /api/readyz khong duoc bi prerender tinh
[gates]   OK: /api/healthz, /api/readyz khong nam trong prerender manifest
[gates] check C4.4: validate manifest trong deploy/k8s/
[gates] BO QUA validate k8s: khong co cluster (kubectl cluster-info that bai).
[gates] KHONG kiem duoc apiVersion, ten field, selector, hay duong dan probe.
[gates] Chay lai sau khi bat Kubernetes cua Docker Desktop.
[gates] check C4.5: co readiness + nhanh 503 phai con trong apps/web/.next/server/
[gates]   OK: co readiness co trong ca hai bundle, nhanh 503 con nguyen, healthz khong co 503
[gates] TAT CA GATE DAT.
```
- ESLint: 0 error, 0 warning mới trên `apps/web/src/lib/organizer-service.ts` và `apps/web/src/lib/organizer-service.idempotency.test.ts` (chỉ còn các warning có sẵn ở `src/components/auth/*`).
- Test riêng `organizer-service`: 5/5 file, 69/69 test PASS (gồm 9 test mới trong `organizer-service.idempotency.test.ts`).
