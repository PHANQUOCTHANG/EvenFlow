# EV-151 — Thanh toán muộn không được gây oversell (BR-O1)

## Lỗi

1. Hold hết hạn, sweeper trả vé về kho. Đơn `HELD` thành `EXPIRED`, nhưng đơn `PAYMENT_PENDING` giữ nguyên.
   Webhook thành công tới sau đó vẫn đưa đơn sang `PAID` và phát vé, dù vé có thể đã bán cho người khác.
2. Hold chỉ được đánh dấu `consumed` lúc phát vé. Hold hết hạn trong khe giữa `PAID` và `ISSUED` cũng bị
   sweeper trả kho, và vé bị bán lần hai.

Mọi cổng thanh toán đều bị, vì webhook, replay inbox và đối soát (EV-153) cùng đi qua `ProcessPaymentSuccessTx`.

## Thay đổi

| Chỗ | Nội dung |
|---|---|
| `ProcessPaymentSuccessTx` → `secureSeats` | Khoá `seat_holds` của đơn rồi chốt vé trong cùng transaction. Hold còn mở: `consumed` ngay. Hold đã trả kho: trừ kho lại (ưu tiên bucket cũ, hết thì bucket khác). Không đủ vé: hoàn tác hết, đơn sang `REFUNDING`, không ghi `order.paid`. |
| `RefundSweeper` | Trước đây chỉ quét sự kiện đã huỷ. Nay mỗi vòng hoàn thêm một lô đơn `REFUNDING` của sự kiện chưa huỷ (`ListUnfulfillableOrders`). Không bao giờ lấy đơn `PAID`/`ISSUED`. Vẫn dùng lease theo đơn của EV-154. |

Không có migration.

## Lưu ý

- **Hoàn tiền thật chưa có:** `RefundPayment` của VNPay, MoMo và Stripe hiện không gọi API nhà cung cấp mà trả
  thành công giả. Đơn hết vé sẽ thành `REFUNDED` và khách nhận email hoàn tiền dù tiền chưa về. Lỗi này có từ
  EV-154, phải làm xong trước khi nhận tiền thật.
- Sau khi trừ kho lại, Redis có thể cao hơn Postgres trong chốc lát; job đối soát (EV-132) kéo về, và Postgres
  vẫn chặn bán quá.
- Đơn không có dòng `seat_holds` nào thì giữ hành vi cũ (`PAID`).
- Đơn đã `PAID` với hold đã trả kho từ trước khi triển khai không được tự sửa. Tìm bằng:

```sql
SELECT o.id, o.event_id, o.status FROM orders o
WHERE o.status IN ('PAID', 'ISSUED')
  AND EXISTS (SELECT 1 FROM seat_holds h WHERE h.order_id = o.id AND h.released_at IS NOT NULL);
```

## Kiểm chứng

Bảy test đầu của `late_payment_integration_test.go` (Postgres thật) đỏ trước khi sửa, ví dụ 20 webhook muộn tranh
5 vé cho ra 20 đơn `PAID`; sau khi sửa là 5 `PAID` và 15 `REFUNDING`. Hai test đồng thời chạy thêm 15 lượt với
`-race`. `refund_unfulfillable_test.go` kiểm sweeper chỉ hoàn đúng đơn hết vé, và thử lại khi cổng lỗi.
