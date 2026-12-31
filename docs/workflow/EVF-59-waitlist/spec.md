# EVF-59 (EV-146) — Đăng ký Waitlist khi sự kiện hết vé (Spec)

| Thuộc tính | Chi tiết |
|---|---|
| Jira | EV-146 (Mã backlog: **EVF-59**) — 3 SP — Priority: P1 (High) |
| Tier | Standard (bổ sung cho luồng `BR-Q6` đã có phần tín hiệu `SOLD_OUT`) |
| Base Commit | `ac799f5f9a71ffb86cf5c2ad9b7f102e03ca7577` |
| Branch | `feature/EV-146-waitlist` |
| Business Rules | `BR-Q3` (OTP verified), `BR-Q6` (SOLD_OUT → mời vào waitlist, không đẩy thêm vào checkout), `EVF-15` (không log/lưu PII thô) |

## 1. Bối cảnh & Hiện trạng
Phần tín hiệu `SOLD_OUT` của EVF-59/EV-146 đã merge ở PR #82 (`29cb83f`): `SoldOutWatcher` đặt `meta.stock_zero` / `meta.sold_out`, `waitingroom` ngừng admit và trả `SOLD_OUT` qua status/SSE/join, `web` hiện panel hết vé.

Phần còn thiếu của EVF-59 trong backlog ([docs/jira-import.csv](../../jira-import.csv#L1034-L1053)) và đã ghi chú hoãn tại [EV-146 spec](../EV-146-sold-out-signal/spec.md#L52) là:
- Lưu trữ và API **đăng ký waitlist** sau khi sự kiện thực sự `SOLD_OUT`.
- Route công khai qua `gateway` cho endpoint waitlist.
- Nối nút **"Vào danh sách chờ"** (`onJoinWaitlist`) trong `WaitingRoom` trên `apps/web`.

## 2. Tiêu chí nghiệm thu (Acceptance Criteria)
- **AC-1 (Migration & Chống trùng):** Bảng `waitlist_entries` có khoá duy nhất `UNIQUE (event_id, identity_id)`, không lưu PII thô (chỉ tham chiếu `identities(id)` và `events(id)`). Migration forward-only có cả `Up` và `Down`.
- **AC-2 (Chỉ cho phép khi hết vé hẳn — BR-Q6):** `POST /v1/events/{eventID}/queue/waitlist` kiểm tra `meta.sold_out == "1"` trong Redis. Nếu sự kiện chưa `SOLD_OUT` (kể cả khi `stock_zero = "1"` nhưng vẫn còn hold) → trả `409 Conflict` (`type: "/problems/not-sold-out"`) và **không** ghi DB.
- **AC-3 (Xác thực & OTP — BR-Q3):** Thiếu danh tính → `401 Unauthorized`; chưa xác thực OTP (`X-Identity-Verified != "true"`) → `403 Forbidden` (`type: "/problems/otp-required"`); `eventID` không phải UUID → `400 Bad Request`.
- **AC-4 (Idempotent):** Đăng ký lần đầu trả `201 Created` (`already_joined: false`); đăng ký lại cùng `(event_id, identity_id)` (retry, double-click, tab khác, gọi đồng thời) trả `200 OK` (`already_joined: true`) giữ nguyên `joined_at` gốc và không tạo bản ghi trùng.
- **AC-5 (Fail-safe khi thiếu Postgres / lỗi Redis):** Nếu `DATABASE_URL` chưa cấu hình (repo `nil`) → trả `503 Service Unavailable` (`type: "/problems/waitlist-unavailable"`); đọc cờ Redis hoặc ghi Postgres lỗi → trả `503`, không làm ảnh hưởng readiness/đường mua vé.
- **AC-6 (Gateway Route):** `POST /v1/events/{eventID}/queue/waitlist` được khai báo tường minh trong `services/gateway/internal/proxy/routes.go` với `Access: Authenticated`, `Upstream: config.Waitingroom`, `Priority: httpx.PriorityNormal` (không chen lấn `PriorityCritical` của `queue/status`). Method khác không match route tường minh này (vẫn đi theo rule `/v1/events/{eventID}/queue/` hoặc trả 404/405 ở upstream).
- **AC-7 (Web UI):** Trong `WaitingRoom`, khi `state === "SOLD_OUT"`, hiển thị nút **"Vào danh sách chờ"** thông qua prop `onJoinWaitlist` sẵn có của `QueueStatusPanel`.
  - Bấm nút → gọi `POST /v1/events/{eventId}/queue/waitlist` (qua `apiFetch`).
  - Thành công (`already_joined: false` hoặc `true`) → ẩn nút, hiển thị thông báo xác nhận (`role="status"`), **không** poll status và **không** có CTA vào checkout.
  - Lỗi (`409` chưa hết vé / mạng / `5xx`) → hiển thị thông báo lỗi (`role="alert"`), giữ nút để người dùng thử lại.
  - Lỗi `401` / `AUTH_REQUIRED` → chuyển về màn yêu cầu đăng nhập.

## 3. Ranh giới (Scope)
- **In Scope:**
  - `migrations/0007_waitlist.sql`
  - `services/waitingroom`: `domain/waitlist.go`, `app/waitlist.go`, `adapter/redis/queue.go` (`IsSoldOut`), `adapter/postgres/waitlist.go`, `adapter/http/handler.go` (`POST /queue/waitlist`), `cmd/server/main.go` + unit tests đầy đủ.
  - `services/gateway`: route tường minh `POST /v1/events/{eventID}/queue/waitlist` + test.
  - `apps/web`: `lib/queue-client.ts` (`joinWaitlist`), `lib/i18n/messages.ts` (vi/en), `components/queue/waiting-room.tsx` + tests.
- **Out of Scope:**
  - Đồng bộ trạng thái `SOLD_OUT` từ `ticketing` sang `event` service qua RabbitMQ (tách PR riêng để không phải sửa `libs/go/mq/topology.go` & `deploy/rabbitmq/definitions.json`).
  - Job tự động gửi email thông báo khi có vé mở lại cho người trong waitlist.
  - Thay đổi các Lua scripts nóng (`admit.lua`, `join.lua`, `status.lua`, `hold.lua`, `release.lua`).
  - Thay đổi `QueueStatusPanel` (đã hỗ trợ sẵn `onJoinWaitlist` và đã có unit test).
