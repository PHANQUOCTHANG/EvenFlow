# EV-176 — Kế hoạch thực thi (Plan)

## 1. Thứ tự thực hiện

| Bước | Tầng / Phân hệ | Nội dung | Ràng buộc |
|---|---|---|---|
| 1 | `services/waitingroom/internal/adapter/antibot` | Đọc `slow_lane` trong `Client.Check`, cập nhật test & thêm `TestCheck_ReadsSlowLane` | Fail-open giữ `(true, false, false, err)` |
| 2 | `services/waitingroom/internal/adapter/redis` | Cập nhật `join.lua`, `shuffle.lua`, `queue.go` (`JoinWithLane`) + integration test `slowlane_test.go` | Giữ `leader_epoch` fencing (`BR-Q5.1`) và idempotent `shuffled` (`BR-Q1`) |
| 3 | `services/waitingroom/internal/adapter/http` + `cmd/server` | Cập nhật `BotGuard`, thêm `SlowLaneQueueStore`, trả RFC 7807 `/problems/bot-challenge` & `/problems/bot-blocked`, không lộ `slow_lane` ra HTTP | Không log PII (`EVF-15`), giữ tương thích `QueueStore` |
| 4 | `apps/web/src/lib` | Thêm `turnstile.ts` + test, cập nhật `session.ts`, `i18n/messages.ts`, `queue-client.ts` + test | Key i18n chỉ gồm dấu chấm, không gửi `turnstile_token` rỗng |
| 5 | `apps/web/src/components` + config | Thêm `turnstile-widget.tsx` + test, tích hợp `event-action-panel.tsx` & `waiting-room.tsx` + test, cập nhật `.env.example` & `web.Dockerfile` | Không render thừa khi thiếu site key, giữ nguyên lỗi 403 chung |
| 6 | Verification & Review | Chạy gate (`archlint`, `go vet`, `go test -race`, coverage, `gates.sh`), cập nhật `traceability.md`, `evidence.md`, `code-review.md` | Không `.skip`/`.only`/`.todo`/`.fixme`, không hạ coverage |

## 2. Danh sách File thay đổi

### Thêm mới
- `services/waitingroom/internal/adapter/http/antibot_test.go`
- `services/waitingroom/test/queuelifecycle/slowlane_test.go`
- `apps/web/src/lib/turnstile.ts`
- `apps/web/src/lib/turnstile.test.ts`
- `apps/web/src/components/queue/turnstile-widget.tsx`
- `apps/web/src/components/queue/turnstile-widget.test.tsx`
- `apps/web/src/components/queue/waiting-room.turnstile.test.tsx`
- `docs/workflow/EV-176-turnstile-slow-lane/{baseline,spec,plan,traceability,evidence,code-review}.md`

### Được phép sửa
- `services/waitingroom/internal/adapter/antibot/client.go`
- `services/waitingroom/internal/adapter/antibot/client_test.go`
- `services/waitingroom/internal/adapter/redis/script/join.lua`
- `services/waitingroom/internal/adapter/redis/script/shuffle.lua`
- `services/waitingroom/internal/adapter/redis/queue.go`
- `services/waitingroom/internal/adapter/http/handler.go`
- `services/waitingroom/internal/adapter/http/status_stream_test.go`
- `services/waitingroom/cmd/server/main.go`
- `apps/web/src/lib/session.ts`
- `apps/web/src/lib/i18n/messages.ts`
- `apps/web/src/lib/queue-client.ts`
- `apps/web/src/lib/queue-client.test.ts`
- `apps/web/src/components/event/event-action-panel.tsx`
- `apps/web/src/components/queue/waiting-room.tsx`
- `apps/web/.env.example`
- `deploy/docker/web.Dockerfile`

### TUYỆT ĐỐI CẤM SỬA
- `services/antibot/**` (server-side Turnstile verification đã hoàn tất)
- `services/ticketing/**`, `services/gateway/**`
- `apps/web/vitest.config.ts`, `.github/scripts/gates.sh`, `.github/scripts/check-domain-coverage.sh`
- `tools/archlint/checker.go` (`legacyAppAllowlist`)
- `apps/web/src/components/queue/waiting-room.wp2.test.tsx`, `waiting-room.edges.test.tsx`, `event-action-panel.test.tsx`
- `09-Quy_trinh_vibe_coding.md` (untracked, không stage/commit)

## 3. Contracts

```text
// Waitingroom <-> Antibot client
Check(ctx, eventID, identityID, signals) (allow bool, challenge bool, slowLane bool, err error)
Fail-open: (true, false, false, err)

// Waitingroom HTTP RFC 7807 (HTTP 403)
ProblemBotChallenge = "/problems/bot-challenge"
ProblemBotBlocked   = "/problems/bot-blocked"

// Waitingroom Redis Lua scoring lanes
Normal lottery (pre-T0, shuffled): 1 .. M
Normal FIFO (post-T0):             1_000_000_000_000 + seq
Slow-lane lottery (pre-T0):        2_000_000_000_000 + i
Slow-lane FIFO (post-T0):          3_000_000_000_000 + seq

// Waitingroom HTTP join request / response (shadow slow_lane NOT exposed)
POST /v1/events/{eventID}/queue/join
Body: { "signals": { ... }, "turnstile_token"?: "..." }
Header (optional fallback): X-Turnstile-Token

// Web queue-client
QueueErrorCode += "BOT_CHALLENGE" | "BOT_BLOCKED"
joinQueue(eventId, signals, { jitter?: boolean, signal?: AbortSignal, turnstileToken?: string })

// Web storage prefix (cleared on clearSession({ buyFlow: true }))
TURNSTILE_TOKEN_PREFIX = "ef:turnstile:join:"
```

## 4. Kế hoạch kiểm chứng (Gate theo bảng 2.2)

- [ ] `tools`: `go vet ./...`, `go test -race -count=1 ./...`, `go run ./cmd/archlint -root ..`
- [ ] `services/waitingroom`: `go vet ./...`, `go vet -tags bugrepro ./internal/...`, `go test ./... -race -count=1`, `check-domain-coverage.sh >= 70%`, `golangci-lint run ./...`
- [ ] `services/waitingroom`: integration compile/run `test/queuelifecycle`
- [ ] `services/antibot`: `go vet ./...`, `go test ./... -race -count=1`
- [ ] `apps/web`: `bash .github/scripts/gates.sh` (C4.1–C4.5)
