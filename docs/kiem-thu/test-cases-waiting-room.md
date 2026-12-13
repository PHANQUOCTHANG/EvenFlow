# Bảng test case — Phòng chờ / hàng đợi (EV-137)

| Mục | Giá trị |
|---|---|
| Chức năng | Phòng chờ ảo trước giờ mở bán: vào phòng chờ, lottery tại giờ mở bán (T0), xếp hàng, được gọi lượt, hết hạn suất mua, hết vé, rớt kết nối |
| Jira | EV-137 — queue token ký, join idempotent. Liên quan: EV-141 (status, `poll_after_ms`), EV-143 (`admit.lua`, TTL 15 phút), EV-145 (heartbeat, DROPPED), EV-146 (hết vé) |
| Service | `services/waitingroom` (Go + Redis, logic hàng đợi nằm trong các script Lua) |
| Phiên bản kiểm thử | `develop` @ `13c11a7` |
| Ngày chạy | 2026-12-13 |
| Mức kiểm thử | Tích hợp (service + Redis thật qua testcontainers), unit (domain, HTTP handler) |
| Kỹ thuật | Kiểm thử chuyển trạng thái (LOBBY → QUEUED → ADMITTED → EXPIRED / SOLD_OUT / DROPPED), phân tích giá trị biên (`poll_after_ms` ở rank 499/500), phân vùng tương đương (trước / sau T0), kiểm thử thống kê (độ ngẫu nhiên của lottery) |

> Định dạng tạm thời. Khi có mẫu của môn học, chuyển nội dung sang đúng mẫu (xem `README.md` §8).

---

## 1. Quy tắc nghiệp vụ được kiểm

Nguồn: `docs/01-nghiep-vu.md` §2.2.

| Mã | Nội dung tóm tắt |
|---|---|
| BR-Q1 | Vào **trước** giờ mở bán thì nằm trong LOBBY, **không có số thứ tự**. Đúng T0 hệ thống xáo trộn ngẫu nhiên rồi mới cấp số. Vào sớm không có lợi thế |
| BR-Q2 | Sau T0, người mới vào nối đuôi FIFO **sau** toàn bộ nhóm lottery |
| BR-Q3 | Một người một chỗ: join lại từ tab/thiết bị khác trả về **đúng token và số thứ tự cũ** |
| BR-Q4 | Server quyết định nhịp hỏi lại (`poll_after_ms`) theo số thứ tự: gần lượt 3 giây, xa hơn 10 giây / 30 giây |
| Q5.7 | Controller chỉ quyết định **bao nhiêu** người được vào, không quyết định **ai**: luôn thả đúng thứ tự; lottery chỉ chạy một lần |
| BR-Q6 | Hết vé thì người đang chờ nhận SOLD_OUT, không đẩy thêm ai vào mua |
| BR-Q7 | Suất mua có hạn 15 phút. Hết hạn chưa thanh toán → EXPIRED, xếp lại thì **không được ưu tiên** |
| EV-145 | Mất kết nối quá 90 giây + 5 phút ân hạn → DROPPED; join lại thì xếp cuối hàng |

## 2. Môi trường và cách chạy lại

| Thành phần | Phiên bản |
|---|---|
| Hệ điều hành | Windows 11, Docker Desktop 28.4.0 |
| Go | 1.26.9 (`GOTOOLCHAIN=local`) |
| Redis | `redis:7-alpine` do testcontainers dựng, mỗi tiến trình test một container |

```bash
cd services/waitingroom
go test ./internal/... -count=1                                  # unit
go test -tags integration -count=1 -v ./test/queuelifecycle/ \
  ./test/queuetoken/ ./test/soldout/ ./test/heartbeat/            # tích hợp, cần Docker
go test -tags integration -count=20 ./test/queuelifecycle/        # độ ổn định
```

## 3. Tổng hợp kết quả

