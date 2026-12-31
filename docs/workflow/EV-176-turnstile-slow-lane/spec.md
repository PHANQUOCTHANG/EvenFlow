# EV-176 — Tích hợp Cloudflare Turnstile (Join & Challenge) và xử lý Slow-Lane (Spec)

| Thuộc tính | Chi tiết |
|---|---|
| Jira | EV-176 (Backlog: **EVF-103**) — 3 SP — Priority: P1 |
| Tier | Critical / High-concurrency (Anti-bot + Waiting Room) |
| Base Commit | `develop` @ `9618704` |
| Branch | `feature/EV-176-turnstile-slow-lane` |
| Business Rules | BR-B1, BR-B2, BR-Q1, BR-Q2, BR-Q3, BR-Q5.1, EVF-15 |

## 1. Bối cảnh & Hiện trạng

- **Backend `services/antibot`:** Đã verify Turnstile server-side trong `internal/app/evaluate_join.go` (chỉ chấp nhận verify khi `score` nằm trong `[ChallengeScoreMin, SlowLaneScoreMin)` và `turnstile_token != ""`), trả JSON gồm `allow`, `challenge`, `slow_lane`, `action`, `raw_action`, `score`, `fired_rules`.
- **Backend `services/waitingroom`:**
  - `internal/adapter/http/handler.go` đã chuyển `_turnstile_token` (từ `turnstile_token` trong JSON body hoặc header `X-Turnstile-Token`) sang `antibot`.
  - Tuy nhiên `handler.go` đang trả HTTP `403` chung chung (không có RFC 7807 `type` riêng) nên phía Web không phân biệt được `challenge` (cần bật Turnstile) với `block` (bị chặn hẳn).
  - `internal/adapter/antibot/client.go` chỉ đọc `allow` và `challenge`, bỏ qua `slow_lane` nên luồng shadow slow-lane (`0.60–0.85`) chưa được áp dụng khi xếp hàng.
- **Frontend `apps/web`:** Chưa có widget Turnstile, chưa có loader/helper quản lý token Turnstile, chưa gắn Turnstile ở bước join và chưa có luồng bật thử thách khi nhận phản hồi challenge.

## 2. Tiêu chí nghiệm thu (Acceptance Criteria)

- **AC-1 (Waitingroom Antibot Client `slow_lane`):**
  - `services/waitingroom/internal/adapter/antibot/client.go` giải mã thêm trường `slow_lane` từ `POST /internal/v1/antibot/evaluate` cùng với `allow` và `challenge`.
  - Khi antibot lỗi/timeout/HTTP != 200/body hỏng, fail-open trả về `(allow=true, challenge=false, slowLane=false, err)`.
- **AC-2 (Waitingroom RFC 7807 Problem Types):**
  - `POST /v1/events/{eventID}/queue/join` trả HTTP `403` với `type: "/problems/bot-challenge"` khi `challenge=true` và `type: "/problems/bot-blocked"` khi `!allow` (đồng bộ với `services/ticketing`), không gọi `store.Join`.
- **AC-3 (Waitingroom Shadow `slow_lane` Queueing):**
  - Khi `slow_lane=true` (và `allow=true`), `waitingroom` ghi danh khách vào làn chậm shadow qua `JoinWithLane(..., true)`:
    - Trước T0: vẫn vào `lobby` (trả `LOBBY`, `rank=-1`, giống hệt người thường) và đánh dấu token trong `wr:{ev}:slow`; tại T0 `shuffle.lua` xếp người thường vào `1..M` và người slow-lane vào `2e12+1..2e12+S` (giữ nguyên kiểm tra `leader_epoch` fencing `BR-Q5.1` và idempotent `shuffled` `BR-Q1`).
    - Sau T0: xếp với score `3e12+seq` (đứng sau toàn bộ lottery `1..M`, FIFO thường `1e12+seq`, và slow-lane trước T0 `2e12+i`).
    - Phản hồi HTTP 200 giống hệt join thường (tuyệt đối không lộ `slow_lane` ra client); log server có cấu trúc ghi `event` + `slow_lane=true` không chứa PII (`EVF-15`).
    - Join lại idempotent (`BR-Q3`) giữ nguyên token và rank cũ.
