# EV-173 — Thu thập tín hiệu hành vi & thiết bị phía client cho join/hold (Spec)

| Thuộc tính | Chi tiết |
|---|---|
| Jira | EV-173 (Backlog: **EVF-100**) — 5 SP — Priority: P0 (Highest) |
| Tier | Standard (Anti-bot / Security boundary) |
| Base Commit | `develop` @ `b986447` |
| Branch | `feature/EV-173-client-signals` |
| Business Rules | BR-B1 (giải thích được quyết định qua rule R1–R7), BR-O5 (Idempotency-Key ổn định payload khi retry), EVF-15 (không log PII thô) |

## 1. Bối cảnh & Hiện trạng

- Backend `services/antibot` đã sẵn sàng nhận `signals` (`render_to_click_ms`, `mouse_moves`, `key_presses`, `scroll_events`, `has_webgl`, `webdriver`, `timezone_offset_min`, `expected_tz_offset`, `font_count`, `seat_sequence_hash`, `card_hash`) tại `services/antibot/internal/domain/signal.go` (`ParseSignals`) và chấm điểm các luật R1–R7.
- Backend `services/waitingroom` đã chuyển tiếp `signals` + `_ip` + `_ua` + `_device_fp` + `_turnstile_token` sang `antibot`.
- Tuy nhiên phía client (`apps/web`):
  - `waiting-room.tsx` vẫn gọi `joinQueue(eventId, {}, { jitter: false })` truyền object rỗng `{}`.
  - Chưa có module `apps/web/src/lib/fingerprint.ts` để thu thập tín hiệu hành vi (chuột/phím/cuộn, `render_to_click_ms`, `webdriver`/UA/WebGL/timezone/font/fingerprint) và ký digest toàn vẹn.
  - `EventActionPanel` chưa chụp tín hiệu tại thời điểm click vào phòng chờ trước khi chạy `sleepWithJitter`.
  - `CheckoutView` / `useHoldTimer` / `hold-client.ts` chưa thu thập và gửi kèm `signals` (gồm `seat_sequence_hash` cho R7) khi gọi `POST /v1/events/{eventID}/holds`.
  - `services/ticketing` chưa nhận `signals`/`turnstile_token` trong `createHoldRequest` và chưa hỗ trợ tùy chọn `BotGuard` fail-open.

## 2. Tiêu chí nghiệm thu (Acceptance Criteria)

- **AC-1 (`lib/fingerprint.ts` thu thập đủ tín hiệu hành vi & môi trường):**
  - Thu thập `mouse_moves` (`mousemove`, `pointerdown`, `touchstart`), `key_presses` (`keydown`, bỏ qua `e.repeat`), `scroll_events` (`scroll`, `wheel`).
  - Thu thập `render_to_click_ms` (thời gian từ lúc render tới lúc click; `0` khi chưa click, `>= 1` khi đã click).
  - Thu thập môi trường thiết bị: `webdriver` (`Boolean(navigator.webdriver)`), `has_webgl` (probe WebGL có cache), `timezone_offset_min` (`new Date().getTimezoneOffset()`), `font_count` (probe canvas font nhẹ có cache, `0` khi không khả dụng), `user_agent` (`navigator.userAgent`), `device_fp` (từ `getDeviceFingerprint()`).
  - Hỗ trợ tùy chọn `seat_sequence_hash` (FNV-1a 64-bit hex từ chuỗi thao tác chọn hạng vé/số lượng, tối đa 32 thao tác gần nhất).
  - Đính kèm `collected_at_ms` và digest toàn vẹn xác định `signal_hash` (+ `verifySignalHash`).
  - Toàn bộ tên trường khớp `services/antibot/internal/domain/signal.go` (`ParseSignals`).
- **AC-2 (Hiệu năng & an toàn < 10 ms):**
  - Listener gắn với `{ passive: true }`, bộ đếm số nguyên giới hạn trần `10_000`, dọn sạch khi `stop()` (không leak).
  - Probe môi trường (`has_webgl`, `font_count`) cache theo tab nên `snapshot()` chạy `< 10 ms`.
  - An toàn trên SSR (`typeof window === "undefined"`) và jsdom (không lỗi, không spam stderr).
- **AC-3 (Luồng Trang sự kiện → Phòng chờ `join`):**
  - `EventActionPanel` theo dõi tương tác từ khi mount và chụp tín hiệu ngay lúc click **trước** `sleepWithJitter` (để `render_to_click_ms` phản ánh đúng thời gian sinh học thật, không bị cộng thêm độ trễ jitter), lưu tạm vào `ef:signals:join:${eventId}` (TTL 60s, fallback RAM nếu `sessionStorage` ném lỗi).
  - `WaitingRoom` tiêu thụ & gộp snapshot chờ với tương tác trực tiếp trên trang phòng chờ rồi gọi `joinQueue(eventId, signals, { jitter: false })` — không bao giờ gửi `{}`.
  - Khi vào thẳng URL phòng chờ / reload / rejoin sau 401, `WaitingRoom` vẫn gửi snapshot `ClientSignals` hợp lệ không rỗng.