| Lần chạy | Số ca | Đạt | Không đạt |
|---|---|---|---|
| Unit waitingroom (`./internal/...`) | 136 test (236 tính cả test con) | 236 | 0 |
| Tích hợp **mới** `test/queuelifecycle` (TC-WR-01 → TC-WR-10) | 10 | 9 | **1** (TC-WR-10, lỗi DEF-WR-01) |
| Tích hợp có sẵn: `queuetoken`, `soldout`, `heartbeat` (TC-WR-11 → TC-WR-16) | 10 | 10 | 0 |
| Độ ổn định: `queuelifecycle` × 20 lần | 200 | 180 | 20 (đều là TC-WR-10, fail **mọi** lần, không phải chập chờn) |
| `queuelifecycle` khi áp bản sửa `ac2407b` | 10 | 10 | 0 |

Kết luận: **16/17 test case đạt** trên `develop`. Phát hiện **1 lỗi sản phẩm** (DEF-WR-01, mục 6) và
**1 lỗi của bộ test có sẵn** (TQ-01, mục 7).

## 4. Bảng test case tổng hợp

| ID | Tên test case | Quy tắc | Ưu tiên | Test tự động | Kết quả |
|---|---|---|---|---|---|
| TC-WR-01 | Vào trước giờ mở bán thì ở LOBBY, chưa có số thứ tự | BR-Q1, BR-Q4 | Cao | `queuelifecycle` · `TruocT0_VaoLobbyKhongCoSoThuTu` | Đạt |
| TC-WR-02 | Lottery cấp đủ số thứ tự 1..N cho mọi người trong LOBBY | BR-Q1 | Cao | `Lottery_CapDuRankChoMoiNguoiTrongLobby` | Đạt |
| TC-WR-03 | Lottery chỉ chạy một lần, gọi lại không xáo trộn lại | BR-Q1, Q5.7 | Cao | `Lottery_GoiLaiLaNoOp` | Đạt |
| TC-WR-04 | Vào sớm không có lợi thế (kiểm thống kê 200 lần lottery) | BR-Q1 | Cao | `Lottery_VaoSomKhongCoLoiThe` | Đạt |
| TC-WR-05 | Sau T0, người mới nối đuôi sau nhóm lottery theo thứ tự vào | BR-Q2 | Cao | `SauT0_NoiDuoiSauNhomLottery` | Đạt |
| TC-WR-06 | Join lại trả đúng token và số thứ tự cũ, không nhân bản chỗ | BR-Q3 | Cao | `JoinLai_IdempotentKhongNhanBanCho` (LOBBY, QUEUED) | Đạt |
| TC-WR-07 | `poll_after_ms` theo số thứ tự, biên 499 / 500 | BR-Q4 | TB | `PollAfterMs_TheoRank` | Đạt |
| TC-WR-08 | Gọi lượt đúng thứ tự, cấp hạn 15 phút, người sau nhích lên | Q5.7, BR-Q7 | Cao | `Admit_ThaDungThuTuVaCapHan15Phut` | Đạt |
| TC-WR-09 | Hết 15 phút chưa mua thì trạng thái là EXPIRED | BR-Q7 | Cao | `HetHanSuatAdmit_StatusBaoExpired` | Đạt |
| TC-WR-10 | Hết hạn rồi join lại thì được chỗ mới ở cuối hàng | BR-Q7 | Cao | `HetHanSuatAdmit_JoinLaiXepCuoiHang` | **Không đạt** → DEF-WR-01 |
| TC-WR-11 | Token phòng chờ không dùng được cho người khác / thiết bị khác | BR-Q3 | Cao | `queuetoken` · `QueueTokenKy_JoinStatusVaChiaSe` | Đạt |
| TC-WR-12 | Token của sự kiện A không dùng được ở sự kiện B | BR-Q3 | Cao | `QueueToken_KhongDungChoSuKienKhac` | Đạt |
| TC-WR-13 | Hết vé: người đang chờ (cả LOBBY) nhận SOLD_OUT; có vé lại thì về QUEUED, không mất chỗ | BR-Q6 | Cao | `soldout` · `StatusDoiSangSoldOutChoNguoiChuaVao`, `LobbyCungNhanSoldOut` | Đạt |
| TC-WR-14 | Hết vé: người mới không được ghi danh, người cũ giữ chỗ; người đã được gọi vẫn mua được | BR-Q6 | Cao | `JoinMoiKhongGhiDanhNhungNguoiCuConCho`, `NguoiDaAdmitVanHoanTatDon` | Đạt |
| TC-WR-15 | Kho bằng 0 thì ngừng gọi lượt; có vé lại thì gọi tiếp | BR-Q6 | Cao | `ControllerNgungThaKhiKhoBang0`, `StockZeroKhongDoiTrangThaiKhach` | Đạt |
| TC-WR-16 | Mất kết nối 3 phút vẫn giữ chỗ; quá 90 giây + 5 phút thì DROPPED; join lại xếp cuối | EV-145 | Cao | `heartbeat` · `HeartbeatGraceAndDrop_RealRedis` | Đạt |
| TC-WR-17 | Chỉ người đã xác thực OTP mới vào được phòng chờ | Bảo mật | Cao | unit `handler_test.go` · `TestJoin_ChiChoIdentityDaXacThucOTP` (5 ca) | Đạt |

