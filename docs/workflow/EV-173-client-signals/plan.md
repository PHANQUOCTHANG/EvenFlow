# EV-173 — Kế hoạch thực thi (Plan)

## 1. Thứ tự thực hiện

| Bước | Tầng / Phân hệ | Nội dung | Ràng buộc |
|---|---|---|---|
| 1 | `apps/web/src/lib/fingerprint.ts` + test | Tạo module thu thập tín hiệu hành vi/môi trường, FNV-1a 64-bit, `computeSignalHash`/`verifySignalHash`, `SignalTracker`, stash/consume/merge | Passive listener, cache probe, an toàn SSR/jsdom, `< 10 ms` |
| 2 | `apps/web` (`session.ts`, `queue-client.ts`, `hold-client.ts`, `use-hold-timer.ts`, components) | Nối tín hiệu vào luồng `EventActionPanel` → `WaitingRoom` (`join`) và `CheckoutView` → `useHoldTimer` → `requestHold` (`hold`); ổn định `signals` khi retry `Idempotency-Key`; ánh xạ `BOT_REJECTED` | Không truyền `{}` ở `WaitingRoom`; giữ tương thích ngược khi `requestHold` không truyền `signals`; không sửa baseline tests |
| 3 | `apps/web` integration tests mới | Thêm `waiting-room.signals.test.tsx` và `checkout-view.signals.test.tsx` | Không `.skip`/`.only`/`.todo`/`.fixme` |
| 4 | `services/ticketing` | Thêm `internal/adapter/antibot/{client.go,client_test.go}`, mở rộng `createHoldRequest` + `WithBotGuard` trong `internal/adapter/http/handler.go`, wire `ANTIBOT_URL` tùy chọn trong `cmd/server/main.go`, thêm `internal/adapter/http/antibot_test.go` | Tuân thủ hexagonal-lite (`archlint`), fail-open khi antibot lỗi/chậm, không chạm `domain/`, `port/`, `app/`, `hold.lua` |
| 5 | `tests/e2e/specs/buy-flow.spec.ts` | Bổ sung assertion kiểm tra `signals` trên `POST /queue/join` và `POST /holds` | Giữ nguyên các assertion hiện có |
| 6 | Gates & Evidence | Chạy `bash .github/scripts/gates.sh`, `archlint`, `go vet`, `go vet -tags bugrepro`, `go test`, `check-domain-coverage.sh`, ghi raw output vào `evidence.md`, cập nhật `traceability.md` | Mọi gate bắt buộc PASS thật |
| 7 | Adversarial Review & Commits | Review `git diff develop...HEAD` theo 9 bất biến EventFlow, ghi `code-review.md`, commit theo Conventional Commits tiếng Anh | Không stage `09-Quy_trinh_vibe_coding.md`, không push |

## 2. Danh sách File thay đổi

### Thêm mới
- `apps/web/src/lib/fingerprint.ts`
- `apps/web/src/lib/fingerprint.test.ts`
- `apps/web/src/components/queue/waiting-room.signals.test.tsx`
- `apps/web/src/components/checkout/checkout-view.signals.test.tsx`
- `services/ticketing/internal/adapter/antibot/client.go`
- `services/ticketing/internal/adapter/antibot/client_test.go`
- `services/ticketing/internal/adapter/http/antibot_test.go`
- `docs/workflow/EV-173-client-signals/{baseline.md,spec.md,plan.md,traceability.md,evidence.md,code-review.md}`

### Được phép sửa
- `apps/web/src/lib/session.ts`
- `apps/web/src/lib/queue-client.ts`
- `apps/web/src/lib/hold-client.ts`
- `apps/web/src/hooks/use-hold-timer.ts`
- `apps/web/src/components/event/event-action-panel.tsx`
- `apps/web/src/components/queue/waiting-room.tsx`
- `apps/web/src/components/checkout/checkout-view.tsx`
- `services/ticketing/internal/adapter/http/handler.go`
- `services/ticketing/cmd/server/main.go`
- `tests/e2e/specs/buy-flow.spec.ts`

### TUYỆT ĐỐI CẤM SỬA
- `apps/web/vitest.config.ts`, `.github/scripts/gates.sh`, `.github/scripts/check-domain-coverage.sh`, `tools/archlint/checker.go`
- Baseline tests: `apps/web/src/lib/hold-client.test.ts`, `apps/web/src/lib/hold-client.contract.test.ts`, `apps/web/src/lib/queue-client.test.ts`, `apps/web/src/lib/queue-client.contract.test.ts`, `apps/web/src/components/queue/waiting-room.test.tsx`, `apps/web/src/components/checkout/checkout-view.test.tsx`, `apps/web/src/hooks/use-hold-timer.test.tsx`
- `services/ticketing/internal/domain/*`, `services/ticketing/internal/port/*`, `services/ticketing/internal/app/*`, `services/ticketing/internal/adapter/redis/script/hold.lua`
- `deploy/compose/docker-compose.yml`, `go.work`, `*/go.mod`, `apps/web/package.json`
- `09-Quy_trinh_vibe_coding.md`

## 3. Contracts (TypeScript / HTTP / Go)

```ts
// apps/web/src/lib/fingerprint.ts
export interface ClientSignals {
  render_to_click_ms: number;
  mouse_moves: number;
  key_presses: number;
  scroll_events: number;
  webdriver: boolean;
  has_webgl: boolean;
  timezone_offset_min: number;
  font_count: number;
  user_agent: string;
  device_fp: string;
  seat_sequence_hash?: string;
  collected_at_ms: number;
  signal_hash: string;
}
```

```go
// services/ticketing/internal/adapter/http/handler.go
type BotGuard interface {
    Check(ctx context.Context, eventID, identityID string, signals map[string]any) (allow bool, challenge bool, err error)
}
const (
    ProblemBotChallenge = "/problems/bot-challenge"
    ProblemBotBlocked   = "/problems/bot-blocked"
)
type createHoldRequest struct {
    TicketTypeID   string         `json:"ticket_type_id"`
    Quantity       int            `json:"quantity"`
    TurnstileToken string         `json:"turnstile_token,omitempty"`
    Signals        map[string]any `json:"signals,omitempty"`
}
```

## 4. Kế hoạch kiểm chứng (Gate theo bảng 2.2)

- [ ] `bash .github/scripts/gates.sh` (`apps/web` C4.1–C4.5)
- [ ] `cd tools; go vet ./...; go test -count=1 ./...; go run ./cmd/archlint -root ..`
- [ ] `cd services/ticketing; go vet ./...; go vet -tags bugrepro ./internal/...; go test -count=1 ./...`
- [ ] `bash .github/scripts/check-domain-coverage.sh services/ticketing 70`
- [ ] `cd services/ticketing; golangci-lint run ./...` (nếu đã cài)
- [ ] `cd services/antibot; go test -count=1 ./...`
- [ ] `cd services/waitingroom; go test -count=1 ./...`
