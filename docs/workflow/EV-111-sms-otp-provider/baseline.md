# [EV-111] — Baseline (Trạng thái trước khi thay đổi)

- Ngày chụp: 2026-12-23
- Base branch / commit: `develop` @ `30529a7` (`Merge pull request #142 from PHANQUOCTHANG/feature/EV-185-assistant-real-api`)
- Nhánh mới: `feature/EV-111-sms-otp-provider`
- Phân hệ / loại task (theo bảng 2.2 của `09-Quy_trinh_vibe_coding.md`): **Go service thường** (`services/identity`)
- Working tree: sạch (ngoài file hướng dẫn cục bộ untracked `09-Quy_trinh_vibe_coding.md` — tuyệt đối không sửa/commit)
- Hồ sơ lịch sử: `docs/workflow/EV-111-otp-verified-gate/` (không sửa/ghi đè)

## 1. Kết quả chạy test hiện tại

### 1.1 `tools` (`go vet`, unit tests, `archlint`)
- Lệnh (qua Docker `golang:1.26-alpine` vì máy Windows không cài `go` trên PATH):
  ```text
  docker run --rm -v "${PWD}:/src" -w /src/tools golang:1.26-alpine sh -c "go vet ./... && go test -count=1 ./... && go run ./cmd/archlint -root .."
  ```
- Kết quả:
  ```text
  ok  	github.com/eventflow/eventflow/tools/archlint	8.928s
  ?   	github.com/eventflow/eventflow/tools/cmd/archlint	[no test files]
  ?   	github.com/eventflow/eventflow/tools/cmd/newservice	[no test files]
  ok  	github.com/eventflow/eventflow/tools/newservice	16.751s
  archlint: OK
  ```

### 1.2 `services/identity` (`go vet`, unit tests)
- Lệnh:
  ```text
  docker run --rm -v "${PWD}:/src" -w /src/services/identity golang:1.26-alpine sh -c "go vet ./... && go test -count=1 ./..."
  ```
- Kết quả:
  ```text
  ?   	github.com/eventflow/eventflow/services/identity/cmd/server	[no test files]
  ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/http	0.026s
  ?   	github.com/eventflow/eventflow/services/identity/internal/adapter/postgres	[no test files]
  ?   	github.com/eventflow/eventflow/services/identity/internal/adapter/redis	[no test files]
  ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/smtp	0.049s
  ok  	github.com/eventflow/eventflow/services/identity/internal/adapter/telegram	0.077s
  ok  	github.com/eventflow/eventflow/services/identity/internal/app	0.103s
  ok  	github.com/eventflow/eventflow/services/identity/internal/config	0.007s
  ok  	github.com/eventflow/eventflow/services/identity/internal/domain	0.231s
  ```
- Nhận định: Toàn bộ 6 package có unit test (`http`, `smtp`, `telegram`, `app`, `config`, `domain`) đều PASS; `archlint: OK`. Mọi test fail sau này là lỗi hồi quy.
- Lưu ý `-race`: Image `golang:1.26-alpine` có `CGO_ENABLED=0` nên không chạy được `-race` trực tiếp trong Alpine (tương tự `docs/workflow/EV-176-turnstile-slow-lane/evidence.md`). Dùng `go test -count=1 ./...` và coverage `-covermode=atomic`.

## 2. Test / Gate có thể bị ảnh hưởng

| File / Suite | Mục tiêu assert | Ràng buộc |
|---|---|---|
| `services/identity/internal/config/config_test.go` | Dev defaults & production fail-fast cho JWT/PII | Không được làm gãy |
| `services/identity/internal/app/register_test.go` | RequestOTP / VerifyOTP / rate limit / `otp_verified_at` | Không được làm gãy |
| `services/identity/internal/app/forgot_password_test.go` | RequestResetOTP / ResetPassword / rate limit | Không được làm gãy |
| `services/identity/internal/app/otp_delivery_test.go` | Best-effort email OTP & kiểm tra SĐT hợp lệ | Không được làm gãy |
| `services/identity/internal/app/pii_test.go` | OTP & SĐT không lọt vào log; `DevOTPSink` | Không được làm gãy |
| `tools/cmd/archlint` | Hexagonal-lite dependency rules | Không thêm file mới vào `legacyAppAllowlist` |

## 3. Ngưỡng bắt buộc

- Go `internal/domain/` + `internal/app/` (`services/identity`): ≥ 70%
- `archlint`: `OK`
- `golangci-lint`: 0 lỗi trên code thêm/sửa
- `gofmt -d`: rỗng trên file Go thêm/sửa
- `docker compose -f deploy/compose/docker-compose.yml config -q`: exit 0
