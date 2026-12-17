# EV-154 (EVF-74) — Phần 2: tự động hoàn tiền khi nhận `event.cancelled`

Phần 1 (PR #73) làm use case `RefundCancelledEventUseCase`, `RefundPayment` trên 4 cổng và endpoint
gọi tay `POST /v1/events/{eventID}/refund`. AC-7 mới dừng ở "sẵn sàng tích hợp consumer". Phần này
nối nốt luồng tự động.

## Hiện trạng trước khi sửa

- event-service ghi `event.cancelled` vào outbox khi huỷ sự kiện, nhưng `worker.DefaultRoutes()` không có
  tuyến cho key này. Relay log lỗi, `continue` mà không đặt `published_at`, nên dòng bị quét lại mỗi giây
  mãi mãi. Relay lấy `ORDER BY id LIMIT 100`: khi có 100 dòng như vậy ở đầu, relay kẹt hẳn và job AI
  (moderation, report) phía sau cũng không được phát.
- Không có exchange hay hàng đợi nào cho `event.cancelled`; payment không consume gì.
- `GetPaidOrdersByEvent` sắp theo `created_at`, nên đơn `REFUNDING` (đã thử, cổng lỗi) nằm đầu. Gọi lặp
  theo lô thì một lô đầy đơn lỗi sẽ chặn mãi các đơn chưa thử.

## Thay đổi

| Chỗ | Nội dung |
|---|---|
| `libs/go/mq/topology.go` | `EventTopology()`: exchange `event.events` (topic) + sink. `PaymentRefundTopology()`: `payment.event-cancelled.q` bind `event.events`/`event.cancelled`, hàng trễ 60 s, `payment.retry`, `payment.dlx`, `payment.dlq`. Tách khỏi `PaymentTopology()` vì ticketing/notification khai báo `PaymentTopology()` mà không có `event.events`. |
| `deploy/rabbitmq/definitions.json` | Khớp 1-1 (test `TestDefinitionsJSON_KhopTopologyCode`). |
| event-service | Tuyến `event.cancelled → event.events`; khai báo `EventTopology()` lúc khởi động. |
| payment `GetPaidOrdersByEvent` | `ORDER BY (status = 'REFUNDING'), created_at` (Postgres và memory). |
| payment `worker.EventCancelledHandler` | Gọi use case theo lô 50 tới khi hết đơn. Payload hỏng hoặc `event_id` không phải UUID thì vào DLQ. Còn đơn lỗi thì trả lỗi thường để qua hàng trễ. Lô đầy mà không đơn nào tiến triển thì dừng ngay: cổng đang chết thì không gọi tiếp hàng nghìn đơn, mỗi đơn chờ timeout. Tối đa 6 lần (khoảng 5 phút), hết lượt thì vào `payment.dlq`, log Error, đơn còn ở `REFUNDING` chờ Ops gọi endpoint tay. |
| payment `main.go` | `startMessaging`: khai báo `Merge(EventTopology, PaymentTopology, PaymentRefundTopology)`, chạy relay outbox và consumer trên kênh consume và kênh publish retry riêng. Consumer dừng bất thường thì thoát process để compose/k8s khởi động lại. |

Idempotent: giao lặp (at-least-once) không hoàn trùng vì use case bỏ qua đơn đã `REFUNDED`, và mỗi yêu
cầu gửi cổng mang `RefundID = ref-<order_id>`.

## Kiểm chứng

| Test | Kiểm gì |
|---|---|
| `worker/event_cancelled_consumer_test.go` (unit) | Payload hỏng → `ErrPermanent`; lặp theo lô; còn đơn lỗi → retry; lô đầy không tiến triển → dừng; vượt số lô → retry; cấu hình consumer. |
| `TestEventCancelled_DauCuoiVoiUseCaseThat` | Use case thật + MemoryRepository + sandbox: cổng lỗi hai lần (lần 2 lấy đơn chưa thử), cổng hồi phục → cả 7 đơn `REFUNDED`, đơn của sự kiện khác không bị động tới, giao lặp ack ngay, đúng 7 `payment.refunded`. |
| `TestEV154_PG_GetPaidOrdersByEvent_RefundingXepCuoi` (integration) | Postgres thật: đơn `REFUNDING` tạo trước vẫn xếp sau đơn `PAID`. |
| `TestEventCancelled_RabbitMQThat` (integration) | RabbitMQ thật: publish vào `event.events` → handler nhận; lần lỗi đầu vào `payment.event-cancelled.retry` (DLQ rỗng); sau 60 s quay lại, lần 2 thành công. |
| `TestDefaultRoutes_EventCancelledDiEventEvents` | Tuyến relay của event-service và routing key khớp binding phía payment. |

## Ngoài phạm vi

- Đơn đang `PENDING` lúc huỷ sự kiện mà thanh toán thành công sau đó sẽ không được message này hoàn
  (message chỉ chạy một lần). Đã xử lý ở phần 3: [block-payment-cancelled-event.md](block-payment-cancelled-event.md).
