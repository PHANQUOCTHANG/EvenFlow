# EV-200 — Toàn vẹn webhook thanh toán và quyền sở hữu đơn khi tạo thanh toán

Nguồn: kiểm thử khám phá ngày 16/12/2026 (tests/report/raw/exploratory/sessions-run1.json, run2.json,
tái hiện 2 lần giống nhau). Tier: **High** (thanh toán, phân quyền).

## Vấn đề
| Lỗi | Hiện tại | Nguyên nhân trong mã |
|---|---|---|
| DEF-EXP-001 | Webhook SUCCESS `amount=1` cho đơn 50.000.000 → đơn PAID, vé phát | `ProcessPaymentSuccessTx` không so `params.AmountCents` với `orders.total_cents`; sandbox `VerifyCallback` còn không đọc tham số `amount` |
| DEF-EXP-002 | Webhook FAILED đến sau khi đã SUCCEEDED → payment FAILED, vé vẫn ISSUED | `ProcessPaymentFailedTx` upsert `status='FAILED'` vô điều kiện |
| DEF-EXP-004 | Buyer B tạo được thanh toán cho đơn của buyer A (200) | `InitiatePayment` chỉ kiểm `event_id`, không kiểm `orders.identity_id` với người gọi |

DEF-EXP-003 (500 khi gửi SUCCESS sau FAILED) là hệ quả của 002; không sửa riêng, chỉ kiểm lại sau khi sửa 002.

## Tiêu chí chấp nhận
- **AC-1** Given đơn HELD/PAYMENT_PENDING tổng T, When webhook SUCCESS có số tiền ≠ T, Then trả **422** (`ErrAmountMismatch`), đơn giữ nguyên trạng thái, payment không thành SUCCEEDED, không ghi outbox `order.paid`, log mức WARN.
- **AC-2** Given như trên, When webhook SUCCESS có số tiền = T, Then đơn PAID, payment SUCCEEDED, có outbox (hành vi cũ, hồi quy).
- **AC-3** When webhook SUCCESS **không có** số tiền (sandbox không gửi `amount`), Then trả 422 như AC-1 (đối chiếu bắt buộc, không có ngoại lệ). Sandbox `VerifyCallback` đọc tham số `amount` (VND, số nguyên) và URL redirect của sandbox kèm `amount` để client chuyển tiếp.
- **AC-4** Given payment của giao dịch đã SUCCEEDED (hoặc đơn đã PAID/ISSUED), When webhook FAILED cùng giao dịch, Then trả **200 `already_processed=true`**, payment giữ SUCCEEDED, đơn không đổi.
- **AC-5** Given payment PENDING, When webhook FAILED, Then payment FAILED (hành vi cũ, hồi quy).
- **AC-6** When người gọi không phải chủ đơn gọi `POST /v1/events/{id}/payments` (kể cả khi đơn đang PAYMENT_PENDING), Then trả **404** "Không tìm thấy đơn hàng" (không lộ đơn tồn tại, giống `GET /v1/orders/{id}` của người khác), không tạo/không trả payment.
  - Làm rõ sau review (CH-1): người khác gửi lại Idempotency-Key của chủ đơn nhận **422** (xung đột idempotency) thay vì 404; không có dữ liệu thanh toán nào bị trả về.
- **AC-7** When không có danh tính (thiếu header danh tính do gateway gắn), Then trả **401**.
- **AC-8** Đường replay `payment_inbox` và job đối soát vẫn hoạt động: đối soát dùng `order.TotalCents` nên khớp; inbox có số tiền sai thì không được đánh PAID (ở lại inbox).
- **AC-9** Chạy lại `tests/exploratory/explore.py` trên stack đã build lại: X12 → 404; X14 → 422 và X15 đơn chưa PAID; X16 → 200 (payment còn PENDING nên ghi FAILED là hợp lệ). Thêm kịch bản đúng thứ tự lỗi gốc: SUCCESS đúng số tiền → FAILED → phải 200 `already_processed=true` và payment vẫn SUCCEEDED; không còn phản hồi 500.

- **AC-4b** (bổ sung sau review kế hoạch, cùng loại lỗi với DEF-EXP-003) Webhook SUCCESS đến khi đơn đã PAID **hoặc ISSUED** → 200 `already_processed=true`, kể cả khi số tiền sai; đơn ở trạng thái khác (CANCELLED...) → **409** thay vì 500. Webhook FAILED cho đơn chưa tồn tại → lưu `payment_inbox` như BR-O6 thay vì 500.

## Ngoài phạm vi
DEF-EXP-003 (sửa riêng nếu còn), DEF-EXP-005, DEF-EXP-006, chữ ký thật của sandbox, thay đổi schema DB (không cần migration).

## Ảnh hưởng tới bộ kiểm thử khác
- Postman API-092..095, JMeter 3.6, k6, demo.sh đều đã gửi `amount` đúng → không đổi.
- Selenium UI-030 (`result_page.send_sandbox_provider_webhook`) chuyển tiếp tham số từ URL redirect, chưa có `amount` → cần TCR thêm `amount` vào danh sách tham số (nhánh feature/testing-report).

## Phê duyệt
- Spec được người dùng (Trần Đình Võ) phê duyệt ngày 16/12/2026, gồm lựa chọn đối chiếu số tiền bắt buộc ở AC-3.