TC-WR-01 → TC-WR-10 là test **mới viết** trong lần này
(`services/waitingroom/test/queuelifecycle/queuelifecycle_test.go`). TC-WR-11 → TC-WR-17 dùng test có sẵn.

## 5. Chi tiết test case

Dữ liệu chung: mỗi test dùng một mã sự kiện riêng. Người mua là các identity
`00000000-0000-4000-8000-00000000000N`, token `tok-000N`. Các thao tác đi qua **chính script Lua
production** (`join.lua`, `shuffle.lua`, `admit.lua`, `status.lua`); `Shuffle`/`Admit` gọi với nhiệm kỳ
leader hợp lệ (epoch 1), giống admit controller thật. "Giờ mở bán" được đặt qua `meta.sale_start_ms`.

### TC-WR-01 — Vào trước giờ mở bán thì ở LOBBY

| | |
|---|---|
| Tiền điều kiện | Giờ mở bán = hiện tại + 1 giờ |
| Bước | 1. Người 1 join<br>2. Hỏi trạng thái bằng token vừa nhận |
| Kết quả mong đợi | Join: `LOBBY`, rank `-1`, `is_new = true`. Status: `LOBBY`, rank `-1`, ETA `-1` (không đoán), `poll_after_ms = 15000`. Hàng FIFO rỗng |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-WR-02 — Lottery cấp đủ số thứ tự

| | |
|---|---|
| Tiền điều kiện | Trước T0, 50 người đã vào LOBBY |
| Bước | 1. Chạy lottery (seed 42)<br>2. Hỏi trạng thái từng người |
| Kết quả mong đợi | Lottery trả `50`. Mỗi người `QUEUED` với rank trong 1..50, **không có rank trùng**. LOBBY rỗng. `meta.lottery_size = 50` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-WR-03 — Lottery chỉ chạy một lần

| | |
|---|---|
| Tiền điều kiện | 20 người trong LOBBY, đã chạy lottery (seed 7) |
| Bước | 1. Ghi lại rank từng người<br>2. Chạy lottery lần 2 với seed khác (99999), mô phỏng đổi leader<br>3. Hỏi lại rank |
| Kết quả mong đợi | Lần 2 trả `0` (không làm gì). Rank của **mọi** người giữ nguyên |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-WR-04 — Vào sớm không có lợi thế

