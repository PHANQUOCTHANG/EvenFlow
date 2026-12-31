# [EV-111] — Nối SMS provider thật cho OTP đăng ký và quên mật khẩu (Spec)

| Thuộc tính | Chi tiết |
|---|---|
| Jira | EV-111 (Backlog: **EVF-11**, bảo mật **EVF-15**) |
| Tier | **Standard / Security (Auth & PII)** |
| Base Commit | `develop` @ `30529a7` |
| Branch | `feature/EV-111-sms-otp-provider` |
| Business Rules | **BR-Q3** (OTP xác thực trước khi xếp hàng), **EVF-15** (bảo vệ PII, không log SĐT/OTP/bí mật thô) |

> Hồ sơ lịch sử của phần ghi `otp_verified_at` và chặn tại waitingroom nằm ở `docs/workflow/EV-111-otp-verified-gate/` (không sửa đổi). Thư mục này ghi lại phần nối SMS webhook provider cho OTP trong `services/identity`.

## 1. Bối cảnh & Hiện trạng

- `identities.otp_verified_at` đã được ghi khi verify và `waitingroom` đã chặn người dùng chưa verify (`403 /problems/otp-required`).
- `services/notification` đã có webhook SMS adapter (`internal/adapter/sender/sms.go`) dùng `httpx.CircuitBreaker` và contract JSON `{ "to", "message" }`.
- Riêng `services/identity` (`internal/app/register.go` và `internal/app/forgot_password.go`) hiện chỉ gửi OTP qua email (SMTP) hoặc Telegram bot (đọc OTP từ Redis) / `DevOTPSink` ở môi trường dev — chưa có SMS OTP provider thật khi nhận định danh là số điện thoại.

## 2. Tiêu chí nghiệm thu (Acceptance Criteria)

- **AC-1 (Config & Fail-Fast)**:
  - `services/identity/internal/config` nạp `SMS_PROVIDER`, `SMS_WEBHOOK_URL`, `SMS_API_KEY`.
  - Chế độ hợp lệ: rỗng / `none` / `mock` (tắt SMS webhook, trừ khi `SMS_PROVIDER==""` và `SMS_WEBHOOK_URL != ""` thì tự động bật `webhook` tương tự `SMTP_HOST`), hoặc `webhook` (bắt buộc `SMS_WEBHOOK_URL` hợp lệ với scheme `http://` hoặc `https://` và có `Host`).
  - `SMS_PROVIDER` không hỗ trợ, `SMS_PROVIDER=webhook` nhưng thiếu `SMS_WEBHOOK_URL`, hoặc URL sai định dạng phải `panic` (fail-fast) khi `config.Load()`.
- **AC-2 (Webhook SMS Adapter)**:
  - Tạo package `services/identity/internal/adapter/sms` hiện thực `domain.OTPNotifier`.
  - Gửi `POST` JSON `{ "to": "<84xxxxxxxxx>", "message": "<thong diep tieng Viet khong dau>" }`, `Content-Type: application/json`, optional `Authorization: Bearer <SMS_API_KEY>`, HTTP timeout `5s`.
  - Bọc `httpx.NewCircuitBreaker` (`Name: "sms_otp_webhook"`, `FailureThreshold: 5`, `OpenTimeout: 15s`, `HalfOpenMaxRequests: 2`) và ghi metric `otelx.RecordCircuitState`/`otelx.RecordCircuitTrip("identity", ...)`.
  - Hỗ trợ thông điệp theo mục đích (`PurposeRegister`, `PurposeResetPassword`, mặc định `PurposeDefault`) dùng chung client và circuit breaker qua `ForPurpose(purpose)`.
  - Từ chối SĐT không hợp lệ, OTP rỗng, hoặc endpoint rỗng mà **không** gọi HTTP.
  - Phản hồi non-2xx trả lỗi chứa mã status, không làm lộ OTP, SĐT thô, API key hay body phản hồi.
- **AC-3 (Dispatch SMS ở Register & Forgot-Password)**:
  - `RegisterUseCase.RequestOTP` và `ForgotPasswordUseCase.RequestResetOTP` hỗ trợ option `WithSMSNotifier(domain.OTPNotifier)` và `WithResetSMSNotifier(domain.OTPNotifier)`.
  - Khi identifier là SĐT và `smsNotifier != nil`: chuẩn hoá qua `pii.NormalizePhoneVN`, log SĐT đã che (không log OTP), gửi bất đồng bộ trong goroutine với timeout `10s`.
  - Gửi best-effort: lỗi SMS chỉ ghi log (qua redaction), không làm hỏng HTTP request và OTP vẫn nằm trong Redis.
- **AC-4 (Tương thích ngược & Fallback)**:
  - Khi `smsNotifier == nil`, SĐT giữ nguyên luồng cũ (`DevOTPSink` ở non-production, Telegram bot đọc Redis ở production).
  - Luồng OTP email và toàn bộ constructor/test cũ không thay đổi chữ ký và không bị gãy.
- **AC-5 (An toàn PII & Độ bền)**:
  - Không log SĐT thô, OTP, hay `SMS_API_KEY` (đi qua `pii.NewRedactingHandler`); lỗi không chứa dữ liệu nhạy cảm.
  - Circuit breaker mở sau 5 lỗi liên tiếp và ngừng gọi webhook khi đang mở (`httpx.ErrCircuitOpen`).
- **AC-6 (Kiến trúc & Quality Gates)**:
  - `archlint: OK` (không thêm file vào `legacyAppAllowlist`).
  - `go vet`, `go test -count=1`, `go build`, `domain/`+`app/` coverage ≥ 70%, `gofmt -d` rỗng, `golangci-lint` sạch trên package thay đổi, `docker compose -f deploy/compose/docker-compose.yml config -q` PASS.

## 3. Ranh giới (Scope)

- **In Scope**:
  - `services/identity/internal/config/config.go` & `config_test.go`
  - `services/identity/internal/adapter/sms/webhook.go` & `webhook_test.go`
  - `services/identity/internal/app/register.go`, `forgot_password.go`, `otp_delivery_test.go`
  - `services/identity/cmd/server/main.go`
  - `deploy/compose/docker-compose.yml` (thêm biến env optional cho `identity`)
  - `.env.example` (ghi chú biến SMS optional)
  - Hồ sơ `docs/workflow/EV-111-sms-otp-provider/*`
- **Out of Scope**:
  - `deploy/k8s/**`
  - `services/notification/**`
  - `apps/web/**`
  - `tools/archlint/checker.go` (`legacyAppAllowlist`)
  - `docs/workflow/EV-111-otp-verified-gate/**`
  - `09-Quy_trinh_vibe_coding.md`
