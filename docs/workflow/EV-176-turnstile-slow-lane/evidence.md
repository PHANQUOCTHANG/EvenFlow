# EV-176 — Bằng chứng thực thi (Evidence)

## 1. Go Archlint, Vet, Bugrepro Vet, Unit Tests, Coverage & Lint (`golang:1.26-alpine` & `golangci-lint:v2.12.2`)

### `tools` (`go vet`, `archlint`, unit tests)
```text
archlint: OK
ok  	github.com/eventflow/eventflow/tools/archlint	1.070s
?   	github.com/eventflow/eventflow/tools/cmd/archlint	[no test files]
?   	github.com/eventflow/eventflow/tools/cmd/newservice	[no test files]
ok  	github.com/eventflow/eventflow/tools/newservice	0.683s
```

### `services/waitingroom` (`go vet`, `go vet -tags bugrepro`, `go test -count=1`, coverage, integration compile)
```text
?   	github.com/eventflow/eventflow/services/waitingroom/cmd/controller	[no test files]
?   	github.com/eventflow/eventflow/services/waitingroom/cmd/server	[no test files]
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/antibot	0.142s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/http	4.029s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/metrics	0.007s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/postgres	0.010s
?   	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/redis	[no test files]
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/adapter/signal	0.006s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/app	0.428s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/config	0.006s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/domain	0.005s
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/domain	0.035s	coverage: 96.2% of statements
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/app	0.440s	coverage: 98.9% of statements
```

Combined `domain/` + `app/` coverage & `gofmt -d` trên 2 file Go mới (`antibot_test.go`, `slowlane_test.go`):
```text
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/domain	0.006s	coverage: 96.2% of statements
ok  	github.com/eventflow/eventflow/services/waitingroom/internal/app	0.429s	coverage: 99.3% of statements
total:												(statements)		99.0%
```
(`gofmt -d` không có diff nào trên `antibot_test.go` và `slowlane_test.go`.)

### `golangci-lint` (`--no-config --enable=errcheck,govet,staticcheck,unused,ineffassign,gocritic,revive`)
- Kết quả trên `./cmd/server/... ./internal/adapter/antibot/... ./internal/adapter/http/... ./internal/adapter/redis/...`:
  - **0** lỗi `errcheck`, `govet`, `staticcheck`, `unused`, `ineffassign`, `gocritic`.
  - 22 cảnh báo `revive` đều nằm ở các symbol/tham số có sẵn từ trước (không có lỗi trên code mới thêm).
  - Chạy với `.golangci.yml` mặc định chỉ báo `gofmt` do file cũ trên Windows dùng CRLF.

### Lưu ý `-race`
- Image `golang:1.26-alpine` có `CGO_ENABLED=0` nên không bật được `-race` trực tiếp trong Alpine (`go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`).

## 2. Redis Integration Test (`services/waitingroom/test/queuelifecycle`)

Chạy trên Redis 7 thật qua `testcontainers-go` (`redis:7-alpine`):
```text
=== RUN   TestTichHop_TruocT0_VaoLobbyKhongCoSoThuTu
--- PASS: TestTichHop_TruocT0_VaoLobbyKhongCoSoThuTu (1.31s)
=== RUN   TestTichHop_Lottery_CapDuRankChoMoiNguoiTrongLobby
--- PASS: TestTichHop_Lottery_CapDuRankChoMoiNguoiTrongLobby (0.02s)
=== RUN   TestTichHop_Lottery_GoiLaiLaNoOp
--- PASS: TestTichHop_Lottery_GoiLaiLaNoOp (0.01s)
=== RUN   TestTichHop_Lottery_VaoSomKhongCoLoiThe
    queuelifecycle_test.go:214: vi tri cua nguoi vao dau tien qua 200 lan lottery (rank 1..10): [20 15 20 16 27 16 20 26 20 20]
--- PASS: TestTichHop_Lottery_VaoSomKhongCoLoiThe (0.33s)
=== RUN   TestTichHop_SauT0_NoiDuoiSauNhomLottery
--- PASS: TestTichHop_SauT0_NoiDuoiSauNhomLottery (0.00s)
=== RUN   TestTichHop_JoinLai_IdempotentKhongNhanBanCho
    --- PASS: TestTichHop_JoinLai_IdempotentKhongNhanBanCho/LOBBY (0.00s)
    --- PASS: TestTichHop_JoinLai_IdempotentKhongNhanBanCho/QUEUED (0.00s)
=== RUN   TestTichHop_PollAfterMs_TheoRank
--- PASS: TestTichHop_PollAfterMs_TheoRank (0.06s)
=== RUN   TestTichHop_Admit_ThaDungThuTuVaCapHan15Phut
--- PASS: TestTichHop_Admit_ThaDungThuTuVaCapHan15Phut (0.00s)
=== RUN   TestTichHop_HetHanSuatAdmit_StatusBaoExpired
--- PASS: TestTichHop_HetHanSuatAdmit_StatusBaoExpired (0.00s)
=== RUN   TestTichHop_HetHanSuatAdmit_JoinLaiXepCuoiHang
--- PASS: TestTichHop_HetHanSuatAdmit_JoinLaiXepCuoiHang (0.00s)
=== RUN   TestTichHop_SlowLane_PreAndPostT0Ordering
--- PASS: TestTichHop_SlowLane_PreAndPostT0Ordering (0.00s)
PASS
ok  	github.com/eventflow/eventflow/services/waitingroom/test/queuelifecycle	2.183s
```

## 3. Frontend Quality Gate (`bash .github/scripts/gates.sh`)

```text
[gates] buoc 1/4 lint: (cd apps/web && npm run lint)
[gates]   OK buoc 1/4 lint
[gates] buoc 2/4 typecheck: (cd apps/web && npm run typecheck)
[gates]   OK buoc 2/4 typecheck
[gates] buoc 3/4 test:coverage: (cd apps/web && npm run test:coverage)
 Test Files  224 passed (224)
      Tests  2831 passed (2831)
   Duration  175.90s (transform 13.50s, setup 342.54s, collect 59.17s, tests 198.94s, environment 982.09s, prepare 108.77s)
All files          |   96.12 |    91.55 |   93.37 |   96.12 |
  waiting-room.tsx |   94.23 |    93.38 |   63.63 |   94.23 | ...25,490-492,496
  queue-client.ts  |     100 |      100 |     100 |     100 |
  session.ts       |   95.89 |       83 |     100 |   95.89 | ...78,296,323,338
  turnstile.ts     |   97.01 |    87.03 |     100 |   97.01 | 74-75,135-136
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
[gates] check C4.5: co readiness + nhanh 503 phai con trong apps/web/.next/server/
[gates]   OK: co readiness co trong ca hai bundle, nhanh 503 con nguyen, healthz khong co 503
[gates] TAT CA GATE DAT.
```
- ESLint: **0 error**, **0 warning mới** trên toàn bộ file thêm/sửa của EV-176.
- Toàn bộ 224/224 test files (2831/2831 tests) PASS; `next build` PASS.
