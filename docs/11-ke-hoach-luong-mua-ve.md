# EventFlow — Kế hoạch làn "luồng mua vé" (Sprint A)

Cập nhật: 2026-10-19. Căn cứ: `origin/develop` (sau PR #73) và các PR đang mở #74 (EV-112), #75 (gateway), #76 (EV-114), #77 (EV-115).
Phạm vi: 4 việc của Người 2 trong [10-ke-hoach-hoan-thien-du-an.md](10-ke-hoach-hoan-thien-du-an.md): EV-113 → EV-137, EV-111, EV-NEW-2, EV-146 (17 SP).
Tại thời điểm viết, chưa có nhánh hay PR nào cho 4 việc này.

## 1. Thứ tự làm và lý do

Đề xuất đổi thứ tự so với gợi ý ban đầu (#4 → #5 → #6 → #8) thành **#6 → #8 → #5 → #4**:

| Bước | Key | SP | Bắt đầu được khi | Lý do xếp ở đây |
|---|---|---:|---|---|
| 1 | EV-NEW-2 — API đơn hàng | 5 | Ngay | Không đụng `authx`/gateway. Gỡ chỗ đứt cuối luồng mua (trang kết quả EV-184 gọi route không tồn tại) |
| 2 | EV-146 — Hết vé | 3 | Ngay | Chỉ đụng ticketing + waitingroom + Redis dùng chung, không phụ thuộc auth |
| 3 | EV-111 — Ghi nhận OTP | 3 | PR #74, #75 đã merge | Cần thêm claim vào JWT (`libs/go/authx/access.go`) và header ở gateway — hai file đang bị sửa trong #74/#75 |
| 4 | EV-113 → EV-137 — Thiết bị + queue token ký | 6 | Bước 3 xong, PR #77 đã merge | EV-137 phụ thuộc EV-111 và EV-113 theo backlog; EV-113 dùng `libs/go/pii.Hash` từ #77 |

Làm bước 1–2 trong lúc chờ review #74/#75/#77 nên không ai phải đợi ai.
`services/waitingroom/internal/adapter/http/handler.go` bị sửa ở cả bước 2, 3, 4 — một người làm tuần tự thì không xung đột.

**Lịch:** tuần 1 (20–23/10) bước 1–2; tuần 2 (26–30/10) bước 3–4; 30/10 nối vào EV-198 (E2E trên compose thật).

## 2. Chi tiết từng việc

### Bước 1 — EV-NEW-2: API đơn hàng (5 SP)

Tạo issue trên Jira trước để có key thật, rồi đặt nhánh `feature/EV-n-order-api`.

**Hiện trạng:** ticketing chỉ có `POST /v1/events/{eventID}/holds`, `GET .../purchase-limit`, `POST /v1/orders/{orderID}/issue-tickets`, `GET /v1/orders/{orderID}/tickets`, `POST /v1/tickets/verify` (`services/ticketing/internal/adapter/http/handler.go:62-78`). Web gọi `GET /v1/events/{eventId}/orders/{orderId}` (`apps/web/src/lib/payment-client.ts:249`) — backend không có.

| Endpoint | Việc cần làm |
|---|---|
| `GET /v1/orders/{orderID}` | Query mới `GetOrder`: join `orders`, `order_items`, `ticket_types`, `events`; kèm `issued_tickets` (dùng lại logic `listOrderTickets`). Lọc `identity_id = X-Identity-Id`, sai chủ thì trả **404** (không lộ order tồn tại). Trả status gốc của DB |
| `DELETE /v1/holds/{holdID}` | Khách tự huỷ hold. Chỉ cho khi order còn `HELD`; `PAYMENT_PENDING` trả 409 (đang thanh toán). Làm đúng thứ tự của `worker/hold_sweeper.go`: Postgres `ReleaseHold` trước → `gate.Release` → publish `ticketing.hold.released`. `ReleaseHold` đang hard-code `EXPIRED` (`postgres/repository.go:306`) → thêm tham số trạng thái đích (`CANCELLED`). Gọi lại lần 2 trả 204. Bọc idempotency middleware như mọi route ghi |
| `GET /v1/events/{eventID}/availability` | Đọc `Gate.Snapshot` (`redis/gate.go:172`), cộng theo ticket type, trả `AVAILABLE` / `FEW_LEFT` (≤ 10% quota) / `SOLD_OUT`. Không trả số chính xác (BR-A4). Lỗi Redis thì đọc `ticket_inventory`. `Cache-Control: max-age=2` |

**Phía web:**
- `payment-client.ts`: đổi URL sang `GET /v1/orders/{orderId}`, map status DB → `OrderStatus` của web (`HELD`/`PAYMENT_PENDING` → `PENDING`, `PAID`/`ISSUED` → `PAID`, thêm `REFUNDING`/`REFUNDED`).
- `checkout-view.tsx` lấy tình trạng vé từ `/availability` thay mock `lib/event-service.ts`.
- Nút "Huỷ giữ chỗ" ở đồng hồ giữ vé gọi `DELETE /holds/{id}` rồi `clearActiveHold`.

**Thông tin thanh toán** (`paid_at`, `payment_method`, `failure_reason`) thuộc bảng của payment-service. Đề xuất: trang kết quả gọi thêm `GET /v1/payments/{paymentID}` đã có sẵn, ticketing không đọc bảng của payment.

**Test:** unit cho 3 use case; handler test (404 khi sai chủ, 409 khi `PAYMENT_PENDING`); integration test huỷ hold trả đúng tồn kho ở Postgres và Redis; test đua huỷ hold vs sweeper → tồn kho chỉ cộng lại một lần.

### Bước 2 — EV-146: Báo hết vé (3 SP)

Nhánh `feature/EV-146-sold-out`.

**Hiện trạng:** `Queue.MarkSoldOut` (`services/waitingroom/internal/adapter/redis/queue.go:215`) ghi `wr:{ev}:meta sold_out=1`, chỉ `admit.lua` đọc cờ này. Không ai gọi hàm; `status.lua` không đọc cờ nên không bao giờ trả `SOLD_OUT`. Web đã xử lý sẵn trạng thái `SOLD_OUT` (`lib/queue-status.ts:41`, `components/queue/queue-status-panel.tsx:67`).

**Kích hoạt:** ticketing và waitingroom dùng chung Redis và cùng hash tag `{ev}` (ticketing đã đọc `wr:{ev}:admitted`). Thêm worker `soldout_watcher` trong ticketing, mỗi 2 giây với mỗi sự kiện đang bán:
- Đọc `Gate.Snapshot` và số hold còn hiệu lực (`hold:{ev}:z`).
- `available = 0` → `HSET wr:{ev}:meta sold_out 1` (admit dừng ngay).
- `available > 0` (hold hết hạn, tăng quota, reconciler chỉnh) → `HDEL` cờ. Hết vé **không phải một chiều**.
- Khi cờ đổi trạng thái thì ghi outbox `ticketing.inventory.sold_out` / `ticketing.inventory.available` (dùng ở phần đồng bộ event-service bên dưới).

Chu kỳ 2 giây để đạt AC "mọi khách QUEUED biết trong ≤ 5 giây" (reconciler 10 giây là quá chậm).

**Waitingroom:**
- `status.lua`: nếu cờ bật và khách đang `LOBBY`/`QUEUED` → trả `SOLD_OUT`. `ADMITTED` giữ nguyên vì họ vẫn có thể mua phần vé được trả lại.
- `domain/position.go`: thêm `StateSoldOut`, thêm nhánh trong `PollInterval`.
- SSE (`handler.go:173`) đóng luồng khi `SOLD_OUT`.

**Đồng bộ event-service** (tách PR nhỏ nếu thiếu thời gian): consumer `ticketing.inventory.*` gọi `Event.MarkSoldOut` và chiều ngược lại. Event-service hiện chưa consume MQ nào, nên đây là phần dễ trượt nhất.

**Web:** kiểm tra `components/queue/waiting-room.tsx` có truyền `SOLD_OUT` xuống panel; chưa truyền `onJoinWaitlist` (waitlist để Sprint D).

**Test:** test script Lua (cờ bật → QUEUED thành SOLD_OUT, ADMITTED giữ nguyên, admit trả rỗng); test worker bật/tắt cờ khi tồn kho về 0 rồi có lại; test SSE đóng khi `SOLD_OUT`.

### Bước 3 — EV-111: Ghi nhận OTP và chặn người chưa verify (3 SP)

Nhánh `feature/EV-111-otp-verified-gate`, tạo từ `develop` sau khi #74 và #75 đã merge.

**Hiện trạng:** `VerifyOTP` (`services/identity/internal/app/register.go:129-185`) tạo tài khoản nhưng không đặt `OtpVerifiedAt`; câu INSERT (`adapter/postgres/identity_repo.go:49`) bỏ qua cột → luôn NULL. JWT chỉ có `sub`, `role` (`libs/go/authx/access.go:42`). Waitingroom không gọi identity.

**Việc cần làm:**
1. Identity: `VerifyOTP` đặt `OtpVerifiedAt = now`; INSERT ghi cột `otp_verified_at`.
2. `authx.AccessClaims` thêm claim `ver` (bool). Đăng nhập và refresh (EV-112 đã đọc `otp_verified_at` qua `FindByID`) đều điền claim này, nên verify xong chỉ cần refresh là có quyền.
3. Gateway: thêm `X-Identity-Verified` vào `SetIdentityHeaders` và danh sách strip trong `libs/go/authx/principal.go` để client không tự gửi được.
4. Waitingroom `join`: thiếu `X-Identity-Verified: 1` → 403, problem type `/problems/otp-required` (theo kiểu `gateway.go:26-32`).
5. Web `waiting-room.tsx`: đọc `type` của problem; `otp-required` thì hiện "Bạn cần xác thực OTP" và nút dẫn tới màn OTP. Hiện 403 nào cũng bị hiểu là anti-bot.
6. Seed (`deploy/scripts/seed.sh`) đã đặt `otp_verified_at` cho tài khoản mẫu — giữ nguyên.

**Test:** unit `VerifyOTP` ghi thời điểm; claim `ver` đúng sau login/refresh; gateway strip header giả; join 403 khi chưa verify và 200 khi đã verify.

### Bước 4a — EV-113: Đăng ký thiết bị (3 SP)

Nhánh `feature/EV-113-device-registration`, sau khi #77 đã merge.

**Hiện trạng:** bảng `devices(id, identity_id, fingerprint, last_ip, first_seen, last_seen)`, `UNIQUE(identity_id, fingerprint)` (`migrations/0001_core.sql:17-27`). Chưa có code nào dùng.

**Việc cần làm:**
1. Body của login và refresh nhận thêm `fingerprint`. Identity chuẩn hoá chuỗi, băm bằng `pii.Hash` (`PII_HASH_KEY`) — AC yêu cầu **không lưu thô**. Upsert `devices` theo `(identity_id, hash)`, cập nhật `last_seen`, `last_ip`.
2. Đưa `device_id` vào JWT thành claim `did`; gateway gắn `X-Device-Id` và strip header giả, giống `X-Identity-Id`. Cách này để waitingroom biết thiết bị mà không phải tin client.
3. Tín hiệu R4 (> N identity trên một thiết bị trong 5 phút): đếm khi upsert, vượt ngưỡng thì ghi metric `identity_device_shared_total` và log cảnh báo. Service antibot (EV-174) chưa có nên chỉ cần để lại tín hiệu, chưa chặn.
4. Web: trước khi có EV-173, `lib/fingerprint.ts` tạm dùng một ID ngẫu nhiên lưu `localStorage` kết hợp user agent, gửi kèm login/refresh.

**Test:** fingerprint lưu dạng hash; đăng nhập lại cùng thiết bị không tạo dòng mới; claim `did` có mặt; vượt ngưỡng N thì tăng metric.

### Bước 4b — EV-137: Queue token ký HMAC (3 SP)

Nhánh `feature/EV-137-signed-queue-token`.

**Hiện trạng:** `newToken()` (`services/waitingroom/internal/adapter/http/handler.go:180`) trả 16 byte hex. Token vừa là mã gửi client vừa là member trong Redis (`lobby`, `queue`, `admitted`, `sess`). Status/stream chỉ tra Redis, không kiểm chủ sở hữu hay sự kiện. Ticketing chỉ `ZSCORE wr:{ev}:admitted` (`ticketing/internal/adapter/redis/gate.go:133`), không đối chiếu identity.

**Thiết kế:**
- `libs/go/authx`: thêm `QueueTokenEngine` cạnh `QREngine`, cùng định dạng `base64url(json).base64url(HMAC-SHA256)`, so sánh constant-time, clock tiêm được. Không sửa `QREngine` để khỏi đụng EV-133.
- Claims: `jti` (mã ngẫu nhiên, **vẫn là member trong Redis** nên các script Lua giữ nguyên), `sub`, `did`, `ev`, `iat`, `exp`.
- Secret `QUEUE_TOKEN_SECRET` dùng chung cho waitingroom và ticketing; thiếu khi `APP_ENV=production` thì dừng khởi động, như gateway.
- `join.lua`: HASH `tok` lưu identity → `jti` + `did` hiện tại. Join lại cùng thiết bị → ký lại cùng claims, cùng rank. Join từ **thiết bị khác** → giữ `jti` và rank, ký token mới với `did` mới, token của thiết bị cũ bị từ chối (một chỗ chỉ dùng trên một thiết bị).
- Kiểm tra ở `status`, `stream` và ticketing `create_hold`: chữ ký và `exp` đúng, `ev` khớp path, `sub` khớp `X-Identity-Id`, `did` khớp thiết bị đang giữ chỗ; sau đó mới tra Redis bằng `jti`.
- Web: không cần đổi, token vẫn là chuỗi lưu ở `sessionStorage` và gửi bằng header `X-Queue-Token`.

**Test:** token giả, token sự kiện khác, token người khác, token hết hạn đều bị từ chối; join lại hai tab cùng rank; join từ thiết bị thứ hai làm vô hiệu token của thiết bị thứ nhất; ticketing từ chối hold khi `sub` không khớp.

## 3. Định nghĩa hoàn thành chung

- Mỗi việc có `docs/workflow/EV-n-.../spec.md`, `evidence.md`, `traceability.md` như các issue trước.
- `go test ./...` và lint xanh ở các module đã sửa; chỉ chạy `gofmt -w` trên file đã sửa (working tree dùng CRLF).
- Commit theo Conventional Commits có `(EV-n)`; mỗi việc một PR vào `develop`.
- Hết bước 4: luồng tham gia phòng chờ → được vào → giữ vé → thanh toán → xem kết quả đơn chạy được qua gateway mà không còn chỗ nào tin header identity hay thiết bị do client tự gửi. Đây là đầu vào cho EV-198.

## 4. Quyết định cần chốt trước khi code

| # | Câu hỏi | Đề xuất |
|---|---|---|
| 1 | URL lấy đơn: `/v1/orders/{id}` (tài liệu) hay `/v1/events/{id}/orders/{orderId}` (web đang gọi)? | `/v1/orders/{id}`, cùng kiểu `/v1/orders/{id}/tickets`; sửa web |
| 2 | Giá trị tình trạng vé: `MANY/FEW/SOLD_OUT` (doc 09) hay `AVAILABLE/FEW_LEFT/SOLD_OUT` (web)? | Theo web, sửa lại doc 09 |
| 3 | Tài khoản Google/VNeID có tính là đã verify OTP không? | VNeID: có (định danh nhà nước). Google: không — cần thêm endpoint OTP cho người đã đăng nhập (+1 SP) |
| 4 | Khi tồn kho = 0 nhưng còn hold chưa thanh toán, khách đang chờ thấy gì? | Báo `SOLD_OUT` ngay (đạt AC 5 giây); nếu hold hết hạn và có vé lại thì cờ tự gỡ, admit chạy tiếp — khách vẫn trong hàng nhưng web cần quay lại poll thay vì coi `SOLD_OUT` là kết thúc hẳn |
| 5 | AC EV-137 ghi "join lại từ thiết bị khác trả **cùng token**" — mâu thuẫn với việc token gắn thiết bị | Giữ cùng chỗ và rank, ký token mới cho thiết bị mới, vô hiệu token cũ; ghi rõ trong spec |

## 5. Rủi ro

| Rủi ro | Giảm thiểu |
|---|---|
| #74/#75/#77 merge chậm → bước 3–4 trễ | Làm bước 1–2 trước; nếu đến 23/10 chưa merge thì tạo nhánh bước 3 từ nhánh gateway rồi rebase sau |
| Ticketing ghi khoá `wr:{ev}:meta` của waitingroom → hai service phụ thuộc chung cấu trúc khoá | Ghi rõ khoá dùng chung trong spec EV-146; đã có tiền lệ `wr:{ev}:admitted` |
| Đổi định dạng queue token làm token hex cũ mất hiệu lực | Chưa phát hành nên chấp nhận được; ghi trong ghi chú deploy |
| Consumer MQ đầu tiên của event-service kéo dài EV-146 | Tách thành PR riêng, không chặn phần waitingroom |
