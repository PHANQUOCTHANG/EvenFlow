# Bảng test case — Thanh toán: khởi tạo, webhook, payment_inbox, đối soát đơn treo, hoàn tiền (EV-151, EV-154)

| Mục | Giá trị |
|---|---|
| Chức năng | Khởi tạo thanh toán (HELD → PAYMENT_PENDING), nhận webhook/IPN từ cổng (sandbox, VNPay, MoMo), webhook lặp lại, webhook đến trước khi có đơn, job đối soát đơn treo quá 15 phút, hoàn tiền khi sự kiện bị huỷ |
| Jira | EV-151 — webhook exactly-once. Liên quan: EV-150 (adapter cổng), EV-152 (`payment_inbox` + replay), EV-153 (job đối soát), EV-154 (hoàn tiền khi huỷ sự kiện) |
| Service | `services/payment` (Go + Postgres) |
| Phiên bản kiểm thử | `develop` @ `d0d8b45` (TC-PM-01 → 15); `feature/EV-151-fix-payment-webhooks` @ `9d84202` (TC-PM-16 → 21) |
| Ngày chạy | 2026-12-13 |
| Mức kiểm thử | Tích hợp: use case, repository Postgres và adapter cổng thanh toán **thật** trên Postgres thật (testcontainers, đủ migration). Trước lần này repository Postgres của payment (~1.100 dòng) **chưa có test nào** chạy trên Postgres thật; unit test chỉ chạy trên repository giả trong bộ nhớ |
| Kỹ thuật | Kiểm thử chuyển trạng thái (HELD → PAYMENT_PENDING → PAID / CANCELLED), kiểm thử đồng thời (20 webhook trùng; webhook đua với job đối soát, 20 vòng; 5 lần hoàn tiền chạy cùng lúc), kiểm thử dựa trên đặc tả của cổng (IPN VNPay / MoMo đúng bộ trường cổng thật gửi, ký bằng hàm ký của adapter), kiểm thử đột biến |

> Định dạng tạm thời. Khi có mẫu của môn học, chuyển nội dung sang đúng mẫu (xem `README.md` §8).

---

## 1. Quy tắc nghiệp vụ được kiểm

Nguồn: `docs/01-nghiep-vu.md` §2.3.

| Mã | Nội dung tóm tắt |
|---|---|
| BR-O2 | Chỉ thanh toán được khi hold còn hạn |
| BR-O6 | Webhook exactly-once: `payments (provider, provider_txn_id)` UNIQUE, webhook lặp lại là no-op. Webhook đến trước khi đơn tồn tại → lưu `payment_inbox`, replay sau |
| BR-O7 | Trả kho idempotent |
| Đối soát | Quá 15 phút không có webhook → hỏi cổng: đã thu tiền → PAID (tự chữa); chưa thu → CANCELLED, trả kho |
| Hoàn tiền | `ISSUED --organizer huỷ sự kiện--> REFUNDING --> REFUNDED` (`01-nghiep-vu.md` §2.3). Mỗi đơn hoàn đúng một lần; chỉ ghi `REFUNDED` khi cổng đã hoàn |

## 2. Môi trường và cách chạy lại

| Thành phần | Phiên bản |
|---|---|
| Hệ điều hành | Windows 11, Docker Desktop 28.4.0 |
| Go | 1.26.9 (`GOTOOLCHAIN=local`) |
| Postgres | `postgres:16-alpine`, chạy toàn bộ `migrations/` (testcontainers) |

```bash
cd services/payment
go test -tags integration -count=1 -v ./test/paymentflow/               # test mới (TC-PM-01 → 21)
go test -tags integration -count=5 -race ./test/paymentflow/            # độ ổn định
go test ./... -count=1                                                  # unit
```

Dữ liệu: mỗi test tạo sự kiện riêng, hạng vé giá 500.000 đ, 10 vé trên 1 bucket. Đơn HELD được seed giống
`PersistHold` của ticketing (trừ kho, tạo đơn, dòng đơn, `seat_holds`). Cổng VNPay / MoMo dùng adapter thật
với secret test; IPN được dựng **đúng bộ trường cổng thật gửi về**: `vnp_TxnRef` là mã ta gửi đi, `vnp_OrderInfo`
lặp lại nguyên văn chuỗi ta gửi đi, `vnp_TransactionNo` / `transId` là mã giao dịch do cổng cấp (khác mã ta
lưu lúc khởi tạo). Webhook sandbox mang đúng `provider_txn_id` mà sandbox cấp lúc khởi tạo.

Hoàn tiền (TC-PM-16 → 21, `test/paymentflow/refund_test.go`): đơn được đưa tới PAID bằng đúng luồng thật
(khởi tạo + webhook / IPN), rồi `UPDATE events SET status = 'CANCELLED'` giống event service huỷ sự kiện. Vé
ISSUED được tạo trực tiếp trong bảng `tickets`, giống ticketing phát vé. TC-PM-18 bọc sandbox bằng một cổng
đếm số lần gọi `RefundPayment` và làm chậm mỗi lần 50 ms như cổng thật.