- **AC-4 (Luồng Checkout → `hold` & chuỗi chọn vé R7):**
  - `CheckoutView` theo dõi tương tác từ khi mount, ghi nhận mỗi lần đổi hạng vé/số lượng qua `recordAction("${tier.id}:${nextQty}")`, chụp `snapshot({ clicked: true, includeSeatSequence: true })` khi submit hold và truyền qua `useHoldTimer.createHold` → `requestHold`.
- **AC-5 (Ổn định body cho `Idempotency-Key` khi retry, BR-O5):**
  - Trên `hold-client.ts`, `signals` là tùy chọn trên `CreateHoldParams` (tương thích ngược: không thêm key `signals` nếu caller không truyền).
  - Khi `requestHold` tự quản lý `stableKey(keyStorage)` kèm `signals`, lưu và tái sử dụng đúng snapshot `signals` dưới `${keyStorage}:sig` qua các lần retry `AMBIGUOUS` / `409 idempotency-in-progress`, và xoá cùng `forgetKey` khi thành công hoặc lỗi 4xx định đoạt để `libs/go/idem` không trả `422 idempotency-key-reused`.
  - Ánh xạ `403` `/problems/bot-challenge` và `/problems/bot-blocked` sang `HoldClientError` type `"BOT_REJECTED"`.
- **AC-6 (Vệ sinh phiên đăng nhập):**
  - `apps/web/src/lib/session.ts` thêm `"ef:signals:"` vào `BUY_FLOW_PREFIXES` để đăng xuất / đổi user dọn sạch tín hiệu lưu tạm.
- **AC-7 (Hỗ trợ backend `services/ticketing` fail-open):**
  - `POST /v1/events/{eventID}/holds` nhận thêm tùy chọn `signals` (`map[string]any`) và `turnstile_token`.
  - Thêm interface `BotGuard` + `WithBotGuard` trong `internal/adapter/http/handler.go`, adapter `internal/adapter/antibot/client.go` (fail-open HTTP client tương tự `waitingroom`, tuân thủ hexagonal-lite), và wire tùy chọn qua `ANTIBOT_URL` trong `cmd/server/main.go`.
  - Khi `ANTIBOT_URL` không đặt: hành vi giữ nguyên 100%. Khi antibot lỗi/timeout: fail-open (cho qua). Khi challenge/block: trả `403` `/problems/bot-challenge` hoặc `/problems/bot-blocked`, không gọi `holds.Execute`.
- **AC-8 (Negative / Edge cases & E2E contract):**
  - Chịu được `sessionStorage` bị chặn, SSR (`window === undefined`), tín hiệu stash quá hạn (> 60s), `keydown` với `e.repeat = true`, dữ liệu bị sửa đổi (`verifySignalHash` trả `false`).
  - Cập nhật `tests/e2e/specs/buy-flow.spec.ts` kiểm tra cả `signals` trong request `POST /queue/join` và `POST /holds`.

## 3. Ranh giới (Scope)

- **In Scope:**
  - `apps/web/src/lib/fingerprint.ts` và `apps/web/src/lib/fingerprint.test.ts`.
  - `apps/web/src/lib/session.ts`, `apps/web/src/lib/queue-client.ts`, `apps/web/src/lib/hold-client.ts`.
  - `apps/web/src/hooks/use-hold-timer.ts`.
  - `apps/web/src/components/event/event-action-panel.tsx`, `apps/web/src/components/queue/waiting-room.tsx`, `apps/web/src/components/checkout/checkout-view.tsx`.
  - Test tích hợp mới: `waiting-room.signals.test.tsx`, `checkout-view.signals.test.tsx`.
  - `services/ticketing/internal/adapter/antibot/{client.go,client_test.go}`, `services/ticketing/internal/adapter/http/{handler.go,antibot_test.go}`, `services/ticketing/cmd/server/main.go`.
  - `tests/e2e/specs/buy-flow.spec.ts`.
  - Hồ sơ workflow `docs/workflow/EV-173-client-signals/`.
- **Out of Scope:**
  - Thay đổi logic chấm điểm R1–R7 trong `services/antibot` hoặc `services/waitingroom`.
  - Thay đổi `deploy/compose/docker-compose.yml` (không bắt buộc bật `ANTIBOT_URL` cho `ticketing` ở compose trong task này).
  - Thêm Turnstile widget UI trên trình duyệt (thuộc EV-176 / EVF-103).
  - Ký bất đối xứng / HMAC server-secret phía client (trình duyệt không thể giữ secret bí mật; dùng `signal_hash` phát hiện chỉnh sửa đường truyền/storage và `antibot` kiểm chéo server-side qua Redis/UA/IP/device_fp).
