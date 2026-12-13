# Bảng test case — Vòng đời đơn hàng: giữ ghế → thanh toán → phát vé → check-in (EV-133)

| Mục | Giá trị |
|---|---|
| Chức năng | Giữ ghế 10 phút, bấm mua lại, hết hạn trả kho, phát vé QR ký HMAC sau khi thanh toán, soát vé vào cửa |
| Jira | EV-133 — phát hành vé + QR ký HMAC có `jti`. Liên quan: EV-127 (ghi hold), EV-128 (Idempotency-Key), EV-129 (hold sweeper), EV-135 (check-in) |
| Service | `services/ticketing` (Go + Postgres + Redis) |
| Phiên bản kiểm thử | `develop` @ `13c11a7` |
| Ngày chạy | 2026-12-13 |
| Mức kiểm thử | Tích hợp: use case và adapter **thật** trên Postgres + Redis thật (testcontainers); BR-O5 đi qua HTTP handler thật + middleware `idem` lưu ở bảng `idempotency_keys` |
| Kỹ thuật | Kiểm thử chuyển trạng thái (HELD → PAYMENT_PENDING → PAID → ISSUED; HELD → EXPIRED; ISSUED → CHECKED_IN), kiểm thử đồng thời (20 lời gọi phát vé, 20 máy quét cùng lúc), đoán lỗi (QR sửa nội dung / ký sai khoá / `jti` lạ), kiểm thử đột biến (tiêm lại lỗi để chứng minh test bắt được) |

> Định dạng tạm thời. Khi có mẫu của môn học, chuyển nội dung sang đúng mẫu (xem `README.md` §8).

---

## 1. Quy tắc nghiệp vụ được kiểm

Nguồn: `docs/01-nghiep-vu.md` §2.3.

| Mã | Nội dung tóm tắt |
|---|---|
| BR-O1 | Tổng vé `HELD + PAID + ISSUED` không bao giờ vượt `quota` |
| BR-O2 | Giữ ghế đúng **10:00** kể từ lúc hold thành công; `expires_at` do server cấp |
| BR-O3 | Mỗi khách một hold còn hạn/sự kiện. Bấm mua lại → nhận **đúng hold đang có**, đồng hồ không reset, không giữ thêm ghế |
| BR-O5 | API ghi bắt buộc `Idempotency-Key`; gọi lại cùng key trả **đúng response cũ**, không tạo đơn trùng |
| BR-O7 | Trả kho idempotent: mỗi hold chỉ release đúng một lần |
| BR-O8 | Vé phát hành gắn QR ký HMAC kèm `jti`; check-in đổi `ISSUED → CHECKED_IN` đúng một lần |
| EV-133 AC-1, AC-3 | Chỉ đơn `PAID` mới được phát vé; phát lại không tạo vé trùng |

## 2. Môi trường và cách chạy lại

| Thành phần | Phiên bản |
|---|---|
| Hệ điều hành | Windows 11, Docker Desktop 28.4.0 |
| Go | 1.26.9 (`GOTOOLCHAIN=local`) |
| Postgres / Redis | `postgres:16-alpine` (đã chạy toàn bộ migration), `redis:7-alpine` — testcontainers dựng, dùng chung cả tiến trình test |

```bash
cd services/ticketing
go test -tags integration -count=1 -v -run 'TestVongDoiDon_' ./test/concurrency/      # test mới
go test -tags integration -count=5 -race -run 'TestVongDoiDon_|TestOrderAPI_' ./test/concurrency/  # độ ổn định
go test ./... -count=1                                                                # unit
```

Mỗi test tạo một sự kiện mới (UUID ngẫu nhiên), quota 100, bắt đầu sau 30 ngày, đang `ON_SALE`. Người mua
là identity `00000000-0000-4000-8000-00000000950N` và đã được phòng chờ gọi lượt (token có sẵn trong
`wr:{event}:admitted`). "Thanh toán" mô phỏng bằng **đúng hai câu UPDATE** của service payment
(`HELD → PAYMENT_PENDING → PAID`).