## 3. Tổng hợp kết quả

| Lần chạy | Số ca | Đạt | Không đạt |
|---|---|---|---|
| Tích hợp **mới** `test/paymentflow` (TC-PM-01 → TC-PM-13) | 13 | 10 | **3** (TC-PM-07, 08, 13) |
| Độ ổn định: `paymentflow` × 5 lần, bật `-race` | 65 | 50 | 15 (đều là 3 ca trên, fail **mọi** lần; không có data race) |
| Sau bản sửa DEF-PM-01/02/03 (nhánh `feature/EV-151-fix-payment-webhooks`): TC-PM-01 → TC-PM-15 × 5 lần, bật `-race` | 75 | 75 | 0 |
| Unit payment (`go test ./...`, tính cả test con) | 107 | 107 | 0 |
| Hoàn tiền **mới** (TC-PM-16 → TC-PM-21, TC-PM-20 gồm 2 ca con vnpay / momo) | 6 | 2 | **4** (TC-PM-18, 19, 20, 21) |
| Sau bản sửa DEF-PM-04 → 07: TC-PM-01 → TC-PM-21 × 5 lần, bật `-race` | 105 | 105 | 0 |
| Unit payment sau bản sửa (`go test -race ./...`) | 108 | 108 | 0 |

Kết luận: **10/13 test case đạt**. Phát hiện **3 lỗi sản phẩm**, trong đó 2 lỗi làm thanh toán qua VNPay / MoMo
**không bao giờ được ghi nhận qua webhook**, và 1 lỗi cho khách **nhận vé không trả tiền** (§6).

Hoàn tiền: **2/6 test case đạt**. Phát hiện **4 lỗi sản phẩm** (DEF-PM-04 → 07): hoàn tiền hai lần ở phía cổng
khi chạy trùng, hoàn sạch một sự kiện **chưa** bị huỷ, ghi "đã hoàn" cho đơn VNPay / MoMo mà khách **chưa nhận
lại đồng nào**, và đơn lỗi chặn mãi các đơn sau.

## 4. Bảng test case tổng hợp

Test tự động có tiền tố `TestThanhToan_`, trong `services/payment/test/paymentflow/paymentflow_test.go`;
riêng TC-PM-16 → 21 có tiền tố `TestHoanTien_`, trong `refund_test.go` cùng thư mục.

