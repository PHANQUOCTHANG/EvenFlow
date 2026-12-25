# EV-173 — Biên bản Code Review độc lập

- Reviewer: AI Senior Auditor
- Diff reviewed: `develop...HEAD` (working tree diff trên nhánh `feature/EV-173-client-signals`)
- Trạng thái: **PASS** (0 BLOCKER, 0 MAJOR, 2 MINOR ghi nhận)

## 1. Checklist Bất biến EventFlow

- [x] Zero oversell (`BR-O1`) không bị suy yếu: không chạm `hold.lua`, `domain/`, `port/`, `app/`, Postgres constraints hay reconciler. `BotGuard` chạy trước `holds.Execute`.
- [x] Không sửa DB ngoài transaction; không gọi 3rd-party sync trong DB tx: lời gọi `antibot` HTTP đặt ngoài DB tx và có timeout ngắn (`100ms`, default `20ms`) + fail-open.
- [x] Idempotency (`BR-O5`, `BR-O6`, `BR-O7`) đảm bảo: `hold-client.ts` lưu kèm `signals` dưới `${keyStorage}:sig` để retry dùng lại đúng byte JSON cùng `Idempotency-Key`, và xoá cùng `forgetKey` sau khi thành công hoặc gặp lỗi 4xx định đoạt.
- [x] Leader fencing (`BR-Q5.1`): N/A (không chạm `waitingroom-controller` hay script Redis Lua).
- [x] Trust boundary gateway & không lộ port / secret: `ticketing` ghi đè `_ip`, `_ua`, `_device_fp` từ header do gateway/server cấp sau khi copy `req.Signals`; không thêm secret vào client bundle.
- [x] Structured JSON log có `trace_id`, không log PII thô: chỉ log `err` khi antibot lỗi, không ghi `device_fp` hay payload tín hiệu ra log.
- [x] Web contracts (`force-dynamic`, `__eventflowWebReadiness__`, server-driven countdown/poll, jitter trước join): `gates.sh` C4.3 và C4.5 đều PASS; `EventActionPanel` chụp tín hiệu **trước** `sleepWithJitter`, không thay đổi cơ chế jitter hay `poll_after_ms`.
- [x] Không có `.skip`/`.only`/`.todo`/`.fixme` mới; không hạ coverage: C4.2 PASS; `apps/web` đạt 96.08% lines/stmts, 91.63% branches, 93.44% functions; `services/ticketing` domain+app đạt 99.1%.
- [x] Phạm vi file khớp `plan.md`: không sửa bất kỳ baseline test hay file cấm sửa nào; `09-Quy_trinh_vibe_coding.md` được giữ nguyên untracked.

## 2. Findings

### BLOCKER
- Không có.

### MAJOR
- Không có.

### MINOR
1. `services/ticketing/internal/adapter/http/handler.go` — nếu client gửi khoá `"_turnstile_token"` trong `req.Signals` nhưng để trống `req.TurnstileToken` và `X-Turnstile-Token`, giá trị cũ trong `req.Signals` vẫn được copy sang `sig` (giống pattern hiện có ở `services/waitingroom/internal/adapter/http/handler.go`). Hướng cải thiện sau này: `delete(sig, "_turnstile_token")` trước khi đọc `req.TurnstileToken` và header `X-Turnstile-Token` ở cả `waitingroom` lẫn `ticketing`.
2. `apps/web/src/lib/fingerprint.ts` — `signal_hash` là FNV-1a 64-bit integrity digest phía client (không phải HMAC secret do trình duyệt không giữ được secret). Dùng để phát hiện chỉnh sửa đường truyền/storage; server vẫn kiểm chéo hành vi qua Redis, UA, IP và `device_fp` (đã ghi rõ trong `spec.md`).