| | |
|---|---|
| Tiền điều kiện | 200 sự kiện độc lập, mỗi sự kiện có 10 người vào LOBBY theo thứ tự 1..10 |
| Bước | 1. Chạy lottery cho sự kiện thứ k với seed k (k = 1..200)<br>2. Ghi lại rank của **người vào đầu tiên** ở mỗi sự kiện |
| Kết quả mong đợi | Người vào đầu tiên rơi vào **mọi** vị trí 1..10 ít nhất một lần. Số lần đứng rank 1 nằm trong khoảng 5..45 (kỳ vọng 200/10 = 20) |
| Kết quả thực tế | Phân bố rank 1..10: `[20, 15, 20, 16, 27, 16, 20, 26, 20, 20]`. Đứng đầu 20/200 lần, đúng bằng kỳ vọng |
| Trạng thái | **Đạt** |
| Ghi chú | Seed cố định nên kết quả lặp lại được. Ngưỡng 5..45 đủ rộng để test không chập chờn, nhưng vẫn bắt được lỗi kiểu "lottery giữ nguyên thứ tự vào" (khi đó người vào đầu luôn đứng rank 1: 200/200) |

### TC-WR-05 — Sau T0 nối đuôi sau nhóm lottery

| | |
|---|---|
| Tiền điều kiện | 5 người trong LOBBY, đã chạy lottery; sau đó giờ mở bán đã qua |
| Bước | Người 6, 7, 8 lần lượt join |
| Kết quả mong đợi | Lần lượt `QUEUED` với rank `6`, `7`, `8`: sau cả 5 người lottery, đúng thứ tự vào |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-WR-06 — Join lại không nhân bản chỗ

| | |
|---|---|
| Tiền điều kiện | (a) Trước T0, người 1 đã join (LOBBY). (b) Sau T0, 3 người đã xếp hàng, người 9 đã join (QUEUED, rank 4) |
| Bước | Người đó join lại, gửi kèm một token mới khác (`tok-khac`), mô phỏng tab/thiết bị khác |
| Kết quả mong đợi | Nhận lại **token cũ**, cùng trạng thái, cùng rank, `is_new = false`. (a) LOBBY vẫn 1 chỗ. (b) Hàng vẫn 4 chỗ |
| Kết quả thực tế | Như mong đợi ở cả hai trường hợp |
| Trạng thái | **Đạt** |

### TC-WR-07 — `poll_after_ms` theo số thứ tự (giá trị biên)

| | |
|---|---|
| Tiền điều kiện | Sau T0, 500 người đã xếp hàng |
| Bước | Hỏi trạng thái của người ở rank 1, 499, 500 |
| Kết quả mong đợi | rank 1 → `3000`; rank 499 → `3000` (biên trong); rank 500 → `10000` (biên ngoài) |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |
| Ghi chú | Ngưỡng 10.000 → 30.000 ms đã được unit test `domain/position_test.go` phủ, không dựng 10.000 người ở mức tích hợp |

### TC-WR-08 — Gọi lượt đúng thứ tự, hạn 15 phút

| | |
|---|---|
| Tiền điều kiện | Sau T0, 5 người đã xếp hàng |
| Bước | 1. Gọi lượt một lô 3 người<br>2. Hỏi trạng thái 3 người đó và người thứ 4<br>3. Người 1 join lại |
| Kết quả mong đợi | Lô gọi đúng người 1, 2, 3 theo thứ tự. Mỗi người `ADMITTED`, hạn = thời điểm gọi + 15 phút (sai số ±1 giây). Người 4 thành rank `1`. Người 1 join lại vẫn `ADMITTED` với token cũ |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-WR-09 — Hết hạn suất mua thì EXPIRED

| | |
|---|---|
| Tiền điều kiện | Người 1 đã được gọi lượt. Đẩy hạn suất mua về quá khứ (mô phỏng 15 phút đã trôi qua) |
| Bước | Hỏi trạng thái |
| Kết quả mong đợi | `EXPIRED` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-WR-10 — Hết hạn rồi join lại thì xếp cuối hàng