| ID | Tên test case | Quy tắc | Ưu tiên | Test tự động | Kết quả |
|---|---|---|---|---|---|
| TC-PM-01 | Khởi tạo: HELD → PAYMENT_PENDING, một payment PENDING đúng số tiền | EV-150 | Cao | `KhoiTaoChuyenPaymentPending` | Đạt |
| TC-PM-02 | Không khởi tạo được khi hết hạn giữ ghế hoặc sai số tiền | BR-O2 | Cao | `TuChoiKhiHetHanHoacSaiSoTien` | Đạt |
| TC-PM-03 | Webhook sandbox thành công → PAID, payment SUCCEEDED, 1 outbox `order.paid` | BR-O6 | Cao | `WebhookSandboxThanhCong` | Đạt |
| TC-PM-04 | Webhook lặp lại (20 đồng thời + 1 tuần tự) chỉ ghi nhận một lần | BR-O6 | Cao | `WebhookLapLaiExactlyOnce` | Đạt |
| TC-PM-05 | Webhook báo thất bại → payment FAILED, đơn không thành PAID | EV-151 | Cao | `WebhookThatBaiKhongThanhPaid` | Đạt |
| TC-PM-06 | IPN VNPay bị sửa số tiền sau khi ký bị từ chối | EV-151 | Cao | `ChuKySaiBiTuChoi` | Đạt |
| TC-PM-07 | IPN VNPay thành công → đơn PAID | EV-150, BR-O6 | **Rất cao** | `IPNVNPayThanhCong` | **Không đạt** → DEF-PM-01, DEF-PM-02 |
| TC-PM-08 | IPN MoMo thành công → đơn PAID | EV-150, BR-O6 | **Rất cao** | `IPNMoMoThanhCong` | **Không đạt** → DEF-PM-02 |
| TC-PM-09 | Webhook đến trước khi có đơn → `payment_inbox`, lặp lại không nhân bản; replay → PAID một lần | BR-O6, EV-152 | Cao | `WebhookTruocKhiCoDonLuuInboxRoiReplay` | Đạt |
| TC-PM-10 | Đơn treo > 15 phút, cổng báo chưa thu → CANCELLED, trả kho một lần; đơn mới không bị đụng; webhook muộn không hồi sinh đơn | EV-153, BR-O7 | Cao | `DoiSoatHuyDonTreoTraKhoMotLan` | Đạt |
| TC-PM-11 | Đơn treo, cổng báo đã thu → tự chữa thành PAID, không trả kho | EV-153 | Cao | `DoiSoatTuChuaThanhPaid` | Đạt |
| TC-PM-12 | Webhook thành công đua với job đối soát huỷ (20 vòng): không bao giờ "PAID mà kho đã trả" | BR-O1, BR-O7 | Cao | `WebhookDuaVoiDoiSoat` | Đạt |
| TC-PM-13 | Khách mở trang VNPay / MoMo rồi bỏ đi: đối soát không được chuyển đơn sang PAID; huỷ đơn và trả kho | EV-153 | **Rất cao** | `DoiSoatKhongChoPaidKhiKhachBoDi` (vnpay, momo) | **Không đạt** → DEF-PM-03 |
| TC-PM-14 | VNPay gửi lại cùng IPN: lần hai là no-op, một payment mang mã giao dịch của VNPay | BR-O6 | Cao | `IPNVNPayLapLaiChiGhiMotLan` | Thêm sau bản sửa — Đạt |
| TC-PM-15 | IPN VNPay báo thất bại (khách huỷ, mã 24) → payment FAILED, đơn không PAID | EV-151 | Cao | `IPNVNPayThatBai` | Thêm sau bản sửa — Đạt |
| TC-PM-16 | Sự kiện bị huỷ → mọi đơn PAID / ISSUED: đơn, payment, vé sang REFUNDED, 1 outbox `payment.refunded`; chạy lại là no-op | EV-154, BR-O7 | **Rất cao** | `SuKienHuyHoanMoiDonMotLan` | Đạt |
| TC-PM-17 | Cổng từ chối hoàn một đơn → đơn đó ở REFUNDING, tiền chưa ghi là đã hoàn, có `refund_last_error`; đơn khác vẫn hoàn; cổng nhận lại thì chạy lại hoàn nốt | EV-154 | Cao | `CongTuChoiGiuRefundingRoiThuLai` | Đạt |
| TC-PM-18 | 5 lần kích hoạt hoàn tiền chạy cùng lúc → mỗi đơn chỉ gọi cổng hoàn **một** lần | EV-154 | **Rất cao** | `ChayDongThoiKhongHoanHaiLan` | **Không đạt** → DEF-PM-04 |
| TC-PM-19 | Sự kiện **chưa** huỷ (ON_SALE) → từ chối, không hoàn đơn nào | EV-154 | **Rất cao** | `KhongHoanSuKienChuaHuy` | **Không đạt** → DEF-PM-05 |
| TC-PM-20 | Đơn trả qua VNPay / MoMo → chưa gọi API hoàn tiền thật thì không được ghi REFUNDED | EV-154 | **Rất cao** | `VNPayMoMoKhongGhiHoanKhiChuaGoiCong` (vnpay, momo) | **Không đạt** → DEF-PM-06 |
| TC-PM-21 | Đơn bị cổng từ chối liên tục không chặn các đơn sau (lô 2, 2 đơn đầu luôn lỗi, chạy 3 lần → đơn thứ 3 được hoàn) | EV-154 | Cao | `DonLoiKhongChanDonSau` | **Không đạt** → DEF-PM-07 |

## 5. Chi tiết test case

### TC-PM-01 — Khởi tạo thanh toán

| | |
|---|---|
| Tiền điều kiện | Đơn HELD 2 vé (1.000.000 đ) |
| Bước | Khởi tạo thanh toán qua sandbox |
| Kết quả mong đợi | Đơn `PAYMENT_PENDING`; payment `PENDING`, `amount_cents = 1000000`, `provider_txn_id` đúng mã sandbox trả về |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-PM-02 — Từ chối khi hết hạn hoặc sai số tiền

| | |
|---|---|
| Tiền điều kiện | (a) Đơn HELD 1 vé; (b) đơn HELD có `expires_at` đã qua 1 giây |
| Bước | (a) Khởi tạo với số tiền thiếu 1 đồng; (b) khởi tạo đúng số tiền |
| Kết quả mong đợi | Cả hai bị từ chối; hai đơn vẫn `HELD`, không có payment nào |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-PM-03 — Webhook sandbox thành công

| | |
|---|---|
| Tiền điều kiện | Đơn 2 vé đã khởi tạo thanh toán sandbox |
| Bước | Gửi webhook `status=SUCCESS` với `payment_id`, `provider_txn_id` sandbox đã cấp |
| Kết quả mong đợi | Đơn `PAID`; **đúng 1** payment (bản ghi PENDING được cập nhật thành SUCCEEDED, không chèn thêm); 1 outbox `order.paid` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-PM-04 — Webhook lặp lại exactly-once

| | |
|---|---|
| Tiền điều kiện | Đơn 1 vé đã khởi tạo thanh toán sandbox |
| Bước | 1. 20 goroutine gửi cùng một webhook thành công cùng lúc<br>2. Gửi lại lần nữa |
| Kết quả mong đợi | Không lời gọi nào lỗi; lần 2 trả `already_done = true`; đơn `PAID`, 1 payment SUCCEEDED, 1 outbox `order.paid` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |
| Ghi chú | Kiểm đột biến: bỏ `FOR UPDATE` và điều kiện `status IN ('HELD','PAYMENT_PENDING')` trong `ProcessPaymentSuccessTx` thì test đỏ (`outbox order.paid = 2`); hoàn nguyên thì xanh 10/10 lần |

