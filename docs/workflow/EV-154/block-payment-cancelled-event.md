# EV-154 (EVF-74) — Phần 3: chặn thanh toán cho sự kiện đã huỷ

Phần 2 ([auto-refund-consumer.md](auto-refund-consumer.md)) hoàn tiền tự động khi nhận `event.cancelled`,
nhưng message chỉ chạy một lần. Đơn đang chờ thanh toán lúc huỷ mà thanh toán thành công sau đó sẽ thành
`PAID`, được phát vé và email xác nhận, rồi không ai hoàn tiền.

## Thay đổi

| Chỗ | Nội dung |
|---|---|
| Khởi tạo thanh toán | `GetOrder` đọc kèm `events.status`. Sự kiện đã huỷ thì từ chối, kể cả nhánh `PAYMENT_PENDING` trả lại payment cũ, với 409 `type: /problems/event-cancelled`. Chủ đơn khác vẫn nhận 404 trước (EV-200). |
| `ProcessPaymentSuccessTx` (webhook, replay inbox, đối soát EV-153 đều đi qua) | `SELECT status FROM events ... FOR SHARE`. Sự kiện đã huỷ thì đơn sang `REFUNDING` thay vì `PAID`, payment `SUCCEEDED` (tiền đã thu), **không** ghi `order.paid` (không phát vé, không gửi email xác nhận), kết quả có `RefundRequired`. |
| Race huỷ/thanh toán | `FOR SHARE` buộc lệnh huỷ đang mở và webhook xếp hàng nhau: hoặc webhook thấy `CANCELLED`, hoặc đơn `PAID` commit trước khi lệnh huỷ commit, và consumer `event.cancelled` (quét sau đó) thấy đơn này. |
| Sweeper hoàn tiền (`worker.RefundSweeper`, 2 phút một vòng) | Lấy sự kiện đã huỷ ít nhất 10 phút còn đơn `PAID`/`ISSUED`/`REFUNDING`, hoàn theo lô. Gom được cả đơn thanh toán muộn lẫn đơn còn lại khi consumer hết lượt thử (DLQ). |
| Lease hoàn tiền theo đơn (migration `0006_order_refund_claim.sql`, cột `orders.refund_claimed_until`) | `MarkOrderRefundingTx` giờ là giành quyền 2 phút. Bên khác đang giữ thì trả `ErrRefundInProgress` (use case đếm `InProgressCount`, không gọi cổng). Đơn đã `REFUNDED` thì trả `ErrAlreadyRefunded` (trước đây trả `nil`). Ghi lỗi hoàn tiền thì thả lease. Mỗi lần gọi cổng có timeout 10 giây (AC-2), ngắn hơn lease. |
| Web | `payment-client` nhận `/problems/event-cancelled` thành lỗi `EVENT_CANCELLED` (trước đây mọi 409 đều hiện "hết hạn giữ vé"). Màn thanh toán báo "Sự kiện đã bị hủy" và khoá form. |

## Lỗi có sẵn được sửa kèm

Hai tiến trình hoàn tiền cùng một sự kiện (consumer và endpoint Ops gọi tay đã có từ phần 1) có thể gọi
cổng hoàn tiền **hai lần** cho một đơn:

1. Đơn `REFUNDING` được bỏ qua bước đánh dấu, nên hai bên cùng gọi cổng.
2. A đọc danh sách lúc đơn còn `ISSUED`; B hoàn xong; `MarkOrderRefundingTx` trả `nil` cho đơn `REFUNDED`
   nên A vẫn gọi cổng. Bước ghi DB sau đó mới thấy `AlreadyDone`, nhưng tiền đã đi hai lần.

Các cổng không gửi idempotency key thật sang nhà cung cấp (`RefundID` chỉ dùng đặt tên mã giao dịch), nên
không có lớp chặn nào khác. Test `TestRefund_DongThoi_MoiDonGoiCongDungMotLan` (consumer, sweeper và lần gọi
tay chạy đồng thời, `-race`) đỏ trước khi sửa (`ord-01 goi cong hoan tien 2 lan`), xanh 20/20 lần sau khi sửa.

Test cũ `TestRefund_GatewayRejection_ReasonRecorded` khẳng định "đơn REFUNDING không được đánh dấu lại" (quy
tắc 1 ở trên). Đã đổi sang khẳng định chặt hơn: đơn `REFUNDING` phải giành lease đúng một lần trước khi gọi
cổng. `TestEV205_PG_MarkOrderRefundingTx` đổi kỳ vọng cho đơn `REFUNDED` từ `nil` sang `ErrAlreadyRefunded`.

## Kiểm chứng

| Test | Kiểm gì |
|---|---|
| `TestInitiatePayment_SuKienDaHuyThiTuChoi`, `..._NguoiLaVanLa404` | Từ chối HELD và PAYMENT_PENDING, không tạo payment, không đổi đơn; người lạ vẫn 404. |
| `TestHandler_InitiatePayment_EventCancelled_409` | 409 với `type: /problems/event-cancelled`. |
| `TestEV154_PG_SuccessTx_SuKienDaHuy`, `..._SuKienConBan_VanPaid` | Postgres thật: REFUNDING, payment SUCCEEDED, 0 `order.paid`, webhook lặp no-op; sự kiện còn bán vẫn PAID. |
| `TestEV154_PG_SuccessTx_ChoLenhHuyDangMo` | Lệnh huỷ đang mở thì webhook chờ, sau commit thì ra REFUNDING. Bỏ `FOR SHARE` (mutation) thì test đỏ: đơn thành PAID và phát `order.paid`. |
| `TestEV154_PG_MarkOrderRefundingTx_Lease`, `TestEV154_PG_ListCancelledEventsWithRefundableOrders`, `TestEV154_PG_GetOrder_TrangThaiSuKien` | Lease, điều kiện ≥ 10 phút, đọc trạng thái sự kiện. |
| `TestRefundSweeper_DauCuoi_DonThanhToanMuonVaDonConSot` | Webhook muộn và đơn còn sót đều được hoàn, mỗi đơn gọi cổng đúng một lần, không có `order.paid`. |
| `TestRefund_DongThoi_MoiDonGoiCongDungMotLan` | Như mục "Lỗi có sẵn". |
| Web: `payment-client.event-cancelled`, `use-payment-session.event-cancelled`, `payment-handoff-view.event-cancelled` | Mã lỗi riêng, không gửi lại, nút bị khoá, không hiện thông báo hết hạn giữ vé. |

## Còn lại

- Cổng hoàn tiền timeout **sau khi** nhà cung cấp đã hoàn: lease được thả, lần sau gọi lại và có thể hoàn hai
  lần. Chỉ đóng được bằng idempotency key thật của từng cổng (Stripe `Idempotency-Key`, VNPay
  `vnp_RequestId`...) hoặc tra cứu trạng thái hoàn trước khi gọi lại.
- Hold của sự kiện đã huỷ không được trả kho (EV-118). Không ảnh hưởng tiền vì không còn bán.
