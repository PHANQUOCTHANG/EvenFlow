# EV-128 (event-service) — Gắn middleware `Idempotency-Key` cho route POST/PUT ghi dữ liệu (Spec)

| Thuộc tính | Chi tiết |
|---|---|
| Jira | EV-128 (mã backlog **EVF-33**, phần còn thiếu nêu ở `docs/13-tien-do-va-dinh-huong.md`) |
| Tier | Standard (Security / Reliability boundary) |
| Base Commit | `develop` @ `fc001fcc009e3d7f6f8a0b380244ab63fec20596` |
| Branch | `feature/EV-128-event-idempotency-key` |
| Business Rules | BR-O5 (Idempotency-Key TTL 24h), EV-114 (Authz trước idem, giống EV-200) |

## 1. Bối cảnh & Hiện trạng

- `libs/go/idem` đã được triển khai ở PR #57 (`feature/EV-128-idempotency-key`) và đang dùng tại `services/ticketing` và `services/payment`.
- `services/event` dùng `database/sql` + `github.com/lib/pq` (nối thẳng Postgres `:5432`, không qua PgBouncer), trong khi `libs/go/idem.PostgresStore` chỉ nhận `pgx`/`*pgxpool.Pool`.
- `services/event/cmd/server/main.go` và `services/event/internal/adapter/http/router.go` chưa import `libs/go/idem`. Toàn bộ 13 route POST/PUT ghi dữ liệu từ client qua gateway chưa được bảo vệ bởi `Idempotency-Key`.
- `deploy/scripts/demo.sh` đã gửi sẵn header `Idempotency-Key` khi gọi `POST /api/v1/events`, `POST .../tiers`, `POST .../submit`, `POST .../approve`.
- `POST /api/v1/events/{id}/image` nhận ảnh tối đa `domain.MaxEventImageBytes` = **5 MiB** (cộng overhead multipart form ~1 MiB), lớn hơn `idem.DefaultMaxBody` (1 MiB).

## 2. Tiêu chí nghiệm thu (Acceptance Criteria)

- **AC-1 (`libs/go/idem` SQLStore)**: Cung cấp `idem.NewSQLStore(db *sql.DB)` trong `libs/go/idem` tái sử dụng nguyên SQL (`beginSQL`, `peekSQL`, `completeSQL`, `abandonSQL`), cơ chế lease/ownership (`created_at`), TTL 24h và logic hash/replay từng byte của `PostgresStore`. Không thêm dependency mới vào `libs/go/go.mod`. Truyền `response` dạng `string(raw)` để tương thích `JSONB` với `lib/pq`.
- **AC-2 (Phạm vi 13 route POST/PUT của event-service)**: Toàn bộ 13 route ghi công khai/role-guarded sau đi qua `idem.Middleware`:
  1. `POST /api/v1/events`
  2. `PUT /api/v1/events/{id}`
  3. `POST /api/v1/events/{id}/image` (với `MaxBody = domain.MaxEventImageBytes + 1<<20` = 6 MiB)
  4. `POST /api/v1/events/{id}/image/presign`
  5. `POST /api/v1/events/{id}/tiers`
  6. `PUT /api/v1/events/{id}/tiers/{tierId}`
  7. `POST /api/v1/events/{id}/submit`
  8. `POST /api/v1/events/{id}/cancel`
  9. `POST /api/v1/events/{id}/approve`
  10. `POST /api/v1/events/{id}/reject`
  11. `POST /api/v1/events/{id}/publish`
  12. `POST /api/v1/events/{id}/close`
  13. `POST /api/v1/events/{id}/report`