| | |
|---|---|
| Tiền điều kiện | Sau T0, 3 người xếp hàng. Người 1 được gọi lượt rồi hết hạn; khách đã thấy EXPIRED (TC-WR-09) |
| Bước | 1. Người 1 join lại (gửi token mới `tok-moi`)<br>2. Hỏi trạng thái bằng token nhận được |
| Kết quả mong đợi | `QUEUED`, token **mới** (khác `tok-0001`), `is_new = true`, rank `3` (sau 2 người còn chờ — không được ưu tiên). Status của token mới: `QUEUED`, rank `3` |
| Kết quả thực tế | `{State: ADMITTED, Token: tok-0001, Rank: 0, IsNew: false}`: hệ thống trả lại **token cũ đã chết** và báo đang được mua |
| Trạng thái | **Không đạt** → DEF-WR-01 |
| Ghi chú | Lặp 20/20 lần đều fail giống nhau. Áp bản sửa `ac2407b` thì đạt |

### TC-WR-11 → TC-WR-17 (test có sẵn)

| ID | Tiền điều kiện / bước chính | Kết quả mong đợi | Thực tế |
|---|---|---|---|
| TC-WR-11 | Alice join trên laptop; Bob dùng token của Alice; Alice dùng token đó trên điện thoại; Alice join lại từ điện thoại | Bob → `403`; Alice khác thiết bị → `403`; join lại từ điện thoại được token mới **cùng chỗ** (tổng chỗ = 1); Redis chỉ lưu `jti`, không lưu token ký | Đạt |
| TC-WR-12 | Token cấp ở sự kiện A, hỏi trạng thái ở sự kiện B (cùng người, cùng thiết bị) | `403` | Đạt |
| TC-WR-13 | Alice đang QUEUED (và trường hợp LOBBY); đặt `sold_out`; sau đó bỏ `sold_out` | Khi hết vé: `SOLD_OUT`, rank `-1`, `poll_after_ms = 30000`. Bỏ cờ: về `QUEUED`, không mất chỗ. Token lạ vẫn `UNKNOWN` | Đạt |
| TC-WR-14 | Đặt `sold_out` khi Alice đang chờ; Bob join mới. Trường hợp khác: Alice đã được gọi rồi mới hết vé | Bob: `SOLD_OUT`, không token, không chiếm chỗ. Alice join lại vẫn chỗ cũ. Người đã được gọi vẫn `ADMITTED` để mua nốt | Đạt |
| TC-WR-15 | Đặt `sold_out` hoặc `stock_zero`, gọi lượt lô 10; bỏ cờ, gọi lại | Có cờ: không ai được gọi, hàng giữ nguyên 2 người. Bỏ cờ: gọi đủ 2. `stock_zero` không đổi trạng thái khách sang SOLD_OUT và không chặn ghi danh | Đạt |
| TC-WR-16 | 3 người xếp hàng, 2 người có heartbeat. Mất kết nối 3 phút; sau đó người 2 im lặng quá 90 giây + 5 phút | Sau 3 phút không ai bị loại, người 1 giữ rank 1. Sau hạn: đúng 1 người (người 2) bị DROPPED; người không dùng heartbeat không bị ảnh hưởng. Người 2 join lại được token mới, `QUEUED` | Đạt |
| TC-WR-17 | Gọi join với: không danh tính; thiếu role; `X-Identity-Verified=false`; thiếu cờ verified; đã xác thực | `401`, `401`, `403` (OTP_REQUIRED), `403`, `200`. Bị từ chối thì không ghi danh vào hàng | Đạt |

## 6. Lỗi phát hiện

### DEF-WR-01 — Suất mua hết hạn, join lại bị trả token chết, khách kẹt ở phòng chờ

