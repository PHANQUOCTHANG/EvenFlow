# EventFlow — Bảng tiến độ và định hướng

Cập nhật: 2026-10-22. Căn cứ: mã nguồn `origin/develop` tại `0f8b1cb` (sau PR #93), danh sách PR trên GitHub và các tài liệu 09–12.
Tài liệu này thay phần "Hiện trạng" của [10-ke-hoach-hoan-thien-du-an.md](10-ke-hoach-hoan-thien-du-an.md) (chụp ngày 19/10, trước PR #74–#93).
Số liệu theo issue là **ước tính từ mã nguồn**, chưa đối chiếu với trạng thái trên Jira.

## 1. Tóm tắt

- **Sprint A (an toàn + khép kín luồng mua vé) gần như xong, sớm hơn kế hoạch 30/10.** Từ 19/10 đến 21/10 đã merge 20 PR (#73–#93).
- Luồng backend chạy từ đầu đến cuối bằng một lệnh: `make up && make migrate && make seed && make demo` — 37 bước, ~100 giây, mọi request đi qua gateway (xem `docs/demo/kich-ban.md` trên `develop`).
- Web đã gọi API thật qua gateway (PR #85, #87). Còn hai màn dùng dữ liệu mẫu: war room của Ops và doanh số của Organizer.
- **Chưa bắt đầu:** toàn bộ anti-bot (E8), K8s cho các service ngoài web, load test và chaos drill.

## 2. Tiến độ theo epic

| Epic | Tổng | Xong | Dở dang | Chưa làm | So với 19/10 |
|---|---:|---:|---:|---:|---|
| E1 Nền móng | 8 | 6 | 1 | 1 | +2 (EV-103, EV-104) |
| E2 Định danh & bảo mật | 6 | 6 | 0 | 0 | +5 (EV-111..115) |
| E3 Sự kiện & kiểm duyệt | 7 | 6 | 0 | 1 | +2 (EV-118, EV-122) |
| E4 Ticketing | 11 | 10 | 1 | 0 | +1 (EV-135) |
| E5 Phòng chờ | 12 | 10 | 1 | 1 | +2 (EV-137, EV-146) |
| E6 Thanh toán | 6 | 5 | 1 | 0 | +1 (EV-155), EV-154 dở |
| E7 AI | 15 | 6 | 5 | 4 | +2 (EV-160, EV-164) |
| E8 Anti-bot | 6 | 0 | 0 | 6 | — |
| E9 Frontend | 9 | 6 | 3 | 0 | +2 (EV-181, EV-185) |
| E10 Vận hành | 9 | 2 | 1 | 6 | +2 (EV-198, dashboard Grafana) |
| **Tổng** | **89** | **57 (64%)** | **13** | **19** | **+21** |

Ngoài backlog gốc: EV-NEW-1 (gateway thật, PR #75) và EV-NEW-2 (API đơn hàng, PR #83) đã xong. EV-NEW-3 (PR #55, outbox có lease) vẫn là draft.

## 3. Đã xong từ 19/10

| PR | Key | Nội dung |
|---|---|---|
| #74 | EV-112 | Access token ngắn + refresh token xoay vòng, phát hiện tái sử dụng |
| #75 | EV-NEW-1 | Gateway: bảng route, xác thực JWT, gắn danh tính, rate limit, chặn `/internal/*`, `/metrics`, `/admin/*` |
| #76 | EV-114 | Phân quyền route event (Moderator / Organizer chủ sự kiện) |
| #77 | EV-115 | Mã hoá PII, lọc PII trong log |
| #78 | EV-111 | Ghi `otp_verified_at`; phòng chờ từ chối khách chưa verify |
| #81, #80 | EV-113, EV-137 | Đăng ký thiết bị; queue token ký HMAC |
| #82 | EV-146 | Tín hiệu hết vé tới phòng chờ |
| #83 | EV-NEW-2 | Lấy đơn, huỷ giữ ghế, xem tồn kho |
| #79 | EV-160, EV-164 | FAQ mở rộng; suy biến AI dựa trên tín hiệu thật (lag, ngân sách) |
| #84, #90 | EV-155, EV-131 | Chuỗi sau thanh toán: `order.paid` → tự phát vé → email kèm QR |
| #86 | EV-135 | Check-in ISSUED → CHECKED_IN đúng một lần |
| #89 | EV-118 | Sự kiện tự mở bán đúng giờ; phòng chờ tự nhận sự kiện mới |
| #91 | EV-104 | Compose chạy đủ 18 container |
| #92 | EV-103 | Một trace xuyên gateway → payment → ticketing → notification |
| #93 | (EV-195/196) | Dashboard Grafana "EventFlow - Tổng quan" tự provision |
| #88 | EV-198 | Script `make demo` + E2E nightly trên stack thật |
| #85, #87 | EV-181, EV-185, EV-186 (một phần) | Web gọi API thật; sửa 4 lỗi phiên đăng nhập/refresh token |

Toàn bộ 11 chỗ đứt trong [12-ke-hoach-demo-backend.md](12-ke-hoach-demo-backend.md) (G1–G11) đã được xử lý, trừ G10 ở mục 4.

## 4. Còn dở dang

| Key | Còn thiếu gì | Bằng chứng |
|---|---|---|
| EV-105 | Gộp schema identity vào `migrations/` goose | `services/identity/migrations/000001_init_schema.up.sql` vẫn còn |
| EV-128 | Idempotency-Key cho POST/PUT của event-service | Event-service chưa dùng `libs/go/idem` |
| EV-147 | Ops API ghi đè admit_rate / tạm dừng khẩn cấp | Controller đã đọc override từ Redis nhưng gateway chưa có route Ops nào |
| EV-154 | Hoàn tiền tự động khi huỷ sự kiện | Có use case và endpoint hoàn tiền, nhưng payment chưa consume `event.cancelled` (gọi tay) |
| EV-158, 161, 162, 163, 169 | Test limiter, cache ngữ nghĩa dùng Redis KNN, test singleflight, kiểm tra số trong câu trả lời, lọc đầu ra | `semantic_cache.py` vẫn quét `HGETALL` (`TODO(EVF-84)`) |
| EV-186, EV-187 | Doanh số Organizer và war room lấy số liệu thật | Cả hai màn vẫn gắn nhãn "Dữ liệu mẫu" |
| EV-188 | Dịch nốt các màn mua vé sang vi/en | Chưa kiểm lại sau PR #85 |
| EV-190 | Manifest K8s cho các service | `deploy/k8s/` mới có cho web |
| — | PR đang mở: #94 (EV-121 khu làm việc Moderator), #95 (EV-120 sửa callback verdict AI), #55 (draft, outbox có lease) | |

## 5. Chưa làm

| Nhóm | Key | SP (gốc) |
|---|---|---:|
| Anti-bot | EV-173, 174, 175, 176, 177, 178 — `services/antibot` mới có `main.go` | 29 |
| AI | EV-165 ngân sách token theo sự kiện, EV-167 phát hiện bất thường, EV-168 báo cáo sau bán, EV-170 bộ eval | 24 |
| Vận hành | EV-191 HPA, 192 pre-warm, 193 load shedding + circuit breaker, 194 chạy k6 (chưa từng chạy), 196 chaos drill, 197 runbook | 26 |
| Phòng chờ | EV-145 heartbeat giữ thứ hạng khi mất kết nối | 3 |
| Khác | EV-108 template service, EV-123 upload ảnh MinIO | 5 |

**Khối lượng còn lại ước tính: ~120 SP** (gồm phần còn thiếu của mục dở dang), giảm từ ~193 SP ngày 19/10.

## 6. Định hướng

Thứ tự Sprint B → C → D trong tài liệu 10 vẫn đúng. Vì Sprint A xong sớm, có thể bắt đầu Sprint B ngay từ tuần 26/10.

| Ưu tiên | Việc | Lý do |
|---|---|---|
| 1 — tuần này | Ổn định `develop`: merge #95, #94; quyết định #55; chốt test relay hay chập chờn (nhánh `fix/event-relay-test-race`); xác nhận CI Integration xanh trên `develop` | Lần chạy Integration cho #89 bị huỷ, cho #93 chưa ghi nhận kết quả; PR EV-135 từng fail Integration một lần |
| 2 | Đưa `develop` lên `main` | `main` dừng ở 13/10, chậm 277 commit; `cd-web.yml` deploy từ `main` |
| 3 | Dọn nợ Sprint A: EV-105, EV-128, EV-154 (tự động), EV-145 | Nhỏ (~10 SP), nằm trên luồng mua vé |
| 4 — Sprint B | Anti-bot E8, chạy shadow (chỉ ghi log) trước khi bật chặn; AI lõi còn lại (EV-161, 163, 165, 169) | E8 là epic duy nhất 0%. Identity/device/gateway mà anti-bot cần đã sẵn sàng |
| 5 — Sprint C | K8s cho mọi service (EV-190), HPA, load test k6 100k VU, chaos drill, runbook; Ops API + war room thật (EV-147, EV-187) | Chỉ đo tải khi gateway và anti-bot đã nằm trên đường request |
| 6 — Sprint D | EV-167, 168, 170, 178, 123, 108 + vùng đệm sửa lỗi | Không nằm trên luồng mua vé; cắt được nếu trễ |

**Mốc đề xuất:** Sprint B 26/10 → 06/11, Sprint C 09/11 → 20/11, Sprint D 23/11 → 04/12 — sớm khoảng một tuần so với mốc 11/12 trong tài liệu 10. Nên đo lại vận tốc sau Sprint B: Sprint A chủ yếu là việc Go quen thuộc, còn anti-bot và load test có nhiều ẩn số hơn.

## 7. Việc dọn tài liệu

- `README.md` mục "Trạng thái hiện tại" đã lỗi thời (vẫn ghi gateway, identity, event... "mới có thư mục").
- Tài liệu 10, 11, 12 chưa được commit; phần hiện trạng của 10 và 11 đã cũ.
- Mã PR #93 là EV-196 nhưng nội dung (dashboard Grafana) tương ứng EV-195 trong backlog — cần thống nhất trên Jira.
