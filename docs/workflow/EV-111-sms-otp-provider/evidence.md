# [EV-111] — Bằng chứng thực thi (Evidence)

## 1. Archlint & `tools` (`golang:1.26-alpine`)

```text
$ docker run --rm -v c:/Users/ADMIN/OneDrive/Documents/GitHub/EvenFlow-:/src -v eventflow-gomod:/go/pkg/mod -v eventflow-gocache:/root/.cache/go-build -w /src/tools golang:1.26-alpine sh -c "go vet ./... && go test -count=1 ./... && go run ./cmd/archlint -root .."
ok  	github.com/eventflow/eventflow/tools/archlint	2.020s
?   	github.com/eventflow/eventflow/tools/cmd/archlint	[no test files]
?   	github.com/eventflow/eventflow/tools/cmd/newservice	[no test files]
ok  	github.com/eventflow/eventflow/tools/newservice	1.491s
archlint: OK
```
Exit code: `0`.

## 2. `services/identity` — `go vet`, Unit Tests, `go build`, Coverage & `gofmt` (`golang:1.26-alpine`)

```text
$ docker run --rm -v c:/Users/ADMIN/OneDrive/Documents/GitHub/EvenFlow-:/src -v eventflow-gomod:/go/pkg/mod -v eventflow-gocache:/root/.cache/go-build -w /src/services/identity golang:1.26-alpine sh -c "go vet ./... && go test -count=1 ./... && go build ./... && go test -covermode=atomic -coverprofile=/tmp/cover.out ./internal/domain/... ./internal/app/... && go tool cover -func=/tmp/cover.out | tail -1 && gofmt -d ./internal/adapter/sms"
?   	github.com/eventflow/eventflow/services/identity/cmd/server	[no test files]
ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/http	0.040s
?   	github.com/eventflow/eventflow/services/identity/internal/adapter/postgres	[no test files]
?   	github.com/eventflow/eventflow/services/identity/internal/adapter/redis	[no test files]
ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/sms	0.164s
ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/smtp	0.118s
ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/telegram	0.131s
ok  	github.com/eventflow/eventflow/services/identity/internal/app	0.230s
ok  	github.com/eventflow/eventflow/services/identity/internal/config	0.013s
ok  	github.com/eventflow/eventflow/services/identity/internal/domain	0.226s
ok  	github.com/eventflow/eventflow/services/identity/internal/domain	(cached)	coverage: 96.2% of statements
ok  	github.com/eventflow/eventflow/services/identity/internal/app	0.204s	coverage: 89.8% of statements
total:											(statements)			90.8%
```
Exit code: `0`. `gofmt -d ./internal/adapter/sms` rỗng.

- **Lưu ý `-race`:** Image `golang:1.26-alpine` có `CGO_ENABLED=0` nên không bật `-race` trực tiếp trong Alpine (tương tự `docs/workflow/EV-176-turnstile-slow-lane/evidence.md`). CI (`ci.yml`) chạy `go test ./... -race -count=1` trên `ubuntu-latest`.
- **Lưu ý CRLF trên Windows:** Repo đặt `core.autocrlf=true`, nên các file `.go` có sẵn (`main.go`, `config.go`, `register.go`, `forgot_password.go`, `otp_delivery_test.go`) mang CRLF trên working tree. Không chạy `gofmt -w` trên file cũ để tránh diff toàn file.

## 3. `golangci-lint` (`golangci/golangci-lint:v2.12.2`)

Lần chạy 1 bắt được 2 warning `gocritic/ifElseChain` trên code mới ở `register.go` và `forgot_password.go`; đã refactor sang `switch`.

