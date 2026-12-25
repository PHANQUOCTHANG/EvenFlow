# EV-128 (event-service) — Biên bản Code Review độc lập

- Reviewer: AI Senior Auditor
- Diff reviewed: working tree trên nhánh `feature/EV-128-event-idempotency-key` (từ `develop` @ `fc001fc`)
- Trạng thái: **PASS**

## 1. Checklist Bất biến EventFlow
- [x] Zero oversell (`BR-O1`) không bị suy yếu (N/A — không đụng `ticketing`/`waitingroom`)
- [x] Không sửa DB ngoài transaction; không gọi 3rd-party sync trong HTTP/DB tx
- [x] Idempotency (`BR-O5`) đảm bảo: cả 13 route POST/PUT ghi dữ liệu của `event-service` đi qua `idem.Middleware`, `WithIdentity(X-Identity-Id)`, fail-closed `503` khi `store == nil`, `/image` đặt `MaxBody = 6 MiB`
- [x] Thứ tự Authz → Idempotency (EV-200): `h.require(...)` luôn chạy trước `idem.Middleware`, request `401`/`403` không đọc/ghi/replay `idempotency_keys`
- [x] Leader fencing (`BR-Q5.1`) giữ nguyên (N/A)
- [x] Trust boundary gateway & không lộ port / secret
- [x] Structured JSON log không log PII thô; guard `if h.idemLog != nil` tránh nil pointer
- [x] Web contracts giữ nguyên: `/api/healthz` và `/api/readyz` dynamic (`C4.3`), marker `__eventflowWebReadiness__` còn nguyên trong bundle (`C4.5`), `organizer-service.ts` tuân thủ `Idempotency-Key` (`BR-O5`) và không gắn header lên `GET`
- [x] Không có `.skip`/`.only`/`.todo`/`.fixme` mới (`C4.2` PASS); coverage `domain`+`app` = `99.5%`, `idem` = `98.5%`, `event/http` = `93.2%`, `apps/web` = `96.12%` stmts / `92%` branch / `93.16%` funcs / `96.12%` lines
- [x] `archlint: OK`, không thêm dependency mới vào `go.mod`, không sửa file cấm trong `plan.md`

## 2. Findings

### BLOCKER
- Không có *(finding trước đó về `apps/web/src/lib/organizer-service.ts` thiếu `Idempotency-Key` đã được **RESOLVED** trong cùng nhánh: tự gắn & quản lý `Idempotency-Key` cho mọi `POST`/`PUT`/`PATCH`/`DELETE`, scope theo `(method, path, userId, body)`, retry `409 idempotency-in-progress` tối đa 3 lần, xoá key sau `2xx`/`4xx` định đoạt/`AUTH_REQUIRED`, kiểm chứng đủ bằng 9 test mới và `bash .github/scripts/gates.sh` C4.1–C4.5 PASS)*.

### MAJOR
- Không có.

### MINOR
- `services/event/internal/adapter/http/report_test.go:54`: còn `ineffassign` có sẵn trước task (gán `router` bị ghi đè ngay dòng 71). Không sửa trong PR này để giữ diff gọn đúng phạm vi.
- `libs/go/idem/integration_test.go`: hiện mới có integration test cho `PostgresStore` (`pgx`); có thể bổ sung test `-tags=integration` cho `SQLStore` (`lib/pq`) trong follow-up. Đã bù bằng lần kiểm chứng thực tế `lib/pq` + Postgres 16 ghi nhận trong `evidence.md`.
- `golang:1.26-alpine` không có `gcc` nên chưa chạy `-race` cục bộ; cần xác nhận check `-race` xanh trên CI khi mở PR.
