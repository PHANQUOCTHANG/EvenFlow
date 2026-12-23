# [EV-111] — Biên bản Code Review độc lập

- Reviewer: AI Senior Auditor
- Diff reviewed: `develop...HEAD` (nhánh `feature/EV-111-sms-otp-provider`)
- Trạng thái: **PASS**

## 1. Checklist Bất biến EventFlow

- [x] Zero oversell (`BR-O1`) không bị suy yếu (N/A — không chạm `ticketing`/`waitingroom`/Lua)
- [x] Không sửa DB ngoài transaction; không gọi 3rd-party sync trong HTTP/DB tx (SMS gửi trong goroutine sau khi lưu OTP vào Redis, timeout `10s`, HTTP client timeout `5s`)
- [x] Idempotency (`BR-O5`, `BR-O6`, `BR-O7`) đảm bảo (N/A cho luồng tồn kho/thanh toán; rate limit OTP `3/5m` và khoá Redis giữ nguyên)
- [x] Leader fencing (`BR-Q5.1`) giữ nguyên (N/A)
- [x] Trust boundary gateway & không lộ port / secret (`SMS_WEBHOOK_URL` validate scheme `http`/`https` và `Host`; `SMS_API_KEY` chỉ gắn header `Authorization: Bearer`, không log, không hard-code secret; `docker-compose.yml` giữ mặc định rỗng)
- [x] Structured JSON log có `trace_id`, không log PII thô (`pii.NormalizePhoneVN` chuẩn hoá trước khi log; `pii.NewRedactingHandler` che `phone` thành `8********78`; OTP không bao giờ đi qua log; lỗi `sms.WebhookNotifier` không chứa SĐT thô, OTP, API key hay response body)
- [x] AI guardrails (`BR-A1..A7`) / Web contracts (`force-dynamic`, `__eventflowWebReadiness__`) giữ nguyên (N/A)
- [x] Không có `.skip`/`.only`/`.todo`/`.fixme` mới; không hạ coverage (`internal/domain` + `internal/app` = **90.8%**, ngưỡng ≥ 70%)
- [x] Đúng phạm vi `plan.md`: không chạm `tools/archlint/checker.go`, `deploy/k8s/**`, `services/notification/**`, `apps/web/**`, `docs/workflow/EV-111-otp-verified-gate/**`, hay `09-Quy_trinh_vibe_coding.md`

## 2. Findings

### BLOCKER
- Không có.

### MAJOR
- Không có.

### MINOR
- `services/identity/cmd/server/main.go:59,63` & `services/identity/internal/app/vneid_callback_test.go:50`: 3 cảnh báo `golangci-lint` tồn tại từ trước ngoài phạm vi EV-111; giữ nguyên để tránh diff ngoài scope.
- `services/identity/internal/app/register.go` & `forgot_password.go`: Goroutine gửi SMS best-effort dùng pattern giống luồng email SMTP hiện có (không await khi shutdown); đã giới hạn timeout `10s` (context) và `5s` (HTTP client) + circuit breaker.
- Môi trường Alpine (`golang:1.26-alpine`) đặt `CGO_ENABLED=0` nên chưa chạy được `-race` cục bộ; CI trên `ubuntu-latest` sẽ chạy `-race`.