## 3. Tổng hợp kết quả

| Lần chạy | Số ca | Đạt | Không đạt |
|---|---|---|---|
| Tích hợp **mới** `order_lifecycle_test.go` (TC-OL-01 → TC-OL-10) | 10 | 9 | **1** (TC-OL-09, lỗi DEF-OL-01) |
| Sau bản sửa DEF-OL-01 (nhánh `feature/EV-133-fix-ticket-qr-expiry`): test mới + `TestOrderAPI_*` × 3 lần, bật `-race` | 51 | 51 | 0 |
| Độ ổn định: test mới + `TestOrderAPI_*` × 5 lần, bật `-race` | 85 | 80 | 5 (đều là TC-OL-09, fail **mọi** lần; không có data race) |
| Unit ticketing (`go test ./...`) | 276 | 276 | 0 |
| Toàn bộ tích hợp ticketing (`-tags integration ./...`) | 351 | 349 | 2: TC-OL-09 và `TestNoOversell_UnderExtremeConcurrency` (do môi trường, xem §7) |

Kết luận: **9/10 test case đạt**. Phát hiện **1 lỗi sản phẩm mức nghiêm trọng** (DEF-OL-01, §6): mọi vé
phát hành đều bị từ chối ở cửa soát vé.

## 4. Bảng test case tổng hợp

Tên test tự động đều có tiền tố `TestVongDoiDon_`, trong `services/ticketing/test/concurrency/order_lifecycle_test.go`.

| ID | Tên test case | Quy tắc | Ưu tiên | Test tự động | Kết quả |
|---|---|---|---|---|---|
| TC-OL-01 | Hold có hạn đúng 10 phút, Postgres lưu đúng mốc trả cho client | BR-O2 | Cao | `GiuGheDung10Phut` | Đạt |
| TC-OL-02 | Bấm mua lại (kể cả đổi số lượng) nhận đúng hold cũ, không trừ thêm kho | BR-O3 | Cao | `BamMuaLaiNhanDungHoldCu` | Đạt |
| TC-OL-03 | Hết hạn: trả kho đúng một lần, đơn EXPIRED, giữ lại được bằng đơn mới | BR-O2, BR-O7 | Cao | `HetHanTraKhoMotLanRoiGiuLaiDuoc` | Đạt |
| TC-OL-04 | Đơn chưa thanh toán không được phát vé | EV-133 AC-1 | Cao | `ChuaThanhToanKhongPhatVe` | Đạt |
| TC-OL-05 | Thanh toán xong: đủ vé, `jti` không trùng, vé đã bán không bị sweeper trả kho | BR-O1, BR-O7, BR-O8 | Cao | `ThanhToanXongPhatDuVeVaGiuKho` | Đạt |
| TC-OL-06 | Phát vé lặp lại / 20 lời gọi đồng thời không tạo vé trùng | EV-133 AC-3 | Cao | `PhatVeLapLaiKhongTrung` | Đạt |
| TC-OL-07 | Check-in đúng một lần; 20 máy quét cùng lúc chỉ 1 máy cho vào | BR-O8 | Cao | `CheckInDungMotLan` | Đạt |
| TC-OL-08 | QR sửa nội dung, ký sai khoá, `jti` lạ đều bị từ chối | BR-O8 | Cao | `QRGiaMaoBiTuChoi` | Đạt |
| TC-OL-09 | Vé vẫn vào cửa được trước ngày sự kiện | BR-O8 | **Rất cao** | `VeConHieuLucDenNgaySuKien` | **Không đạt** → DEF-OL-01 |
| TC-OL-10 | `Idempotency-Key` trên `POST /v1/events/{id}/holds` | BR-O5 | Cao | `IdempotencyKeyGiuGhe` | Đạt |

## 5. Chi tiết test case

### TC-OL-01 — Giữ ghế đúng 10 phút

