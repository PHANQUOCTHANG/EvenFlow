# EventFlow — Kế hoạch hoàn thiện backend để demo

Cập nhật: 2026-10-21. Căn cứ: `origin/develop` tại `2970b7f` (sau PR #83), kiểm bằng cách dựng stack compose thật và chạy tay 5 service còn thiếu trong compose.
Bổ sung cho [10-ke-hoach-hoan-thien-du-an.md](10-ke-hoach-hoan-thien-du-an.md): tài liệu 10 nói toàn bộ dự án, tài liệu này chỉ nói **những gì phải sửa để demo được luồng backend từ đầu đến cuối**.

## 1. Mục tiêu demo

Từ volume trống, chạy:

```bash
make up && make migrate && make seed && make demo
```

`make demo` (script mới, mọi request đi **qua gateway**) phải xanh từ đầu đến cuối:

| # | Luồng | Người xem thấy gì |
|---|---|---|
| 1 | Đăng ký email → OTP → đăng nhập | Email OTP trong Mailpit, JWT |
| 2 | Organizer tạo sự kiện + hạng vé → gửi duyệt → AI kiểm duyệt → Moderator duyệt → mở bán | Sự kiện chuyển trạng thái, verdict AI |
| 3 | Khách xếp hàng → được admit → xem tình trạng vé → giữ ghế | Thứ hạng, `ADMITTED`, `AVAILABLE` |
| 4 | Thanh toán sandbox → webhook → **tự phát vé** → **tự gửi email kèm QR** | Đơn `ISSUED`, email trong Mailpit |
| 5 | Kiểm vé QR ở cổng | QR hợp lệ, QR giả bị từ chối |
| 6 | Huỷ giữ ghế, giữ ghế hết hạn, hết vé | Kho được trả, `SOLD_OUT` ở phòng chờ |
| 7 | Hỏi trợ lý AI trong lúc chờ | Câu trả lời (Gemini mock hoặc thật) |
| 8 | Bảo mật | `/internal/*` 404 từ ngoài, header danh tính giả bị bỏ, token người khác bị từ chối |
| 9 | Quan sát | Một trace đi qua gateway → waitingroom/ticketing → payment trong Jaeger |

Ngoài phạm vi demo: anti-bot (E8), K8s/HPA, load test 100k VU, frontend dùng dữ liệu thật (EV-122). Demo backend dùng script + file `.http`; web chỉ là phần thêm nếu kịp.

## 2. Hiện trạng đã kiểm (21/10)

**Chạy được:** 9 module Go build/vet sạch, unit test xanh. Lõi phòng chờ + ticketing đạt 20/20 bước smoke (khi thêm header danh tính). Chạy tay gateway, identity, event, payment, notification thì đi được: đăng ký/OTP/đăng nhập → xếp hàng → admit → giữ ghế → xem đơn → thanh toán sandbox → webhook → đơn `PAID`; trợ lý AI trả lời qua gateway; `/internal/*` bị chặn.

**Chỗ đứt**, xếp theo mức chặn demo:

| Mã | Vấn đề | Bằng chứng |
|---|---|---|
| G1 | Compose không có gateway, identity, event, payment, notification; không có Dockerfile cho chúng | `deploy/compose/docker-compose.yml` chỉ có waitingroom, ticketing, ai-worker, web; web và ai-worker trỏ tới `gateway:8080` không tồn tại |
| G2 | Không có gì chạy sau khi thanh toán: `order.paid` nằm mãi trong outbox, vé không tự phát | Payment ghi `outbox_events` (`payment/internal/adapter/postgres/repository.go:381`) nhưng payment không có relay; relay ticketing chỉ lấy tiền tố `ticketing.`. Sau webhook: `order.paid` 1 dòng, `published_at` NULL. Phát vé chỉ xảy ra khi gọi tay `POST /v1/orders/{id}/issue-tickets` |
| G3 | Notification không nghe RabbitMQ | `services/notification/cmd/server/main.go:76`: `_ = rabbitmq.NewNotificationEventConsumer(...)` — tạo rồi bỏ. `definitions.json` không có binding nào cho `order.paid` hay `ticketing.ticket.issued` |
| G4 | Outbox ticketing không publish | Compose không đặt `RABBITMQ_URL` cho `ticketing-worker` (log: "khong co RABBITMQ_URL; dung logPublisher") — `ticketing.hold.created` 3 dòng, 0 dòng đã publish |
| G5 | Sự kiện mới do organizer tạo không bán được | Controller và worker chỉ quét `ACTIVE_EVENT_IDS` cố định; `sale_start_ms` trong `wr:{ev}:meta` chỉ do `seed.sh` ghi. Event-service tạo `ticket_types`/`ticket_inventory` đúng nhưng phòng chờ không biết sự kiện tồn tại |
| G6 | Tài khoản mẫu không đăng nhập được | `seed.sh` đặt `password_hash = '!'`; không có moderator/ops |
| G7 | `deploy/scripts/smoke.sh` hỏng | Không gửi `X-Identity-Role/Verified/Device-Id` (401 ở bước 3); còn đòi join lần 2 trả đúng chuỗi token cũ, trái với EV-137 (token được ký lại, giữ `jti`) |
| G8 | ai-worker chết khi RabbitMQ mở cổng chậm | Không có `restart:`; lỗi `Connection refused` lúc startup |
| G9 | Không có danh sách sự kiện công khai | `GET /api/v1/events`: khách 401, buyer 403. Chỉ `GET /events/slug/{slug}` và `/events/{id}` công khai |
| G10 | Hoàn tiền khi huỷ sự kiện chưa nối | `event.cancelled` được ghi outbox (`event/internal/app/transition_state.go:113`) nhưng payment không consume |
| G11 | Chưa có check-in | Chỉ có `POST /v1/tickets/verify`; chưa có `ISSUED → CHECKED_IN` (EV-135) |

## 3. Kế hoạch

Bốn bước, làm tuần tự vì bước sau kiểm trên kết quả bước trước. Ước lượng cho 1 người; 2 người thì bước 1 và phần code của bước 2 chạy song song được.

```
Bước 1: chạy được bằng make up ──> Bước 2: nối chuỗi sau thanh toán ──> Bước 3: dữ liệu + sự kiện động ──> Bước 4: script demo + diễn tập
   (G1, G4, G8)                        (G2, G3)                            (G5, G6, G9)                       (G7, G10*, G11*)
```

### Bước 1 — Toàn bộ service chạy bằng `make up` · 2 ngày · EV-104

**Việc cần làm**

1. **Dockerfile.** Một file `deploy/docker/go-service.Dockerfile` dùng `ARG SERVICE`, theo mẫu `ticketing.Dockerfile` (copy `go.mod`/`go.sum` của mọi module trong `go.work`, chỉ copy mã của module cần build, image distroless nonroot). Dùng cho gateway, identity, event, payment, notification. Giữ nguyên Dockerfile riêng của ticketing/waitingroom.
2. **Service compose:**

   | Service | Cổng | Biến bắt buộc |
   |---|---|---|
   | gateway | 8080 (cổng công khai duy nhất) | `JWT_SECRET`, `IDENTITY_URL=http://identity:8083`, `EVENT_URL`, `WAITINGROOM_URL`, `TICKETING_URL`, `PAYMENT_URL`, `ASSISTANT_URL=http://ai-worker:8090`, `CORS_ALLOWED_ORIGINS=http://localhost:3000` |
   | identity | 8083 | `DATABASE_URL`, `REDIS_ADDR`, `JWT_SECRET` (cùng gateway), `PII_ENC_KEY`, `PII_HASH_KEY`, `SMTP_HOST=mailpit`, `SMTP_PORT=1025` |
   | event | 8084 | `DATABASE_URL`, `RABBITMQ_URL` |
   | payment | 8085 | `DATABASE_URL`, `PAYMENT_SANDBOX_MODE=true`, `PAYMENT_DEFAULT_PROVIDER=sandbox` |
   | notification | 8087 | `DATABASE_URL`, `AMQP_URL`, `EMAIL_PROVIDER=smtp`, `SMTP_HOST=mailpit`, `SMTP_PORT=1025` |
   | mailpit (mới) | 8025 (UI), 1025 (SMTP) | — |

   Mọi service: `depends_on` migrate (`service_completed_successfully`) + hạ tầng `service_healthy`, `restart: unless-stopped`.
3. **Sửa biến hiện có:** `ticketing-worker` thêm `RABBITMQ_URL` (G4). Thống nhất một tên (`AMQP_URL` hoặc `RABBITMQ_URL`) trong cả repo là việc dọn dẹp sau demo; trước mắt đặt cả hai trong compose. `ai-worker` thêm `restart: unless-stopped` (G8). `QUEUE_TOKEN_SECRET`, `QR_HMAC_SECRET` đặt giá trị dev chung cho waitingroom + ticketing để khỏi cảnh báo "dang dung secret mac dinh".
4. **Không mở cổng trực tiếp của waitingroom/ticketing ra ngoài** vì ai gọi thẳng sẽ giả được `X-Identity-Id`. Đổi thành `127.0.0.1:8081:8081`, `127.0.0.1:8082:8082` (chỉ để debug và smoke).
5. Thêm job scrape Prometheus cho 5 service mới (`deploy/observability/prometheus.yml`). `.env.example` thêm các biến mới.

**Xong khi:** từ `docker compose down -v`, `make up && make migrate` cho mọi container `running`, `curl localhost:8080/healthz` = 200, đăng ký + OTP + đăng nhập qua gateway được, OTP hiện trong Mailpit `http://localhost:8025`. Lặp 3 lần không lỗi khởi động.

### Bước 2 — Thanh toán xong tự phát vé và gửi email · 2 ngày · EV-131, EV-133, EV-155

Chuỗi đích:

```
payment webhook ──tx──> orders=PAID + outbox order.paid
   └─ payment relay ──> exchange payment.events ──> ticketing.order.paid.q ──> ticketing phát vé (idempotent)
                                                                                 └─tx─> orders=ISSUED + outbox ticketing.ticket.issued
   ticketing relay ──> exchange ticketing.events ──> notification.events.q ──> email kèm QR (Mailpit)
```

**Việc cần làm**

1. **Relay cho payment (G2).** Thêm relay vào payment-svc theo đúng mẫu `ticketing/internal/worker/outbox_relay.go`: lọc theo tiền tố routing key (`order.`, `payment.`), chỉ đánh `published_at` sau khi broker ack, dừng ở dòng lỗi đầu tiên để giữ thứ tự. Không chờ PR #55 (`libs/go/outbox`); khi #55 merge thì gộp ba relay về thư viện.
2. **Topology RabbitMQ** (`deploy/rabbitmq/definitions.json`):
   - exchange `payment.events` (topic).
   - queue `ticketing.order.paid.q` ← `payment.events` / `order.paid`.
   - queue `notification.events.q` ← `payment.events` / `order.paid` và ← `ticketing.events` / `ticketing.ticket.issued`; mỗi queue có DLQ như các queue `ai.*`.
3. **Ticketing consume `order.paid`.** Consumer mới trong `ticketing-worker` (dùng `libs/go/mq`) gọi use case phát vé hiện có của `POST /v1/orders/{id}/issue-tickets`. Use case này đã idempotent (`ticket_repository.go`), nên message lặp chỉ trả lại vé cũ. Payload sai → `mq.ErrPermanent` → DLQ.
4. **Notification nghe RabbitMQ thật (G3).** Ở `notification/cmd/server/main.go`, thay `_ = ...` bằng consumer `libs/go/mq` chạy trên `notification.events.q`, tắt êm theo context. Kiểm payload `ticketing.ticket.issued` mà consumer đọc khớp `OutboxTicketIssuedPayload` của ticketing; email đi kèm QR.
5. **Giữ đường gọi tay** `issue-tickets` (cho Ops), không xoá.

**Test**
- Unit: relay payment chỉ lấy tiền tố của mình; consumer ticketing gọi phát vé đúng một lần khi nhận cùng message hai lần.
- Integration (testcontainers): webhook → trong ≤ 5 giây đơn `ISSUED`, có vé, `outbox_events` của cả hai dòng đã `published_at`; notification ghi một bản ghi gửi email cho đơn.

**Xong khi:** chạy lại script `e2e-gateway.sh` (bản kiểm ngày 21/10) **bỏ bước gọi tay `issue-tickets`** vẫn thấy vé, và Mailpit có email xác nhận kèm QR.

### Bước 3 — Dữ liệu demo và sự kiện tạo mới bán được · 1,5 ngày · EV-118 (một phần), EV-122 (phần backend)

**Việc cần làm**

1. **Tự phát hiện sự kiện đang bán (G5).** Thêm vòng quét trong `ticketing-worker` (đã có Postgres + Redis), mỗi 5 giây:
   - Lấy sự kiện `SCHEDULED`/`ON_SALE` có `sale_start_at` trong 24 giờ tới hoặc đã qua.
   - `SADD wr:active_events <id>`, `HSETNX wr:{ev}:meta sale_start_ms <ms>` (không ghi đè nếu đã có), nạp tồn kho Redis bằng `InventorySeeder` sẵn có.
   - Sweeper, seeder, reconciler, soldout watcher dùng danh sách này **cộng** `ACTIVE_EVENT_IDS` (giữ biến cũ để smoke/k6 không đổi).
   - `waitingroom-controller` đọc `SMEMBERS wr:active_events` mỗi chu kỳ thay cho danh sách cố định; tranh lease theo sự kiện như EV-142 đã làm.
2. **Tài khoản demo đăng nhập được (G6).** `seed.sh` tạo 4 tài khoản có mật khẩu thật (`Demo@123456`), hash bằng đúng thuật toán của identity (tính sẵn một hash rồi ghi vào script, hoặc gọi `identity` một lệnh `cmd/seeduser`): `buyer1@eventflow.local`, `organizer@eventflow.local`, `moderator@eventflow.local`, `ops@eventflow.local`, tất cả đã `otp_verified_at`. Giữ 10 buyer `'!'` cho k6. Ghi bảng tài khoản vào README.
3. **Danh sách sự kiện công khai (G9).** `GET /api/v1/events?status=ON_SALE,SCHEDULED` công khai, chỉ trả sự kiện đã duyệt; danh sách "sự kiện của tôi" của organizer giữ yêu cầu đăng nhập (tách thành `GET /api/v1/organizer/events` hoặc lọc theo token). Gateway thêm route `GET /api/v1/events` = Public trước route Authenticated.
4. **Mở bán đúng giờ (EV-118, phần tối thiểu).** Nếu chưa kịp làm scheduler: demo gọi `POST /api/v1/events/{id}/publish` bằng tài khoản organizer. Ghi rõ trong kịch bản.

**Test:** organizer tạo sự kiện qua API → duyệt → publish → trong ≤ 10 giây khách join được, được admit và giữ ghế, không cần sửa biến môi trường hay khởi động lại container.

### Bước 4 — Script demo, sửa smoke, diễn tập · 1,5 ngày · EV-198

1. **Sửa `smoke.sh` (G7):** gửi đủ `X-Identity-Id/Role/Verified/Device-Id` (smoke gọi thẳng service, giả vai gateway); đổi kiểm tra join lần 2 từ "cùng chuỗi token" sang "cùng `jti` và cùng thứ hạng".
2. **`deploy/scripts/demo.sh` + `make demo`:** chạy 9 luồng ở mục 1 qua gateway, in từng bước dạng `ok/FAIL` như smoke. Đọc OTP từ API Mailpit (`GET /api/v1/messages`), không đọc log. Chạy được nhiều lần (email ngẫu nhiên, `RESET=1` cho sự kiện demo).
3. **`tests/demo/eventflow.http`:** cùng các bước, để trình bày tay bằng REST Client/Bruno.
4. **CI:** `e2e-nightly.yml` chạy `make up && make migrate && make seed && make demo`.
5. **Kịch bản trình bày** `docs/demo/kich-ban.md` (1 trang): thứ tự màn hình (terminal demo, Mailpit, RabbitMQ UI, Jaeger, Grafana), câu nói cho từng bước, cách xử lý khi một bước lỗi.
6. **Diễn tập:** 2 lần từ volume trống trên máy trình bày, ghi thời gian từng bước.

**Tuỳ chọn, chỉ làm nếu kịch bản có:**
- **Hoàn tiền khi huỷ sự kiện (G10, EV-154):** payment consume `event.cancelled` (relay event đã chạy) → gọi `Refund` sandbox → đơn `REFUNDING → REFUNDED`. 1 ngày.
- **Check-in (G11, EV-135):** `POST /v1/tickets/{id}/check-in`, update có điều kiện `ISSUED → CHECKED_IN`, quét lần 2 trả 409. 0,5 ngày.
- **Trace xuyên service (EV-103):** gắn `otelx` cho identity, event, gateway để Jaeger hiện một trace đủ. 0,5 ngày.
- **Dashboard Grafana:** provisioning datasource Prometheus + 1 dashboard (rank/admit_rate/hold/oversell). 0,5 ngày.

## 4. Lịch đề xuất

| Ngày | Việc | Kết quả kiểm được |
|---|---|---|
| 22–23/10 | Bước 1 | `make up` đủ service, đăng nhập qua gateway |
| 26–27/10 | Bước 2 | Webhook → vé + email tự động |
| 28–29/10 (sáng) | Bước 3 | Sự kiện tạo mới bán được, tài khoản demo |
| 29 (chiều)–30/10 | Bước 4 | `make demo` xanh, diễn tập 2 lần |
| 02–03/11 | Tuỳ chọn + vùng đệm | Hoàn tiền, check-in, trace, dashboard |

Tổng phần bắt buộc: ~7 ngày công. Khớp mốc 30/10 của Sprint A trong tài liệu 10 (EV-198 chạy trên compose thật).

## 5. Rủi ro

| Rủi ro | Cách giảm |
|---|---|
| Image Go chưa từng build được trên CI (ghi chú trong `ticketing.Dockerfile`) | Build cả 7 image ngay ngày đầu bước 1; thêm job build image vào CI |
| Ba relay outbox cùng đọc một bảng, một dòng lạ làm kẹt relay khác | Mỗi relay lọc theo tiền tố routing key riêng; test có dòng của service khác trong bảng |
| Message `order.paid` đến trước khi đơn commit / bị giao lặp | Phát vé idempotent theo `order_id`; lỗi tạm thời thì retry, sai payload thì DLQ |
| Demo dùng Gemini thật bị 429 hoặc tốn quota | Mặc định `GEMINI_MOCK=1`; chỉ bật key thật khi diễn tập đã ổn |
| Máy trình bày yếu, 18+ container khởi động chậm | Thêm profile compose `demo` bỏ minio/grafana nếu cần; khởi động trước 10 phút |

## 6. Quy ước

- Mỗi bước một nhánh `feature/EV-n-...` theo key Jira thật; việc không có issue (Dockerfile chung, Mailpit) đi kèm EV-104.
- Mỗi việc có `docs/workflow/EV-n-.../spec.md`, `evidence.md`, `traceability.md` như các issue trước.
- `go test ./...` và lint xanh ở module đã sửa; chỉ `gofmt -w` file đã sửa (working tree CRLF).
