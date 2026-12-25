# EV-173 — Bằng chứng thực thi (Evidence)

## 1. Go Archlint, Vet, Bugrepro Vet, Unit Tests & Coverage (`golang:1.26-alpine`)

```text
=== TOOLS & ARCHLINT ===
ok  	github.com/eventflow/eventflow/tools/archlint	27.674s
?   	github.com/eventflow/eventflow/tools/cmd/archlint	[no test files]
?   	github.com/eventflow/eventflow/tools/cmd/newservice	[no test files]
ok  	github.com/eventflow/eventflow/tools/newservice	16.977s
archlint: OK
=== TICKETING ===
ok  	github.com/eventflow/eventflow/services/ticketing/cmd/server	0.078s
?   	github.com/eventflow/eventflow/services/ticketing/cmd/worker	[no test files]
ok  	github.com/eventflow/eventflow/services/ticketing/internal/adapter/antibot	0.192s
ok  	github.com/eventflow/eventflow/services/ticketing/internal/adapter/http	2.500s
ok  	github.com/eventflow/eventflow/services/ticketing/internal/adapter/metrics	0.069s
?   	github.com/eventflow/eventflow/services/ticketing/internal/adapter/mq	[no test files]
ok  	github.com/eventflow/eventflow/services/ticketing/internal/adapter/postgres	0.069s
ok  	github.com/eventflow/eventflow/services/ticketing/internal/adapter/redis	0.069s
ok  	github.com/eventflow/eventflow/services/ticketing/internal/app	0.057s
ok  	github.com/eventflow/eventflow/services/ticketing/internal/domain	0.049s
?   	github.com/eventflow/eventflow/services/ticketing/internal/port	[no test files]
ok  	github.com/eventflow/eventflow/services/ticketing/internal/worker	0.347s
=== TICKETING COVERAGE ===
ok  	github.com/eventflow/eventflow/services/ticketing/internal/domain	0.039s	coverage: 96.2% of statements
ok  	github.com/eventflow/eventflow/services/ticketing/internal/app	0.059s	coverage: 99.6% of statements
total:												(statements)			99.1%
=== ANTIBOT ===
?   	github.com/eventflow/eventflow/services/antibot/cmd/server	[no test files]
ok  	github.com/eventflow/eventflow/services/antibot/internal/adapter/http	0.081s
ok  	github.com/eventflow/eventflow/services/antibot/internal/adapter/metrics	0.081s
?   	github.com/eventflow/eventflow/services/antibot/internal/adapter/postgres	[no test files]
?   	github.com/eventflow/eventflow/services/antibot/internal/adapter/redis	[no test files]
ok  	github.com/eventflow/eventflow/services/antibot/internal/adapter/turnstile	0.464s
ok  	github.com/eventflow/eventflow/services/antibot/internal/app	0.176s
ok  	github.com/eventflow/eventflow/services/antibot/internal/config	0.081s
ok  	github.com/eventflow/eventflow/services/antibot/internal/domain	0.081s
?   	github.com/eventflow/eventflow/services/antibot/internal/port	[no test files]
=== WAITINGROOM ===
?   	github.com/eventflow/eventflow/services/waitingroom/cmd/controller	[no test files]
?   	github.com/eventflow/eventflow/services/waitingroom/cmd/server	[no test files]
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/antibot	0.287s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/http	4.110s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/metrics	0.090s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/postgres	0.090s
?   	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/redis	[no test files]
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/signal	0.090s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/app	0.477s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/config	0.079s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/domain	0.079s
```

### `golangci-lint` (`golangci/golangci-lint:v2.12.2`)
- Lần 1 trên `./cmd/server/... ./internal/adapter/antibot/... ./internal/adapter/http/...`: 0 logic/security/errcheck issues; chỉ phát hiện `gofmt` alignment ở `services/ticketing/internal/adapter/antibot/client_test.go:43` (16 dòng khác trên file cũ do CRLF Windows vs LF container).
- Sau khi sửa căn chỉnh `client_test.go`:
```text
golangci-lint run ./internal/adapter/antibot/...
0 issues.

go test -count=1 ./internal/adapter/antibot/...
ok  	github.com/eventflow/eventflow/services/ticketing/internal/adapter/antibot	0.067s
```

## 2. Frontend Quality Gate (`bash .github/scripts/gates.sh`)

```text
[gates]   OK buoc 1/4 lint
[gates]   OK buoc 2/4 typecheck
 Test Files  221 passed (221)
      Tests  2813 passed (2813)
All files          |   96.08 |    91.63 |   93.44 |   96.08 |
  waiting-room.tsx |   92.94 |    92.17 |      60 |   92.94 |
  fingerprint.ts   |   93.69 |    79.36 |     100 |   93.69 |
  hold-client.ts   |    90.9 |    86.48 |     100 |    90.9 |
  queue-client.ts  |     100 |      100 |     100 |     100 |
  session.ts       |   95.88 |       83 |     100 |   95.88 |
[gates]   OK buoc 3/4 test:coverage
[gates]   OK buoc 4/4 build
[gates] check C4.2: .skip/.only/it.todo moi them trong :(glob)apps/web/**/*.test.* :(glob)apps/web/**/*.spec.* :(glob)tests/e2e/**/*.test.* :(glob)tests/e2e/**/*.spec.* so voi BASE_REF
[gates]   BASE_REF=8b869bb2981a41a3393180b31e2a14e5cb95f6ec
[gates]   OK: khong co dong them nao chua .skip/.only/it.todo
[gates] check C4.3: /api/healthz /api/readyz khong duoc bi prerender tinh
[gates]   OK: /api/healthz, /api/readyz khong nam trong prerender manifest
[gates] check C4.4: validate manifest trong deploy/k8s/
[gates] BO QUA validate k8s: khong co cluster (kubectl cluster-info that bai).
[gates] check C4.5: co readiness + nhanh 503 phai con trong apps/web/.next/server/
[gates]   OK: co readiness co trong ca hai bundle, nhanh 503 con nguyen, healthz khong co 503
[gates] TAT CA GATE DAT.
```

## 3. Ghi chú kiểm thử E2E & Integration

- `tests/e2e/specs/buy-flow.spec.ts` đã được cập nhật assertion kiểm tra `signals` trên cả `POST /queue/join` và `POST /holds`, và đã qua kiểm tra C4.2 (không có `.skip`/`.only`/`.todo`/`.fixme`).
- Chưa chạy Playwright E2E live hay Docker integration test do phạm vi task không sửa DB migration, Redis Lua, RabbitMQ topology hay stack Compose.