| | |
|---|---|
| Tiền điều kiện | Sự kiện dùng `hold_ttl_seconds` mặc định (600) |
| Bước | 1. Ghi thời điểm trước và sau khi gọi giữ 2 vé<br>2. Đọc `orders.expires_at`, `seat_holds.expires_at` |
| Kết quả mong đợi | `expires_at` trả cho client nằm trong [trước + 10:00, sau + 10:00]. Hai cột trong Postgres bằng đúng giá trị đó (làm tròn micro giây) |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-OL-02 — Bấm mua lại nhận đúng hold cũ

| | |
|---|---|
| Tiền điều kiện | Khách đã giữ 2 vé |
| Bước | Sau 50 ms, khách gọi giữ lại với số lượng 2, rồi 1, rồi 4 |
| Kết quả mong đợi | Cả ba lần nhận **cùng** `order_id`, `hold_id`, `expires_at` như lần đầu. Tồn kho chỉ giảm 2. Khách chỉ có 1 đơn |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-OL-03 — Hết hạn trả kho đúng một lần

| | |
|---|---|
| Tiền điều kiện | `hold_ttl_seconds = 1`; khách giữ 3 vé; chạy **hold sweeper thật** (chu kỳ 100 ms) |
| Bước | 1. Chờ đơn chuyển `EXPIRED`<br>2. Để sweeper quét thêm 5 chu kỳ<br>3. Đặt lại TTL 10 phút, khách giữ lại 3 vé |
| Kết quả mong đợi | Tồn kho về đúng 100 (không phồng lên dù sweeper quét lại), Redis khớp Postgres, đúng 1 hold có `released_at`. Lần giữ lại là **đơn mới**, tồn kho còn 97 |
| Kết quả thực tế | Như mong đợi (đơn hết hạn sau ~1,7 giây) |
| Trạng thái | **Đạt** |

### TC-OL-04 — Chưa thanh toán không phát vé

| | |
|---|---|
| Tiền điều kiện | Đơn đang `HELD` |
| Bước | Gọi phát vé cho đơn |
| Kết quả mong đợi | Lỗi `ErrOrderNotPaid`; không có vé nào trong bảng `tickets`; đơn vẫn `HELD` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-OL-05 — Thanh toán xong phát đủ vé, kho giữ nguyên

| | |
|---|---|
| Tiền điều kiện | `hold_ttl_seconds = 1`; khách giữ 3 vé rồi thanh toán |
| Bước | 1. Phát vé<br>2. Chờ quá hạn hold (1,2 giây), chạy sweeper 10 chu kỳ |
| Kết quả mong đợi | 3 vé `ISSUED`, có QR, `jti` khác nhau. Đơn `ISSUED`. Hold có `consumed_at`, không `released_at`. Redis không còn hold. Sau sweeper tồn kho vẫn **97** (vé đã bán không bị trả lại). Đúng 1 bản ghi outbox `ticketing.ticket.issued` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-OL-06 — Phát vé lặp lại không trùng

| | |
|---|---|
| Tiền điều kiện | Đơn 2 vé đã `PAID` |
| Bước | 1. 20 goroutine cùng gọi phát vé (mô phỏng consumer `order.paid` nhận trùng + client gọi lại)<br>2. Gọi thêm một lần tuần tự |
| Kết quả mong đợi | Không lời gọi nào lỗi. DB có **đúng 2** vé. Mọi lời gọi trả cùng bộ 2 `ticket_id`. Lần tuần tự trả `already_issued = true`. Outbox chỉ 1 bản ghi |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-OL-07 — Check-in đúng một lần

