# EV-153 — Đơn chưa trả tiền không được tự thành `PAID`

## Lỗi

Đơn `PAYMENT_PENDING` quá 15 phút được job đối soát hỏi lại cổng qua `QueryPayment`. Cả VNPay, MoMo, Stripe và
sandbox đều trả `SUCCEEDED` cứng mà không gọi API nào, nên khách mở trang thanh toán rồi bỏ đi vẫn thành
`PAID` và nhận vé. Test cũ của adapter khẳng định đúng kết quả sai này nên CI không bắt được.

## Thay đổi

| Chỗ | Nội dung |
|---|---|
| VNPay, MoMo, Stripe `QueryPayment` | Trả `ErrQueryNotSupported` cho tới khi có lệnh gọi API thật. |
| Sandbox `QueryPayment` | Mode mặc định trả `FAILED`: webhook SUCCESS đã đưa đơn sang `PAID`, nên đơn còn treo là đơn chưa trả. Mode `delay` vẫn trả `SUCCEEDED` để mô phỏng "đã trả nhưng mất webhook". |
| Đối soát | Gặp `ErrQueryNotSupported` thì giữ đơn chờ webhook, sau 24 giờ thì huỷ và trả kho. Lỗi mạng vẫn chỉ bỏ qua, không bao giờ huỷ. |

## Giới hạn còn lại

- **Mất webhook thật thì không tự chữa được.** Khách VNPay/MoMo/Stripe đã trả tiền mà webhook không tới sẽ bị
  huỷ đơn sau 24 giờ và cần Ops xử lý tay (log WARN "don khong co xac nhan thanh toan qua han chot"). Muốn bỏ
  giới hạn này phải tích hợp API tra cứu thật (AC-2), và khi đó phải đối chiếu số tiền cổng trả về: hiện đối soát
  dùng tổng đơn.
- Trong 24 giờ đó khách chưa mua đơn khác cho cùng sự kiện được (BR-O3).
- Đơn đã bị chuyển nhầm sang `PAID` trước khi triển khai không tự sửa. Đối soát ghi `trace_id` dạng `recon-...`:

```sql
SELECT aggregate_id AS order_id, trace_id, created_at FROM outbox_events
WHERE routing_key = 'order.paid' AND trace_id LIKE 'recon-%';
```