| | |
|---|---|
| Mức độ | **Cao**: khách không thể xếp hàng lại để mua vé; giao diện không tự thoát ra được |
| Phát hiện bởi | TC-WR-10 |
| Vị trí | `services/waitingroom/internal/adapter/redis/script/join.lua`, nhánh "đã có token" |
| Tái hiện | 1. Sau T0, khách xếp hàng và được gọi lượt<br>2. Để hết 15 phút không mua (status trả EXPIRED, script xoá token khỏi tập `admitted`)<br>3. Khách bấm vào phòng chờ lại |
| Mong đợi | Cấp token mới ở cuối hàng (BR-Q7) |
| Thực tế | Trả `ADMITTED` kèm token cũ. Token này không còn trong hàng, cũng không còn trong `admitted`, nên mọi lần hỏi trạng thái sau đó đều là `UNKNOWN` |
| Nguyên nhân | `join.lua` coi "không ở LOBBY, không ở hàng" là "đã được gọi", mà không kiểm tra suất mua còn hạn hay không |
| Bản sửa | Commit `ac2407b` trên nhánh `fix/nightly-e2e-and-ai-worker-paths` (đã push, **chưa merge** vào `develop`): kiểm hạn trong tập `admitted`, hết hạn thì bỏ liên kết cũ và cấp chỗ mới ở cuối hàng |
| Kiểm lại | Áp `ac2407b` vào cây làm việc: `queuelifecycle` **10/10 đạt** |
| Trạng thái | Đã sửa, chờ merge. Sau khi merge, TC-WR-10 là test hồi quy cho lỗi này |

## 7. Lỗi của bộ test

### TQ-01 — Test tích hợp `soldout`, `heartbeat` không chạy lặp được

Chạy `go test -tags integration -count=5` thì nhiều test trong `soldout` và `heartbeat` chỉ đạt lần đầu
(ví dụ `HeartbeatGraceAndDrop_RealRedis` 1/5, `SoldOut_NguoiDaAdmitVanHoanTatDon` 1/5).

- **Nguyên nhân:** mã sự kiện được đặt bằng `t.Name()`, trong khi cả tiến trình dùng chung một container
  Redis. Từ lần thứ 2, test đọc lại dữ liệu của lần trước (ví dụ join trả về chỗ cũ thay vì chỗ mới).
- **Ảnh hưởng:** CI chạy `-count=1` nên hiện không đỏ. Nhưng không thể dùng `-count=N` để kiểm độ ổn định,
  và hai test cùng tên ở hai lần chạy có thể che lỗi của nhau.
- **Đã xử lý ở test mới:** `queuelifecycle` thêm hậu tố thời gian vào mã sự kiện → 20/20 lần chạy ổn định
  (trừ TC-WR-10 do DEF-WR-01).
- **Đề xuất:** sửa tương tự cho `soldout`, `heartbeat` (và rà các package test khác dùng `t.Name()` làm khoá Redis).

Ghi chú môi trường: lần chạy đầu tiên ngay sau khi Docker Desktop vừa khởi động, 3 test `queuetoken` fail
ngay lập tức (0,00 giây). Chạy lại (riêng và cùng các package khác) thì đạt, và 5/5 lần lặp sau đó đều đạt.
Đây là do Docker chưa sẵn sàng hẳn, không phải lỗi sản phẩm.

## 8. Chưa kiểm trong lần này

| Tình huống | Ghi chú |
|---|---|
| Admit controller điều chỉnh nhịp (BR-Q5, Q5.1–Q5.9) | Có test riêng ở `test/leader`, `app/admit_controller_*`; nên làm bảng test case riêng |
| Luồng SSE `/queue/stream` | Có unit test ở handler; chưa có test tích hợp |
| Giao diện phòng chờ | Có 137 unit/component test ở `apps/web/src/components/queue` (đạt, xem `test-cases-buy-flow.md` §6); E2E mới chỉ phủ QUEUED → ADMITTED và join 401 |
| Tải lớn (hàng trăm nghìn người cùng join tại T0) | Thuộc bộ k6 (`tests/load`), không chạy trong lần này |