| | |
|---|---|
| Tiền điều kiện | Đơn 2 vé đã phát |
| Bước | 1. Quét vé 1 → quét lại vé 1<br>2. 20 máy quét cùng quét vé 2. Cả 20 máy **đều kiểm QR xong** (thấy `ISSUED`) rồi mới cùng ghi trạng thái |
| Kết quả mong đợi | Vé 1: lần đầu `CHECKED_IN` và có `checked_in_at`; lần hai `ErrTicketAlreadyUsed`. Vé 2: **đúng 1** máy cho vào, 19 máy báo đã dùng |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |
| Ghi chú | Phiên bản đầu của test không có bước đồng bộ ở bước 2 và **không bắt được lỗi**: bỏ `AND status = $4` khỏi câu UPDATE check-in mà test vẫn xanh, vì goroutine chạy nối đuôi nhau và bước kiểm trạng thái phía trước đã chặn hết. Sau khi thêm barrier, tiêm lại đúng lỗi đó thì test đỏ (`20 máy cho vào, 0 báo đã dùng`); hoàn nguyên thì xanh 10/10 lần |

### TC-OL-08 — QR giả mạo bị từ chối

| | |
|---|---|
| Tiền điều kiện | Đơn 1 vé đã phát |
| Bước | Quét ba QR: (a) sửa `ticket_type` trong payload, giữ chữ ký cũ; (b) ký bằng secret khác; (c) ký đúng secret nhưng `jti` không có trong hệ thống |
| Kết quả mong đợi | (a), (b) `ErrTamperedQR`; (c) `ErrTicketNotFound`. Vé thật vẫn `ISSUED` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-OL-09 — Vé vào cửa được trước ngày sự kiện

| | |
|---|---|
| Tiền điều kiện | Sự kiện bắt đầu sau 30 ngày. Khách giữ 1 vé, thanh toán, đã được phát vé |
| Bước | 1. Đọc hạn `exp` trong QR<br>2. Cổng soát vé quét QR, đồng hồ cổng = hiện tại + 11 phút |
| Kết quả mong đợi | `exp` bằng 0 (không giới hạn) hoặc không sớm hơn giờ bắt đầu sự kiện. Check-in thành công |
| Kết quả thực tế | `exp` = **10:28:56**, tức đúng 10 phút sau lúc giữ ghế, trong khi sự kiện bắt đầu 2027-01-12. Check-in bị từ chối: `valid=false`, "ma QR da het han su dung" (`ErrTicketExpired`) |
| Trạng thái | **Không đạt** → DEF-OL-01 |
| Ghi chú | Fail 5/5 lần lặp, giống hệt nhau. Sau bản sửa DEF-OL-01: đạt 3/3 lần |

### TC-OL-10 — Idempotency-Key khi giữ ghế

| | |
|---|---|
| Tiền điều kiện | Handler HTTP thật của ticketing + middleware `idem` lưu trong Postgres; queue token ký HMAC hợp lệ |
| Bước | 1. `POST /v1/events/{id}/holds` 2 vé, key K<br>2. Gửi lại y hệt với key K<br>3. Cùng key K nhưng số lượng 1<br>4. Không gửi key |
| Kết quả mong đợi | (1) `200`. (2) `200`, body **giống hệt từng byte**, header `Idempotent-Replayed: true`. (3) `422`. (4) `400`. Khách chỉ có 1 đơn, tồn kho giảm đúng 2 |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

## 6. Lỗi phát hiện

### DEF-OL-01 — QR vé hết hạn 10 phút sau khi giữ ghế: mọi vé bị từ chối ở cửa

