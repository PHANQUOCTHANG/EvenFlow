# EVF-59 (EV-146) — Biên bản Code Review độc lập

- Reviewer: AI Senior Auditor
- Diff reviewed: `develop...HEAD` (working tree trên nhánh `feature/EV-146-waitlist`)
- Trạng thái: **PASS** (đã khắc phục 2 điểm MINOR về pool & integration test; còn các ghi chú phạm vi hoãn không chặn merge)

## 1. Checklist Bất biến EventFlow
- [x] Zero oversell (`BR-O1`) không bị suy yếu — **không chạm** `ticketing`, `hold.lua`, `release.lua`, `admit.lua`, `join.lua`, `status.lua`.
- [x] Không sửa DB ngoài transaction; không gọi 3rd-party sync trong HTTP/DB tx — `INSERT ... ON CONFLICT DO NOTHING` là câu lệnh SQL nguyên tử duy nhất.
- [x] Idempotency (`BR-O5`, `BR-Q6`) — đảm bảo qua `UNIQUE (event_id, identity_id)` trong `waitlist_entries` + HTTP `201`/`200` (`already_joined`), đã kiểm 10 goroutine đồng thời trên Postgres 16 thật.
- [x] Leader fencing (`BR-Q5.1`) giữ nguyên — không chạm script controller.
- [x] Trust boundary gateway & không lộ port / secret — route tường minh `POST /v1/events/{eventID}/queue/waitlist` ở `gateway` (`Authenticated`, `PriorityNormal`); `openPoolFromEnv` không log `DATABASE_URL`; `waitingroom` chỉ đọc header danh tính do gateway gắn.
- [x] Structured JSON log có `trace_id`, không log PII thô — `waitlist_entries` chỉ lưu `identity_id`; log lỗi chỉ ghi `event` và `err`.
- [x] Web contracts (`force-dynamic`, `__eventflowWebReadiness__`, không hard-code poll/countdown/hex colors, `aria-*` / `role="status"` / `role="alert"`) — giữ nguyên toàn bộ.
- [x] Trung thực với test — không có `.skip`/`.only`/`.todo`/`.fixme` mới; coverage `domain` 96.2%, `app` 98.9%, `http` 93.0%, `gateway/proxy` 97.6%.
- [x] Phạm vi file khớp chặt `plan.md` — không có file cấm sửa nào bị chạm; đã xoá binary build tạm `services/waitingroom/server`.

## 2. Findings

### BLOCKER
- Không có.

### MAJOR
- Không có.

### MINOR (đã xử lý)
1. ~~`auditMaxConns = 2` dùng chung cho Ops audit và waitlist~~ → Đã nâng lên `dbMaxConns = 6` (`MinConns = 0`) và chạy lại `test/opsaudit` (PASS 3/3).
2. ~~Chưa có integration test Postgres thật cho `WaitlistRepo.JoinWaitlist`~~ → Đã bổ sung `services/waitingroom/test/waitlist/waitlist_test.go` và xác nhận PASS trên Postgres 16 + Redis 7 thật (kèm kiểm 10 goroutine đồng thời).

### MINOR (ghi nhận / ngoài phạm vi)
1. **`services/waitingroom/internal/adapter/http/handler.go`** — Endpoint waitlist dựa trên idempotency tự nhiên (`UNIQUE (event_id, identity_id)`) thay vì bảng `idempotency_keys` (`libs/go/idem`), nhằm giữ thiết kế `waitingroom` không bắt buộc Postgres cho readiness (`AC-12`).
2. **`apps/web/src/lib/queue-client.ts`** — `Idempotency-Key` mặc định dùng `Date.now()` theo lần bấm; an toàn vì server dedup theo `(event_id, identity_id)`.
3. **Phạm vi hoãn (Out of Scope):** Đồng bộ `SOLD_OUT` từ `ticketing` sang `event` service qua RabbitMQ (`libs/go/mq/topology.go` ↔ `deploy/rabbitmq/definitions.json`) và worker gửi thông báo khi mở lại vé cho người trong waitlist.