### TC-PM-05 — Webhook thất bại

| | |
|---|---|
| Tiền điều kiện | Đơn 1 vé đã khởi tạo thanh toán sandbox |
| Bước | Gửi webhook `status=FAILED` |
| Kết quả mong đợi | Payment `FAILED`; đơn vẫn `PAYMENT_PENDING` (chờ đối soát); không có outbox `order.paid` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-PM-06 — Chữ ký sai

| | |
|---|---|
| Tiền điều kiện | Đơn đã khởi tạo thanh toán VNPay |
| Bước | Gửi IPN VNPay hợp lệ nhưng sửa `vnp_Amount` thành 100 sau khi ký |
| Kết quả mong đợi | Bị từ chối (`ErrInvalidSignature`); đơn vẫn `PAYMENT_PENDING` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-PM-07 — IPN VNPay thành công

| | |
|---|---|
| Tiền điều kiện | Đơn 2 vé đã khởi tạo thanh toán VNPay (payment lưu `provider_txn_id = vnp_<payment_id>`) |
| Bước | Gửi IPN như VNPay gửi: `vnp_TxnRef = payment_id`, `vnp_OrderInfo` = chuỗi đã gửi đi, `vnp_TransactionNo = 14000007`, `vnp_ResponseCode = 00`, chữ ký đúng |
| Kết quả mong đợi | Đơn `PAID`, 1 payment SUCCEEDED, 1 outbox `order.paid` |
| Kết quả thực tế | Lỗi `invalid input syntax for type uuid: "Thanh toan don hang 50cd… su kien 35f1…"`. Đơn vẫn `PAYMENT_PENDING` |
| Trạng thái | **Không đạt** → DEF-PM-01; sửa xong DEF-PM-01 vẫn sẽ gặp DEF-PM-02 (xem ghi chú) |
| Ghi chú | Thử riêng (không đưa vào bộ test): ký lại IPN với `vnp_OrderInfo` = đúng mã đơn thì lỗi chuyển thành `duplicate key value violates unique constraint "payments_pkey"`, đơn vẫn `PAYMENT_PENDING` |

### TC-PM-08 — IPN MoMo thành công

| | |
|---|---|
| Tiền điều kiện | Đơn 1 vé đã khởi tạo thanh toán MoMo (payment lưu `provider_txn_id = momo_<payment_id>`) |
| Bước | Gửi IPN như MoMo gửi: `orderId` = mã đơn, `requestId = payment_id`, `transId = 4100000008`, `resultCode = 0`, chữ ký đúng |
| Kết quả mong đợi | Đơn `PAID` |
| Kết quả thực tế | Lỗi `duplicate key value violates unique constraint "payments_pkey"`. Đơn vẫn `PAYMENT_PENDING` |
| Trạng thái | **Không đạt** → DEF-PM-02 |

### TC-PM-09 — Webhook đến trước khi có đơn

| | |
|---|---|
| Tiền điều kiện | Mã đơn X (UUID) chưa tồn tại |
| Bước | 1. Gửi webhook thành công cho X hai lần<br>2. Tạo đơn HELD với đúng mã X<br>3. Chạy replay inbox hai lần |
| Kết quả mong đợi | Bước 1: cả hai lần trả `stored_in_inbox`, inbox chỉ 1 dòng. Bước 3: đơn `PAID` (1 payment, 1 outbox), dòng inbox có `processed_at` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-PM-10 — Đối soát huỷ đơn treo

| | |
|---|---|
| Tiền điều kiện | Đơn A 3 vé `PAYMENT_PENDING` cập nhật lần cuối 16 phút trước; đơn B 1 vé vừa khởi tạo. Sandbox trả "thất bại" khi hỏi cả hai |
| Bước | 1. Chạy job đối soát 3 lần<br>2. Gửi webhook thành công muộn cho A |
| Kết quả mong đợi | A `CANCELLED`, tồn kho tăng đúng 3, payment `FAILED`, 1 outbox `hold.released`. B vẫn `PAYMENT_PENDING`. Sau webhook muộn A vẫn `CANCELLED` (ghế đã trả, không được bán lần hai) |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-PM-11 — Đối soát tự chữa thành PAID

| | |
|---|---|
| Tiền điều kiện | Đơn 2 vé treo 16 phút; sandbox trả "đã thu tiền" |
| Bước | Chạy job đối soát 2 lần |
| Kết quả mong đợi | Đơn `PAID`, 1 payment SUCCEEDED, 1 outbox `order.paid`; tồn kho không đổi |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-PM-12 — Webhook đua với đối soát

| | |
|---|---|
| Tiền điều kiện | Mỗi vòng: đơn 2 vé treo 16 phút, sandbox trả "thất bại" khi hỏi |
| Bước | Cùng lúc gửi webhook thành công và chạy job đối soát; lặp 20 vòng |
| Kết quả mong đợi | Mỗi vòng đúng một trong hai: (PAID, kho 8) hoặc (CANCELLED, kho 10). Không bao giờ PAID mà kho đã trả |
| Kết quả thực tế | Như mong đợi, cả 20 vòng × 5 lần chạy |
| Trạng thái | **Đạt** |