| | |
|---|---|
| Mức độ | **Nghiêm trọng**: khách đã trả tiền nhưng không vào được sự kiện. Ảnh hưởng **mọi** vé, không phải trường hợp biên |
| Phát hiện bởi | TC-OL-09 |
| Vị trí | `services/ticketing/internal/app/issue_tickets.go`, ba chỗ gán `claims.ExpiresAt = order.ExpiresAt.Unix()` (dòng 117, 173, 233) |
| Tái hiện | 1. Khách giữ ghế lúc T, thanh toán, nhận vé<br>2. Đến ngày sự kiện, quét QR ở cổng (`POST /v1/tickets/check-in`) |
| Mong đợi | Vé hợp lệ, `ISSUED → CHECKED_IN` (BR-O8) |
| Thực tế | `ErrTicketExpired` — "ma QR da het han su dung" |
| Nguyên nhân | `orders.expires_at` là **hạn giữ ghế** (BR-O2: T + 10 phút, ghi ở `PersistHold`). Không service nào cập nhật cột này khi đơn sang `PAID` / `ISSUED` (đã rà mọi câu `UPDATE orders` của ticketing và payment). Khi phát vé, hạn đó bị chép nguyên vào claim `exp` của QR, và `QREngine.Verify` từ chối mọi lần quét sau T + 10 phút |
| Vì sao unit test không thấy | `issue_tickets_test.go` dùng repository giả, `ExpiresAt` là giá trị tuỳ ý; không test nào nối "giữ ghế thật → phát vé → quét ở thời điểm khác" |
| Cách sửa | Đã chốt phương án A: QR **không đặt hạn** (`exp = 0`). Chống dùng lại vé dựa vào trạng thái vé trong DB: check-in đổi `ISSUED → CHECKED_IN` đúng một lần theo `jti` (BR-O8). Ba chỗ dựng claims được gom vào hàm `ticketClaims` để không đường ký nào lệch nhau |
| Kiểm lại | Unit test mới `issue_tickets_qr_expiry_test.go` phủ cả ba đường ký QR (phát mới, đơn đã `ISSUED`, thua cuộc đua trong transaction): đỏ trên code cũ, xanh sau khi sửa. TC-OL-09 đạt 3/3 lần; unit ticketing và các test tích hợp vòng đời đơn đều đạt |
| Trạng thái | **Đã sửa** trên nhánh `feature/EV-133-fix-ticket-qr-expiry`, chờ merge. TC-OL-09 là test hồi quy cho lỗi này |

## 7. Ghi chú môi trường

`TestNoOversell_UnderExtremeConcurrency` (cổng EV-134, có sẵn) **fail trên máy dev Windows**: 4.965–6.076
trên 10.000 request lỗi `i/o timeout` khi gọi Redis (timeout 200 ms như production), vi phạm bất biến
"không lỗi hệ thống". Đã kiểm:

- Chạy **riêng** test đó 3 lần: fail cả 3.
- Tạm bỏ file test mới ra rồi chạy cả package: vẫn fail giống hệt → **không liên quan** đến test mới.
- Ba bất biến đứng trước trong test đều đạt ở mọi lần: bán **đúng 100** vé, tồn kho Postgres về 0, Redis
  khớp Postgres. Chỉ bất biến 4 vỡ: một phần request nhận lỗi hệ thống thay vì "hết vé".

Nguyên nhân khả dĩ là đường mạng Docker Desktop trên Windows (qua WSL) chậm hơn Linux, không chịu được
10.000 lệnh đồng thời với timeout 200 ms. Cổng này chạy trên CI Linux (`integration.yml`, `oversell-gate.yml`);
kết quả trên máy dev Windows không dùng để kết luận về oversell.

## 8. Chưa kiểm trong lần này

| Tình huống | Ghi chú |
|---|---|
| Webhook thanh toán exactly-once, `payment_inbox` (BR-O6) | Thuộc service payment; có test riêng ở `services/payment`. Ở đây chỉ mô phỏng kết quả cuối (đơn `PAID`) |
| Reconcile đơn treo `PAYMENT_PENDING` quá 15 phút | Thuộc payment worker |
| Huỷ sự kiện → `REFUNDING → REFUNDED`; check-in vé `VOID` / `REFUNDED` | Chưa có luồng huỷ sự kiện đầu-cuối; từ chối theo trạng thái đã có unit test `domain/ticket_test.go` |
| Consumer `order.paid` qua RabbitMQ thật | Ở đây gọi thẳng use case phát vé; nhận trùng message được mô phỏng bằng 20 lời gọi đồng thời (TC-OL-06) |
| Giới hạn mua (BR-O4), chống oversell (BR-O1) dưới tải, đối soát Redis ↔ Postgres | Đã có test tích hợp riêng: `purchase_limit_test.go`, `oversell_test.go`, `reconcile_test.go` |
