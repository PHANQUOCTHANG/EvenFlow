# EVF-59 (EV-146) — Kế hoạch thực thi (Plan)

## 1. Thứ tự thực hiện
| Bước | Tầng / Phân hệ | Nội dung | Ràng buộc |
|---|---|---|---|
| 1 | DB Migration | Tạo `migrations/0007_waitlist.sql` (forward-only Goose) | `UNIQUE (event_id, identity_id)`, không lưu PII thô |
| 2 | `waitingroom/domain` | Tạo `waitlist.go` (entity `WaitlistEntry`, sentinel errors) | Thuần Go, 0 import hạ tầng |
| 3 | `waitingroom/app` | Tạo `waitlist.go` (`SoldOutChecker`, `WaitlistRepo`, `WaitlistService`) + `waitlist_test.go` | Không import adapter/driver DB/HTTP/Redis |
| 4 | `waitingroom/adapter` | Thêm `IsSoldOut` vào `adapter/redis/queue.go`; tạo `adapter/postgres/waitlist.go` (tái sử dụng `pgxpool` chung với `Auditor`); thêm `POST /v1/events/{eventID}/queue/waitlist` vào `adapter/http/handler.go` + `waitlist_handler_test.go`; nối dây trong `cmd/server/main.go` | Giữ nguyên signature `New`, `NewAuditorFromEnv`; không log PII |
| 5 | `gateway` | Khai báo route tường minh `POST /v1/events/{eventID}/queue/waitlist` (`Authenticated`, `PriorityNormal`) + test | Không phá vỡ `ops_routes_test.go` |
| 6 | `apps/web` | Thêm `joinWaitlist` vào `src/lib/queue-client.ts`; thêm khóa i18n `vi`/`en` vào `src/lib/i18n/messages.ts`; nối `onJoinWaitlist` và trạng thái xác nhận/lỗi vào `src/components/queue/waiting-room.tsx`; bổ sung test trong `waiting-room.test.tsx` và `queue-client.test.ts` (nếu có) | Không hard-code màu; đủ `role="status"` / `role="alert"`; không dùng `.skip`/`.only`/`.todo` |
| 7 | Gates & Review | Chạy gate thực tế, cập nhật `traceability.md`, `evidence.md`, `code-review.md` | Báo trung thực những lệnh không chạy được do môi trường |

## 2. Danh sách File thay đổi

### Thêm mới
- `migrations/0007_waitlist.sql`
- `services/waitingroom/internal/domain/waitlist.go`
- `services/waitingroom/internal/app/waitlist.go`
- `services/waitingroom/internal/app/waitlist_test.go`
- `services/waitingroom/internal/adapter/postgres/waitlist.go`
- `services/waitingroom/internal/adapter/http/waitlist_handler_test.go`
- `services/gateway/internal/proxy/waitlist_route_test.go`
- `docs/workflow/EVF-59-waitlist/{baseline,spec,plan,traceability,evidence,code-review}.md`

### Được phép sửa
- `services/waitingroom/internal/adapter/redis/queue.go`
- `services/waitingroom/internal/adapter/postgres/audit.go` (chỉ tách helper `openPoolFromEnv` nội bộ package nếu cần)
- `services/waitingroom/internal/adapter/http/handler.go`
- `services/waitingroom/cmd/server/main.go`
- `services/gateway/internal/proxy/routes.go`
- `apps/web/src/lib/queue-client.ts`
- `apps/web/src/lib/i18n/messages.ts`
- `apps/web/src/components/queue/waiting-room.tsx`
- `apps/web/src/components/queue/waiting-room.test.tsx`

### TUYỆT ĐỐI CẤM SỬA
- `services/waitingroom/internal/adapter/redis/script/*.lua`
- `services/ticketing/**` (phần `SoldOutWatcher` và `hold.lua`/`release.lua`)
- `apps/web/src/components/queue/queue-status-panel.tsx` và `queue-status-panel.test.tsx`
- `apps/web/vitest.config.ts`, `.github/scripts/gates.sh`, `.github/scripts/check-domain-coverage.sh`
- `tools/archlint/checker.go` (`legacyAppAllowlist`)
- `docs/workflow/EV-146-sold-out-signal/*`

## 3. Contracts

### HTTP Endpoint
```text
POST /v1/events/{eventID}/queue/waitlist
Headers (từ gateway):
  X-Identity-Id: <uuid>
  X-Identity-Role: <role>
  X-Identity-Verified: true
Optional Header (từ client):
  Idempotency-Key: <string>

201 Created (mới đăng ký) / 200 OK (đã đăng ký trước đó):
{
  "event_id": "<uuid>",
  "status": "WAITLISTED",
  "already_joined": false,
  "joined_at": "2026-12-21T09:00:00Z"
}

Errors (RFC 7807):
  400 Bad Request        - invalid eventID (không phải UUID)
  401 Unauthorized       - thiếu danh tính
  403 Forbidden          - type: "/problems/otp-required"
  409 Conflict           - type: "/problems/not-sold-out"
  503 Service Unavailable - type: "/problems/waitlist-unavailable" hoặc lỗi tạm thời Redis/DB
```

### Go Interfaces
```go
// domain/waitlist.go
type WaitlistEntry struct {
    EventID       string
    IdentityID    string
    JoinedAt      time.Time
    AlreadyJoined bool
}
var ErrWaitlistNotSoldOut  = errors.New(...)
var ErrWaitlistUnavailable = errors.New(...)

// app/waitlist.go
type SoldOutChecker interface {
    IsSoldOut(ctx context.Context, eventID string) (bool, error)
}
type WaitlistRepo interface {
    JoinWaitlist(ctx context.Context, eventID, identityID string) (domain.WaitlistEntry, error)
}
```

### DB Schema (`migrations/0007_waitlist.sql`)
```sql
CREATE TABLE waitlist_entries (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id    UUID NOT NULL REFERENCES events(id),
    identity_id UUID NOT NULL REFERENCES identities(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (event_id, identity_id)
);
CREATE INDEX idx_waitlist_entries_event_created
    ON waitlist_entries (event_id, created_at ASC);
```

## 4. Kế hoạch kiểm chứng (Gate theo bảng 2.2)
- [ ] Web: `bash .github/scripts/gates.sh` (hoặc từng bước lint, typecheck, test:coverage, build)
- [ ] Go: `archlint`, `go vet ./...`, `go test ./... -race -count=1`, `check-domain-coverage.sh >= 70%` (kiểm tra chạy qua Docker nếu host không có `go.exe`)
- [ ] Kiểm tra thủ công `git diff` theo checklist 9 mục bất biến tại Pha 5.
