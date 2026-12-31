# EVF-59 (EV-146) — Bằng chứng thực thi (Evidence)

- Ngày chạy: 2026-12-21
- Môi trường: Windows 11, Docker Desktop `29.9.3` (container `golang:1.26-alpine`, `golangci/golangci-lint:v2.12.2`, `postgres:16-alpine`, `redis:7-alpine`), Node/Vitest local (`apps/web`).
- Ghi chú: Host không cài `go.exe` nên các gate Go chạy trong container mount trực tiếp working tree.

## 1. Archlint (Hexagonal-lite)
```text
$ docker run --rm -v "C:\Users\ADMIN\OneDrive\Documents\GitHub\EvenFlow-:/src" -w /src/tools golang:1.26-alpine sh -c "go vet ./... && go run ./cmd/archlint -root .."
archlint: OK
(exit code: 0)
```

## 2. Go Unit Tests, Vet, Coverage & Build
### `services/waitingroom`
```text
$ docker run --rm -v "C:\Users\ADMIN\OneDrive\Documents\GitHub\EvenFlow-:/src" -w /src/services/waitingroom golang:1.26-alpine sh -c "go vet ./... && go test -count=1 -cover ./internal/domain/... ./internal/app/... ./internal/adapter/http/... ./internal/adapter/postgres/... && go build ./cmd/server"
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/domain	0.023s	coverage: 96.2% of statements
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/app	0.448s	coverage: 98.9% of statements
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/http	4.019s	coverage: 93.0% of statements
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/postgres	1.648s	coverage: 56.9% of statements
(exit code: 0)
```
*(Đã xoá binary tạm `services/waitingroom/server` sau khi kiểm build.)*

### `services/gateway`
```text
$ docker run --rm -v "C:\Users\ADMIN\OneDrive\Documents\GitHub\EvenFlow-:/src" -w /src/services/gateway golang:1.26-alpine sh -c "go vet ./... && go test -count=1 -cover ./internal/proxy/..."
ok  	github.com/eventflow/eventflow/services/gateway/internal/proxy	2.591s	coverage: 97.6% of statements
(exit code: 0)
```

## 3. Go Integration Tests (testcontainers: Postgres 16 + Redis 7 thật)
### `services/waitingroom/test/waitlist`
```text
$ docker run --rm -v "C:\Users\ADMIN\OneDrive\Documents\GitHub\EvenFlow-:/src" -v /var/run/docker.sock:/var/run/docker.sock -w /src/services/waitingroom golang:1.26-alpine sh -c "go vet -tags=integration ./test/waitlist/... && go test -v -tags=integration -count=1 ./test/waitlist/..."
=== RUN   TestTichHop_Waitlist_LifecycleAndConcurrency
--- PASS: TestTichHop_Waitlist_LifecycleAndConcurrency (5.20s)
=== RUN   TestTichHop_Waitlist_MissingDBURLFailsClosed
--- PASS: TestTichHop_Waitlist_MissingDBURLFailsClosed (0.00s)
PASS
ok  	github.com/eventflow/eventflow/services/waitingroom/test/waitlist	6.172s
(exit code: 0)
```

### `services/waitingroom/test/opsaudit` (hồi quy sau khi tách `openPoolFromEnv` & tăng `dbMaxConns = 6`)
```text
$ docker run --rm -v "C:\Users\ADMIN\OneDrive\Documents\GitHub\EvenFlow-:/src" -v /var/run/docker.sock:/var/run/docker.sock -w /src/services/waitingroom golang:1.26-alpine sh -c "go test -v -tags=integration -count=1 ./test/opsaudit/..."
=== RUN   TestTichHop_OpsAudit_AC10_OneRowPerApply
--- PASS: TestTichHop_OpsAudit_AC10_OneRowPerApply (4.58s)
=== RUN   TestTichHop_OpsAudit_AC11_UnreachableDatabaseStillApplies
--- PASS: TestTichHop_OpsAudit_AC11_UnreachableDatabaseStillApplies (0.00s)
=== RUN   TestTichHop_OpsAudit_AC12_MissingOrBadURLFailsClosed
--- PASS: TestTichHop_OpsAudit_AC12_MissingOrBadURLFailsClosed (0.01s)
PASS
ok  	github.com/eventflow/eventflow/services/waitingroom/test/opsaudit	5.813s
(exit code: 0)
```

## 4. `golangci-lint v2.12.2`
```text
services/waitingroom: 0 lỗi logic/lint (34 cảnh báo `gofmt` do CRLF trên Windows ở các file cũ; toàn bộ file mới thêm đều sạch)
services/gateway/internal/proxy: 0 lỗi logic/lint (9 cảnh báo `gofmt` do CRLF trên Windows ở các file cũ; waitlist_route_test.go sạch)
```

## 5. Web (`apps/web`) — Lint, Typecheck & Unit Tests
### Lint & Typecheck
```text
$ cd apps\web; npm run lint; npm run typecheck
next lint: 0 errors (chỉ các warning cũ ở Auth Forms — 0 warning trên các file sửa của EVF-59)

tsc --noEmit:
.next/types/app/unauthorized/page.ts(2,24): error TS2307: Cannot find module '../../../../src/app/unauthorized/page.js' or its corresponding type declarations.
.next/types/app/unauthorized/page.ts(5,29): error TS2307: Cannot find module '../../../../src/app/unauthorized/page.js' or its corresponding type declarations.
.next/types/validator.ts(224,39): error TS2307: Cannot find module '../../src/app/unauthorized/page.js' or its corresponding type declarations.
src/components/checkout/ticket-qr.test.tsx(2,20): error TS2307: Cannot find module 'qrcode' or its corresponding type declarations.
src/components/checkout/ticket-qr.tsx(3,20): error TS2307: Cannot find module 'qrcode' or its corresponding type declarations.
src/components/checkout/ticket-qr.tsx(27,14): error TS7006: Parameter 'svg' implicitly has an 'any' type.
```
*(0 lỗi typecheck trên tất cả các file thuộc EVF-59.)*

### Vitest
```text
$ cd apps\web; npx vitest run src/components/queue/waiting-room.test.tsx
 ✓ src/components/queue/waiting-room.test.tsx (12 tests) 717ms
 Test Files  1 passed (1)
      Tests  12 passed (12)

$ cd apps\web; npx vitest run src/lib/queue-client.test.ts
 ✓ src/lib/queue-client.test.ts (8 tests) 65ms
 Test Files  1 passed (1)
      Tests  8 passed (8)

$ cd apps\web; npx vitest run src/lib/queue-client.test.ts src/components/queue/queue-status-panel.test.tsx
 ✓ src/components/queue/queue-status-panel.test.tsx (112 tests) 908ms
```
*(Lưu ý sandbox Windows: Vitest in `Error: EPERM: operation not permitted, open 'C:\Users\ADMIN\package.json'` khi resolve ngược lên thư mục home nên process exit 1 dù toàn bộ 132/132 test liên quan đã PASS.)*

## 6. Chưa chạy trong môi trường này
- `go test -race` (image `golang:1.26-alpine` không kèm gcc mặc định).
- `bash .github/scripts/gates.sh` full build (`next build` cần cài package `qrcode` và truy cập mạng npm).
- `make test-oversell` (không chạm `ticketing` hay Lua gate).
- CI Linux sẽ xác nhận đầy đủ các gate trên khi mở PR.