### TC-PM-13 — Khách bỏ trang thanh toán

| | |
|---|---|
| Tiền điều kiện | Đơn 2 vé đã khởi tạo thanh toán VNPay (và MoMo); khách không trả tiền, cổng không gửi IPN; đơn treo 16 phút |
| Bước | Chạy job đối soát |
| Kết quả mong đợi | Đơn **không** thành `PAID` (chưa xác minh được tiền). Sau khi chốt cách sửa DEF-PM-03: đơn `CANCELLED`, tồn kho tăng đúng 2 |
| Kết quả thực tế | Đơn thành `PAID` ở cả VNPay và MoMo |
| Trạng thái | **Không đạt** → DEF-PM-03 |

### TC-PM-16 — Hoàn tiền khi sự kiện bị huỷ

| | |
|---|---|
| Tiền điều kiện | Sự kiện có 2 đơn đã thanh toán qua sandbox: đơn A 1 vé (PAID), đơn B 2 vé đã phát vé (ISSUED, 2 vé ISSUED). Sự kiện chuyển CANCELLED |
| Bước | 1. Chạy hoàn tiền cho sự kiện<br>2. Chạy lại lần nữa |
| Kết quả mong đợi | Lần 1: hoàn 2 đơn, tổng 1.500.000 đ; mỗi đơn REFUNDED, payment REFUNDED có `refund_txn_id`, mọi vé REFUNDED, đúng 1 outbox `payment.refunded`. Lần 2: không hoàn thêm, outbox vẫn 1 |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-PM-17 — Cổng từ chối hoàn, thử lại

| | |
|---|---|
| Tiền điều kiện | Sự kiện đã huỷ, 2 đơn PAID qua sandbox; sandbox cấu hình từ chối hoàn đơn X |
| Bước | 1. Chạy hoàn tiền<br>2. Cho sandbox chấp nhận đơn X, chạy lại |
| Kết quả mong đợi | Lần 1: 1 hoàn, 1 lỗi; đơn X ở REFUNDING, payment vẫn SUCCEEDED, có `refund_last_error`, không có outbox. Lần 2: đơn X REFUNDED |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-PM-18 — Hai lần hoàn tiền chạy cùng lúc

| | |
|---|---|
| Tiền điều kiện | Sự kiện đã huỷ, 2 đơn PAID; cổng đếm số lần gọi hoàn, mỗi lần mất 50 ms |
| Bước | Kích hoạt hoàn tiền 5 lần cùng lúc (ops bấm lại, client HTTP tự retry khi hết thời gian chờ) |
| Kết quả mong đợi | Mỗi đơn chỉ được yêu cầu cổng hoàn **1** lần; DB REFUNDED, 1 outbox |
| Kết quả thực tế | DB đúng (REFUNDED, 1 outbox), nhưng cổng bị gọi hoàn **5 lần cho mỗi đơn** |
| Trạng thái | **Không đạt** → DEF-PM-04 |

### TC-PM-19 — Không hoàn tiền sự kiện chưa huỷ

| | |
|---|---|
| Tiền điều kiện | Sự kiện ON_SALE, 1 đơn PAID |
| Bước | Gọi hoàn tiền với id sự kiện đó |
| Kết quả mong đợi | Bị từ chối (`ErrEventNotCancelled`, HTTP 409); đơn vẫn PAID, payment SUCCEEDED, không outbox |
| Kết quả thực tế | Đơn bị hoàn: REFUNDED, payment REFUNDED, có outbox `payment.refunded` |
| Trạng thái | **Không đạt** → DEF-PM-05 |

### TC-PM-20 — Đơn VNPay / MoMo: không ghi "đã hoàn" khi chưa gọi cổng

| | |
|---|---|
| Tiền điều kiện | Đơn 1 vé trả qua VNPay (ca con thứ hai: MoMo) bằng IPN đúng bộ trường cổng thật gửi; sự kiện huỷ |
| Bước | Chạy hoàn tiền |
| Kết quả mong đợi | Adapter chưa gọi API hoàn tiền thật nên đơn **không** được ghi REFUNDED: đơn REFUNDING, payment SUCCEEDED, không outbox, báo 1 đơn lỗi để ops xử lý |
| Kết quả thực tế | Đơn REFUNDED, payment REFUNDED, outbox `payment.refunded` phát đi (khách sẽ nhận thông báo "đã hoàn tiền") |
| Trạng thái | **Không đạt** → DEF-PM-06 |

### TC-PM-21 — Đơn lỗi không chặn đơn sau

| | |
|---|---|
| Tiền điều kiện | Sự kiện huỷ, 3 đơn PAID (tạo theo thứ tự 1, 2, 3); cổng luôn từ chối đơn 1 và 2 |
| Bước | Chạy hoàn tiền 3 lần, lô 2 đơn/lần |
| Kết quả mong đợi | Đơn 3 được hoàn (REFUNDED) |
| Kết quả thực tế | Đơn 3 vẫn PAID: lần nào cũng chỉ lấy lại đúng 2 đơn lỗi |
| Trạng thái | **Không đạt** → DEF-PM-07 |