Lần chạy 2 sau khi sửa:
```text
$ docker run --rm -v c:/Users/ADMIN/OneDrive/Documents/GitHub/EvenFlow-:/src -v eventflow-gomod:/go/pkg/mod -v eventflow-gocache:/root/.cache/go-build -w /src/services/identity golangci/golangci-lint:v2.12.2 golangci-lint run --no-config --enable=errcheck,govet,staticcheck,unused,ineffassign,gocritic ./internal/adapter/sms/... ./internal/config/... ./internal/app/... ./cmd/server/...
cmd/server/main.go:59:16: Error return value of `db.Close` is not checked (errcheck)
	defer db.Close()
	              ^
internal/app/vneid_callback_test.go:50:18: Error return value of `conn.Close` is not checked (errcheck)
	defer conn.Close()
	                ^
cmd/server/main.go:63:3: exitAfterDefer: os.Exit will exit, and `defer db.Close()` will not run (gocritic)
		os.Exit(1)
		^
3 issues:
* errcheck: 2
* gocritic: 1
```
**Kết luận:** **0** lỗi trên toàn bộ code thêm/sửa của task EV-111. Cả 3 cảnh báo còn lại đều nằm ở dòng/file cũ không chạm tới.

## 4. Docker Compose Validation

```text
$ docker compose -f deploy/compose/docker-compose.yml config -q; Write-Output "COMPOSE_EXIT=$LASTEXITCODE"
COMPOSE_EXIT=0
```

## 5. Integration / High-load / E2E

- Không áp dụng cho unit scope này (`services/identity` SMS webhook adapter dùng `httptest.NewServer`; không đổi DB schema, Redis Lua hay RabbitMQ topology).

## 6. Sửa lỗi CI `-race` (`fix/EV-111-sms-otp-log-race`)

- **Nguyên nhân:** `captureLogs(t)` trong `services/identity/internal/app/pii_test.go` dùng `bytes.Buffer` không đồng bộ; goroutine nền ghi `slog.Error` khi SMS lỗi trong `TestRequestOTP_SMSLogCheSoVaKhongLoOTP` tranh chấp với `logs.String()`.
- **Cách sửa:** Bọc `bytes.Buffer` bằng `lockedBuffer` (`sync.Mutex`) trong `pii_test.go`; chờ log lỗi `"khong gui duoc SMS OTP"` có deadline trong `otp_delivery_test.go`; bổ sung `sync.Mutex` cho biến chia sẻ trong `httptest.NewServer` ở `webhook_test.go`.

### Xác minh thật với `-race` (`golang:1.26`)
```text
$ docker run --rm -v c:/Users/ADMIN/OneDrive/Documents/GitHub/EvenFlow-:/src -v eventflow-gomod:/go/pkg/mod -v eventflow-gocache:/root/.cache/go-build -w /src/services/identity golang:1.26 sh -c "go vet ./... && go test ./... -race -count=1 && go test ./internal/app/... ./internal/adapter/sms/... -race -count=10 && go build ./... && go test -covermode=atomic -coverprofile=/tmp/cover.out ./internal/domain/... ./internal/app/... && go tool cover -func=/tmp/cover.out | tail -1"
?   	github.com/eventflow/eventflow/services/identity/cmd/server	[no test files]
ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/http	1.171s
?   	github.com/eventflow/eventflow/services/identity/internal/adapter/postgres	[no test files]
?   	github.com/eventflow/eventflow/services/identity/internal/adapter/redis	[no test files]
ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/sms	1.210s
ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/smtp	1.161s
ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/telegram	1.175s
ok  	github.com/eventflow/eventflow/services/identity/internal/app	1.306s
ok  	github.com/eventflow/eventflow/services/identity/internal/config	1.038s
ok  	github.com/eventflow/eventflow/services/identity/internal/domain	1.414s
ok  	github.com/eventflow/eventflow/services/identity/internal/app	3.201s
ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/sms	1.477s
ok  	github.com/eventflow/eventflow/services/identity/internal/domain	0.904s	coverage: 96.2% of statements
ok  	github.com/eventflow/eventflow/services/identity/internal/app	0.208s	coverage: 89.8% of statements
total:											(statements)			90.8%
```

### `golangci-lint` & `archlint`
```text
$ golangci-lint run --no-config --enable=errcheck,govet,staticcheck,unused,ineffassign,gocritic ./internal/app/... ./internal/adapter/sms/...
internal/app/vneid_callback_test.go:50:18: Error return value of `conn.Close` is not checked (errcheck)
	defer conn.Close()
	                ^
1 issues:
* errcheck: 1
```
(0 lỗi trên các file đã sửa; 1 cảnh báo cũ tại `vneid_callback_test.go:50` ngoài phạm vi.)
```text
$ go run ./cmd/archlint -root ..
archlint: OK
```
