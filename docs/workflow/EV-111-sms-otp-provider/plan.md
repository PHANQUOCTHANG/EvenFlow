# [EV-111] — Kế hoạch thực thi (Plan)

## 1. Thứ tự thực hiện

| Bước | Tầng / Phân hệ | Nội dung | Ràng buộc |
|---|---|---|---|
| 1 | Git & Workflow | Tạo nhánh `feature/EV-111-sms-otp-provider`, viết `baseline.md`, `spec.md`, `plan.md` | Không sửa `docs/workflow/EV-111-otp-verified-gate/` hay `09-Quy_trinh_vibe_coding.md` |
| 2 | Config | Thêm `SMSProvider`, `SMSWebhookURL`, `SMSAPIKey`, `SMSWebhookEnabled()`, validate fail-fast + unit test | Giữ nguyên toàn bộ behavior JWT/PII/SMTP hiện có |
| 3 | Adapter (`internal/adapter/sms`) | Tạo `WebhookNotifier` triển khai `domain.OTPNotifier`, `ForPurpose`, circuit breaker, metrics, unit test | Không lộ OTP, SĐT thô, API key trong lỗi; giới hạn đọc response body |
| 4 | App & Wiring | Thêm `WithSMSNotifier` / `WithResetSMSNotifier` trong `register.go` / `forgot_password.go`, nối trong `cmd/server/main.go`, cập nhật `docker-compose.yml` & `.env.example`, thêm unit test | Giữ nguyên chữ ký `NewRegisterUseCase`/`NewForgotPasswordUseCase`; không log OTP/PII thô; fallback Telegram/dev nguyên vẹn |
| 5 | Gates & Evidence | Chạy `archlint`, `go vet`, `go test`, `go build`, coverage ≥ 70%, `gofmt -d`, `golangci-lint`, `docker compose config -q`; lưu raw log vào `evidence.md` & cập nhật `traceability.md` | Không skip test, không nới assertion |
| 6 | Review & Commit | Rà soát `git diff develop...HEAD` theo 9 bất biến EventFlow, ghi `code-review.md`, commit Conventional Commits tiếng Anh | Không push thẳng `develop`/`main`, không stage `09-Quy_trinh_vibe_coding.md` |

## 2. Danh sách File thay đổi

### Thêm mới
- `services/identity/internal/adapter/sms/webhook.go`
- `services/identity/internal/adapter/sms/webhook_test.go`
- `docs/workflow/EV-111-sms-otp-provider/{baseline,spec,plan,traceability,evidence,code-review}.md`

### Được phép sửa
- `services/identity/internal/config/config.go`
- `services/identity/internal/config/config_test.go`
- `services/identity/internal/app/register.go`
- `services/identity/internal/app/forgot_password.go`
- `services/identity/internal/app/otp_delivery_test.go`
- `services/identity/cmd/server/main.go`
- `deploy/compose/docker-compose.yml`
- `.env.example`

### TUYỆT ĐỐI CẤM SỬA
- `tools/archlint/checker.go` (`legacyAppAllowlist`)
- `services/identity/internal/app/register_test.go`, `forgot_password_test.go`, `pii_test.go` (giữ làm test baseline)
- `services/notification/**`, `apps/web/**`, `deploy/k8s/**`
- `docs/workflow/EV-111-otp-verified-gate/**`
- `09-Quy_trinh_vibe_coding.md`

## 3. Contracts (API / Interfaces / Webhook Payload)

```text
// Environment Variables (services/identity):
SMS_PROVIDER    = "" | "none" | "mock" | "webhook" ("" + SMS_WEBHOOK_URL != "" => "webhook")
SMS_WEBHOOK_URL = "http(s)://..." (bắt buộc khi SMS_PROVIDER=webhook)
SMS_API_KEY     = optional Bearer token

// Adapter Interface:
services/identity/internal/adapter/sms.WebhookNotifier implements domain.OTPNotifier
  - NewWebhookNotifier(endpointURL, apiKey string) *WebhookNotifier
  - (s *WebhookNotifier) SendOTP(ctx context.Context, to, otp string) error
  - (s *WebhookNotifier) ForPurpose(purpose Purpose) domain.OTPNotifier

// Webhook HTTP Contract (khớp services/notification/internal/adapter/sender/sms.go):
POST <SMS_WEBHOOK_URL>
Content-Type: application/json
Authorization: Bearer <SMS_API_KEY>   // chỉ gửi khi SMS_API_KEY != ""
Body:
{
  "to": "84xxxxxxxxx",
  "message": "EventFlow: Ma OTP ... Co hieu luc trong 5 phut. ..."
}

// App Options:
app.WithSMSNotifier(n domain.OTPNotifier) app.RegisterOption
app.WithResetSMSNotifier(n domain.OTPNotifier) app.ForgotPasswordOption
```

## 4. Kế hoạch kiểm chứng (Gate theo bảng 2.2)

- [ ] `tools`: `go vet ./...`, `go test -count=1 ./...`, `go run ./cmd/archlint -root ..`
- [ ] `services/identity`: `go vet ./...`, `go test -v -count=1 ./...`, `go build ./...`
- [ ] `services/identity`: coverage `internal/domain` + `internal/app` ≥ 70% (`-covermode=atomic`)
- [ ] `gofmt -d` rỗng trên toàn bộ file Go thêm/sửa
- [ ] `golangci-lint` (v2.12.2) sạch trên `./internal/adapter/sms/... ./internal/config/... ./internal/app/... ./cmd/server/...`
- [ ] `docker compose -f deploy/compose/docker-compose.yml config -q`