## 6. Lỗi phát hiện

### DEF-PM-01 — IPN VNPay lấy mã đơn từ `vnp_OrderInfo`, là một câu mô tả chứ không phải mã đơn

| | |
|---|---|
| Mức độ | **Nghiêm trọng**: mọi thanh toán VNPay thành công đều không được ghi nhận qua IPN |
| Phát hiện bởi | TC-PM-07 |
| Vị trí | `services/payment/internal/adapter/gateway/vnpay.go`: `VerifyCallback` lấy `orderID = params["vnp_OrderInfo"]`, trong khi `InitiatePayment` đặt `vnp_OrderInfo = "Thanh toan don hang <order> su kien <event>"` |
| Thực tế | Use case thấy `orderID` khác rỗng nên **không** tra đơn theo `payment_id` (`vnp_TxnRef`), rồi truyền câu mô tả vào truy vấn `WHERE id = $1` của cột UUID → lỗi SQL, trả lỗi cho VNPay |
| Vì sao chưa ai thấy | Unit test của use case (`process_webhook_test.go`) luôn kèm trường `order_id` trong callback, trường mà VNPay thật **không** gửi; unit test adapter chỉ kiểm chữ ký, không kiểm mã đơn đọc ra. E2E dùng sandbox |
| Đề xuất sửa | Bỏ việc đọc mã đơn từ `vnp_OrderInfo`; để use case tra đơn theo `payment_id` (`vnp_TxnRef`, ta tự sinh và VNPay trả nguyên) |

### DEF-PM-02 — Mã giao dịch của cổng khác mã lưu lúc khởi tạo → trùng khoá chính `payments`, không ghi nhận được

| | |
|---|---|
| Mức độ | **Nghiêm trọng**: mọi thanh toán MoMo (và VNPay, sau khi sửa DEF-PM-01) thành công đều không được ghi nhận qua IPN |
| Phát hiện bởi | TC-PM-08 (và phần thử riêng của TC-PM-07) |
| Vị trí | `services/payment/internal/adapter/postgres/repository.go`, `ProcessPaymentSuccessTx` (dòng ~314-360) |
| Thực tế | Lúc khởi tạo, payment lưu `id = payment_id`, `provider_txn_id = vnp_<payment_id>` / `momo_<payment_id>` (tự đặt). IPN thật mang mã của cổng (`vnp_TransactionNo`, `transId`) nên bước kiểm "đã SUCCEEDED chưa" không thấy gì; câu `INSERT … ON CONFLICT (provider, provider_txn_id)` chèn lại với **cùng `id`** → vi phạm khoá chính, mà `ON CONFLICT` chỉ bắt ràng buộc `(provider, provider_txn_id)`. Nhánh `UPDATE` dự phòng phía sau không bao giờ chạy được: sau một câu lỗi, Postgres huỷ cả transaction |
| Vì sao chưa ai thấy | Sandbox trả về đúng `provider_txn_id` nó đã cấp lúc khởi tạo, nên luôn đi vào nhánh `ON CONFLICT`; unit test chạy trên repository giả trong bộ nhớ, không có khoá chính |
| Đề xuất sửa | Khi webhook có `payment_id` khớp một payment PENDING của đơn: `UPDATE` bản ghi đó (status, `provider_txn_id` = mã của cổng, `raw_payload`) thay vì `INSERT`; chỉ `INSERT` khi không có bản ghi nào. Bỏ nhánh "thử UPDATE sau khi INSERT lỗi" (dùng SAVEPOINT nếu thật sự cần) |

### DEF-PM-03 — Đối soát "hỏi" VNPay / MoMo bằng hàm giả luôn trả "đã thu tiền": khách bỏ trang vẫn nhận vé

| | |
|---|---|
| Mức độ | **Nghiêm trọng**: thất thoát doanh thu; vé phát cho người không trả tiền, chiếm chỗ của người mua thật |
| Phát hiện bởi | TC-PM-13 |
| Vị trí | `services/payment/internal/adapter/gateway/vnpay.go` và `momo.go`, `QueryPayment`: không gọi API của cổng, luôn trả `StatusSucceeded` |
| Tái hiện | 1. Khách chọn VNPay hoặc MoMo, được chuyển sang trang cổng<br>2. Khách đóng trang, không trả tiền<br>3. 15 phút sau job đối soát chạy |
| Thực tế | Đơn `PAID`, outbox `order.paid` được ghi → ticketing phát vé |
| Liên quan | Lỗi này cũng "che" DEF-PM-01 / 02: khách trả tiền thật qua VNPay / MoMo vẫn nhận được vé sau ~15 phút, nhưng chỉ vì **mọi** đơn VNPay / MoMo treo đều bị coi là đã trả |
| Đề xuất sửa | Chưa có tích hợp API tra cứu thật (QueryDR của VNPay, `/query` của MoMo) thì `QueryPayment` phải trả **lỗi** (job đối soát hiện coi lỗi là "bỏ qua, thử lại sau") chứ không trả "thành công". Khi tích hợp thật, phải tra cứu bằng mã ta gửi đi (`vnp_TxnRef`, `orderId`/`requestId`) |