- **AC-4 (Web Queue Client Contract):**
  - `apps/web/src/lib/queue-client.ts` nhận thêm `turnstileToken` tùy chọn trong `joinQueue` `opts` (bỏ qua key `turnstile_token` khỏi JSON body nếu rỗng/không truyền; gửi `turnstile_token` nếu có).
  - Ánh xạ `403 /problems/bot-challenge` → `QueueError.code = "BOT_CHALLENGE"`, `403 /problems/bot-blocked` → `QueueError.code = "BOT_BLOCKED"`, giữ nguyên `403` khác → `"FORBIDDEN"`.
- **AC-5 (Web Turnstile Loader & Widget):**
  - `apps/web/src/lib/turnstile.ts` và `apps/web/src/components/queue/turnstile-widget.tsx` cài đặt loader script Cloudflare Turnstile (`https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit`) an toàn SSR & singleflight, vòng đời `render`/`remove` tường minh, lưu/lấy token một lần (`ef:turnstile:join:<eventId>`, TTL 240s, dọn khi `clearSession({ buyFlow: true })`).
  - Hỗ trợ fallback dev/mock dễ tiếp cận (accessible) **chỉ** ở bước challenge khi chưa cấu hình `NEXT_PUBLIC_TURNSTILE_SITE_KEY`; token vẫn luôn được server xác minh.
- **AC-6 (Web Turnstile ở bước Join — `EventActionPanel`):**
  - Khi `NEXT_PUBLIC_TURNSTILE_SITE_KEY` (hoặc prop `turnstileSiteKey`) được cấu hình và sự kiện `ON_SALE`/đã tới T0, `EventActionPanel` gắn `<TurnstileWidget action="queue-join" appearance="interaction-only" allowMockFallback={false} />` và lưu tạm token trước jitter/chuyển trang để `WaitingRoom` gửi ngay ở request join đầu tiên.
  - Khi chưa cấu hình site key, không render thêm phần tử nào (giữ nguyên 100% hành vi/test cũ).
- **AC-7 (Web Turnstile Challenge Recovery & Blocked UX — `WaitingRoom`):**
  - Khi nhận `BOT_CHALLENGE`, `WaitingRoom` hiển thị panel thử thách Turnstile (`allowMockFallback={true}`); hoàn tất xác minh sẽ tự động gọi lại `POST /queue/join` kèm `turnstile_token` mới để tiếp tục xếp hàng.
  - Nếu thử lại vẫn bị `BOT_CHALLENGE`, widget được reset sạch kèm thông báo lỗi rõ ràng.
  - Khi nhận `BOT_BLOCKED`, hiển thị cảnh báo bị chặn kèm liên kết quay về `/events` (không hiện widget thử thách).
- **AC-8 (i18n, a11y & Negative/Edge Cases):**
  - Đủ bản dịch `vi`/`en` trong `apps/web/src/lib/i18n/messages.ts` (khóa chỉ gồm dấu chấm).
  - Chỉ dùng CSS token ngữ nghĩa (không hard-code mã màu hex/rgb), đầy đủ `role`, `aria-*`, focus ring `.ef-focus-ring`.
  - Xử lý an toàn lỗi tải script, token hết hạn, `sessionStorage` bị chặn, và fallback khi store không implement `SlowLaneQueueStore`.

## 3. Ranh giới (Scope)

- **In Scope:**
  - `services/waitingroom`: `internal/adapter/antibot/{client.go,client_test.go}`, `internal/adapter/redis/script/{join.lua,shuffle.lua}`, `internal/adapter/redis/queue.go`, `internal/adapter/http/{handler.go,status_stream_test.go,antibot_test.go}`, `cmd/server/main.go`, `test/queuelifecycle/slowlane_test.go`.
  - `apps/web`: `src/lib/{turnstile.ts,turnstile.test.ts,queue-client.ts,queue-client.test.ts,session.ts,i18n/messages.ts}`, `src/components/queue/{turnstile-widget.tsx,turnstile-widget.test.tsx,waiting-room.tsx,waiting-room.turnstile.test.tsx}`, `src/components/event/event-action-panel.tsx`, `.env.example`.
  - `deploy/docker/web.Dockerfile` (khai báo `ARG`/`ENV NEXT_PUBLIC_TURNSTILE_SITE_KEY`).
  - Hồ sơ workflow `docs/workflow/EV-176-turnstile-slow-lane/`.
- **Out of Scope:**
  - Thay đổi logic chấm điểm `R1–R7` hoặc xác minh Turnstile trong `services/antibot` (đã hoàn chỉnh).
  - Thay đổi `services/ticketing` hoặc `services/gateway`.
  - Thay đổi ngưỡng coverage hay test baseline.