- **AC-3 (Thứ tự Authz → Idempotency, EV-200)**: Kiểm tra danh tính và role (`h.require`) **chạy trước** `idem.Middleware`. Request thiếu danh tinh nhận `401`, sai role nhận `403` + ghi audit `ACCESS_DENIED`, không được ghi hay replay `idempotency_keys`.
- **AC-4 (Fail-closed khi chưa gắn middleware)**: Nếu `EventHandler` không được gắn `idem.Middleware` (ví dụ `db == nil`), mọi route POST/PUT ghi trả `503 Service Unavailable`, không chạy handler nghiệp vụ.
- **AC-5 (Định danh trong hash & Replay/Conflict/Mismatch)**: `idem.WithIdentity` lấy `r.Header.Get(authx.HeaderIdentityID)`:
  - Thiếu hoặc sai format `Idempotency-Key` → `400`, handler không chạy.
  - Gọi lại cùng key + cùng identity + cùng payload → trả đúng status/body cũ kèm `Idempotent-Replayed: true`, use case không chạy lại.
  - Cùng key đang xử lý → `409` + `Retry-After: 1` + `type: urn:eventflow:problem:idempotency-in-progress`.
  - Cùng key nhưng khác body hoặc khác user → `422` + `type: urn:eventflow:problem:idempotency-key-reused`.
  - Response `5xx` hoặc panic → key được xóa (abandon) để retry chạy thật.
- **AC-6 (Không ảnh hưởng route GET, health, metrics và internal callback)**: `GET /api/v1/events*`, `GET /api/v1/moderation/queue`, `GET /healthz`, `GET /readyz`, `GET /metrics`, và `/internal/v1/events/*` (callback từ `ai-worker` / CronJob, bị gateway chặn) hoạt động bình thường không cần `Idempotency-Key`.
- **AC-7 (Wiring trong `main.go`)**: `services/event/cmd/server/main.go` tạo `idem.NewSQLStore(db)` khi `db != nil`, gắn vào handler bằng `WithIdempotency(idemStore, log)` (hoặc `idem.Middleware` factory), không đổi chuỗi trace/readiness/outbox hiện có.
- **AC-8 (Frontend `apps/web/src/lib/organizer-service.ts`)**: Mọi request ghi (`POST`/`PUT`/`PATCH`/`DELETE`) trong `organizer-service.ts` tự đính kèm header `Idempotency-Key` hợp lệ (ASCII in được 1–255 ký tự); các request `GET` **không** mang `Idempotency-Key`. Key được lưu tạm trong `sessionStorage` (`ef:org:<METHOD>:<path>:<fnv1a([userId, body])>`) để retry sau `NETWORK_ERROR`/`5xx` dùng lại đúng key, retry sau `409 urn:eventflow:problem:idempotency-in-progress` theo `Retry-After` tối đa 3 lần gửi (`IN_PROGRESS_MAX_ATTEMPTS`), và xoá key sau `2xx`, lỗi `4xx` định đoạt (trừ `408`/`429`/`409 in-progress`), hoặc `AUTH_REQUIRED`.

## 3. Ranh giới (Scope)

- **In Scope**:
  - `libs/go/idem/sql.go`, `libs/go/idem/sql_test.go`, refactor helper nhỏ dùng chung với `postgres.go`.
  - `services/event/internal/adapter/http/{handler.go,router.go,auth.go}` (chỉ thêm `WithIdempotency` / `WithIdempotencyStore` / `requireIdempotent`).
  - `services/event/cmd/server/main.go`.
  - Unit tests trong `services/event/internal/adapter/http/`.
  - `apps/web/src/lib/organizer-service.ts` và `apps/web/src/lib/organizer-service.idempotency.test.ts` (bổ sung `Idempotency-Key` để không bị `400 Bad Request` từ `event-service`).
  - Hồ sơ workflow `docs/workflow/EV-128-event-idempotency-key/`.
- **Out of Scope**:
  - Thay đổi internal callback `/internal/v1/events/{id}/ai-verdict` và `/internal/v1/events/{id}/sale-reports` (được gọi bởi `services/ai-worker`, không đi qua gateway).
  - Migration DB mới (`idempotency_keys` đã có sẵn từ `migrations/0001_core.sql`).
  - Cleanup cron xoá key hết hạn.
  - Sửa `services/identity`, `services/payment`, `services/ticketing`.