### Bản sửa (nhánh `feature/EV-151-fix-payment-webhooks`)

| Lỗi | Cách sửa |
|---|---|
| DEF-PM-01 | Adapter VNPay và use case webhook không còn đọc `vnp_OrderInfo` làm mã đơn; use case tra đơn theo `payment_id` (`vnp_TxnRef`) |
| DEF-PM-02 | Hàm `savePayment` dùng chung cho nhánh thành công và thất bại: webhook mang `payment_id` khớp payment của đúng đơn, đúng cổng thì **cập nhật** bản ghi đó (kể cả `provider_txn_id` = mã của cổng); không có thì chèn mới với id do Postgres sinh. Bỏ nhánh "UPDATE sau khi INSERT lỗi" vốn không chạy được. Nhánh thất bại có cùng lỗi trùng khoá nên được sửa cùng (TC-PM-15). IPN thất bại đến muộn không được hạ payment đã SUCCEEDED / REFUNDED (TC-PM-14; bỏ điều kiện này thì test đỏ) |
| DEF-PM-03 | Đã chốt với chủ dự án: chưa tích hợp API tra cứu thật thì `QueryPayment` của VNPay / MoMo trả **thất bại**. Đến lúc job hỏi là đã quá 15 phút không có IPN thành công, nên đơn bị huỷ và trả kho, khách giữ ghế lại được. Rủi ro còn lại: IPN thành công về **sau** khi huỷ thì đơn vẫn huỷ (đúng, ghế đã trả) nhưng khách đã mất tiền; chưa có quy trình ghi nhận để hoàn (xem §7). Hai unit test `TestVNPayGateway_QueryPayment`, `TestMoMoGateway_QueryPayment` khẳng định hành vi cũ ("thành công") nên được đổi theo yêu cầu mới |

Kiểm lại: tạm bỏ phần sửa trong mã sản phẩm thì TC-PM-07, 08, 13, 14, 15 đều đỏ; áp lại thì cả 15 ca đạt 5/5
lần (bật `-race`), unit payment đều đạt.

### DEF-PM-04 — Hoàn tiền chạy trùng gọi cổng hoàn nhiều lần cho cùng một đơn

| | |
|---|---|
| Mức độ | **Nghiêm trọng**: hoàn tiền nhiều lần (thất thoát) nếu cổng không tự chặn trùng |
| Phát hiện bởi | TC-PM-18 |
| Vị trí | `services/payment/internal/app/refund_event.go` + `MarkOrderRefundingTx` (repository) |
| Thực tế | `MarkOrderRefundingTx` trả "được" cả khi đơn **đã** REFUNDING, nên mọi lần chạy đang song song đều đi tiếp và gọi `RefundPayment`. Chỉ bước ghi DB là idempotent (khoá `FOR UPDATE`, lần sau thấy REFUNDED) |
| Vì sao chưa ai thấy | Unit test `ConcurrentRetry_Safe` đếm số đơn **ghi** REFUNDED (luôn 1), không đếm số lần gọi cổng |

### DEF-PM-05 — Hoàn tiền không kiểm sự kiện đã bị huỷ

| | |
|---|---|
| Mức độ | **Nghiêm trọng**: một lần gọi nhầm id (hoặc gọi trước khi event service huỷ xong) hoàn sạch một sự kiện đang bán |
| Phát hiện bởi | TC-PM-19 |
| Vị trí | `refund_event.go`, `Execute`: chỉ nhận `event_id`, không đọc trạng thái sự kiện |
| Ghi chú | Endpoint `/v1/events/{id}/refund` và `/internal/events/{id}/refund` **không** đi qua gateway (không có route), nên chỉ dịch vụ nội bộ gọi được; lỗi vẫn là thiếu một hàng rào nghiệp vụ |

### DEF-PM-06 — Hoàn tiền VNPay / MoMo bằng hàm giả luôn trả "đã hoàn": khách không nhận lại tiền

| | |
|---|---|
| Mức độ | **Nghiêm trọng**: sự kiện bị huỷ, hệ thống ghi đơn REFUNDED và phát `payment.refunded` (khách được báo đã hoàn) trong khi **không có lệnh hoàn nào gửi tới cổng** |
| Phát hiện bởi | TC-PM-20 |
| Vị trí | `gateway/vnpay.go` và `gateway/momo.go`, `RefundPayment`: tính chữ ký rồi trả `StatusRefunded`, không gọi API |
| Liên quan | Cùng loại với DEF-PM-03 (`QueryPayment` giả). `stripe.go` cũng giả như vậy, nhưng Stripe không bật trong luồng mua vé (§7) |

### DEF-PM-07 — Đơn bị cổng từ chối liên tục chặn mãi các đơn sau

| | |
|---|---|
| Mức độ | Trung bình: sự kiện có nhiều đơn lỗi hơn kích thước lô (mặc định 50) thì các đơn còn lại không bao giờ được hoàn, dù chạy lại bao nhiêu lần |
| Phát hiện bởi | TC-PM-21 |
| Vị trí | `repository.go`, `GetPaidOrdersByEvent`: `ORDER BY o.created_at` và giữ đơn REFUNDING trong danh sách, nên đơn lỗi cũ nhất luôn đứng đầu lô |

### Bản sửa DEF-PM-04 → 07 (cùng nhánh)

| Lỗi | Cách sửa |
|---|---|
| DEF-PM-04 | Thay `MarkOrderRefundingTx` bằng `ClaimOrderRefundTx`: trong một transaction khoá đơn `FOR UPDATE`, chuyển REFUNDING và đặt lease `refund_lease_until` (5 phút) lên payment SUCCEEDED. Lần chạy thấy lease còn hạn thì **bỏ qua**, không gọi cổng. Cổng từ chối thì `ProcessRefundFailedTx` trả lease để lần sau thử lại (TC-PM-17). Tiến trình chết giữa chừng thì lease tự hết hạn; `RefundID` cố định theo đơn (`ref-<order>`) để cổng chặn trùng |
| DEF-PM-05 | Use case đọc `events.status`: không phải `CANCELLED` → `ErrEventNotCancelled` (HTTP 409); không tồn tại → `ErrEventNotFound` (404). Không đụng đơn nào |
| DEF-PM-06 | Áp **cùng nguyên tắc đã chốt cho DEF-PM-03**: chưa tích hợp API hoàn tiền thật thì `RefundPayment` của VNPay / MoMo trả **thất bại**. Đơn ở REFUNDING kèm `refund_last_error`, kết quả báo đơn lỗi, ops hoàn tay rồi xử lý tiếp. Hai unit test `TestVNPayGateway_RefundPayment`, `TestMoMoGateway_RefundPayment` và hai unit test use case (`ScanEligibleOrders`, `Success_FullLifecycle`) khẳng định hành vi cũ nên được đổi. Chủ dự án đã xác nhận cách xử lý này (2026-12-13) |
| DEF-PM-07 | `GetPaidOrdersByEvent` sắp theo lần thử hoàn gần nhất (`refund_attempt_at`), đơn chưa thử đứng trước, rồi mới `created_at`: đơn lỗi xoay vòng xuống cuối lô |

Kiểm lại: trước bản sửa TC-PM-18, 19, 20, 21 đỏ (kết quả thực tế ở §5); sau bản sửa cả 21 ca đạt 5/5 lần
(bật `-race`), unit payment 108/108 (thêm `TestRefundCancelledEvent_RejectsEventNotCancelled`).

### Lỗi của chính bộ test (đã sửa)

Bản đầu của TC-PM-06/07/08 dùng mã giao dịch của cổng **cố định** (`14000007`, …). Postgres dùng chung cả
tiến trình, nên khi chạy lặp (`-count=5`), từ lần thứ hai mã đó đã thuộc đơn của lần trước và vấp
`UNIQUE (provider, provider_txn_id)`: test chỉ đạt lần đầu. Cổng thật không cấp trùng mã, nên đây là lỗi dữ
liệu test. Đã đổi sang mã sinh mới mỗi lần (`gwTxn`).

## 7. Chưa kiểm trong lần này

| Tình huống | Ghi chú |
|---|---|
| Tích hợp API hoàn tiền / tra cứu thật của VNPay, MoMo | Hiện cả hai trả "thất bại" có chủ đích (DEF-PM-03, DEF-PM-06); khi tích hợp phải viết lại TC-PM-13, TC-PM-20 |
| Stripe | Adapter có, nhưng không bật trong luồng mua vé hiện tại. `QueryPayment` và `RefundPayment` của Stripe cũng là hàm giả luôn trả "thành công" như DEF-PM-03 / 06: phải sửa trước khi bật |
| Hoàn tiền khi đơn có nhiều payment | `ProcessRefundSuccessTx` cập nhật **mọi** payment của đơn sang REFUNDED (`WHERE order_id = …`), kể cả lần thử FAILED trước đó. Luồng hiện tại không tạo được đơn như vậy (khởi tạo lại trả payment cũ) nên chưa có ca kiểm |
| Endpoint hoàn tiền qua HTTP | Ở đây gọi thẳng use case; mã 404 / 409 mới thêm có unit test `TestHandler_RefundEvent_Errors` |
| Chống replay theo cửa sổ thời gian của webhook | Đã có unit test `process_webhook_test.go` |
| Gọi qua HTTP (`/webhooks/{provider}`, mã trả về cho cổng) | Ở đây gọi thẳng use case; mã HTTP đã có unit test `handler_test.go` |
| Webhook thành công cho đơn đã `CANCELLED` (khách bị trừ tiền nhưng đơn đã huỷ) | Hệ thống giữ đơn `CANCELLED` (đúng, TC-PM-10), nhưng **không** ghi nhận khoản tiền để hoàn lại. Cần nghiệp vụ chốt quy trình |
