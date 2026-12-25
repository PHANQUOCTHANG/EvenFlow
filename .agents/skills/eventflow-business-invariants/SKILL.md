---
name: eventflow-business-invariants
description: >-
  Tài liệu tra cứu nhanh các Business Rules (BR-E, BR-Q, BR-O, BR-A, BR-B) và bất biến
  hệ thống của EventFlow. Dùng khi thiết kế tính năng mới, sửa logic nghiệp vụ, review PR,
  hoặc kiểm tra tính đúng đắn của waitingroom, ticketing, payment, event, ai-worker, antibot.
---

# EventFlow Business Rules & System Invariants

Nguồn chuẩn đầy đủ: `docs/01-nghiep-vu.md` và `docs/02-kien-truc.md`.

## 1. Sự kiện (`BR-E1` – `BR-E5`)

- **State machine:** `DRAFT → PENDING_REVIEW → SCHEDULED | REJECTED → ON_SALE → SOLD_OUT | CLOSED → COMPLETED` (hoặc `CANCELLED` → hoàn tiền toàn bộ).
- **BR-E1:** Chỉ chuyển `SCHEDULED` khi có ≥ 1 hạng vé với `quota > 0` và `price >= 0`.
- **BR-E2:** `sale_start_at` phải cách thời điểm duyệt ≥ 30 phút (local compose đặt `MIN_SALE_LEAD_SECONDS=60` để demo).
- **BR-E3:** Sau khi `ON_SALE`, **cấm giảm `quota`**, chỉ được tăng.
- **BR-E4 / E5:** AI chấm 4 trục (`≥ 0.8` AUTO_REJECTED, `0.3–0.8` NEEDS_HUMAN, `< 0.3` AUTO_APPROVED). Mọi quyết định ghi `audit_logs` và Moderator luôn lật ngược được.

## 2. Phòng chờ ảo (`BR-Q1` – `BR-Q7`)

- **BR-Q1 & Q2 (Công bằng):** Trước T0 vào `LOBBY` không có số thứ tự; đúng T0 chạy Fisher-Yates lottery (`shuffle.lua`) đúng 1 lần; sau T0 nối đuôi FIFO (`offset 1e12` trong `join.lua`).
- **BR-Q3:** 1 identity đã verify OTP = 1 chỗ. Join lại trả về đúng token và rank cũ (idempotent).
- **BR-Q4:** Server quyết định `poll_after_ms` thích nghi theo rank (xa 30s, gần 3s).
- **BR-Q5 (AIMD Controller & Fencing):**
  - Mỗi sự kiện chỉ có 1 leader (`libs/go/leader` + `leader_epoch` monotonic). Mọi script ghi (`admit.lua`, `shuffle.lua`, `set_rate.lua`) kiểm epoch nguyên tử và trả `FENCED` nếu cũ.
  - Nhịp dựa trên sức khoẻ thực đo (`libs/go/loadsignal`, cửa sổ 5s): p99 ≤ 800ms, error ≤ 2%, DB pool ≤ 80%. Vượt bất kỳ ngưỡng nào → `× 0.7` và giữ cooldown 5 tick (`BR-Q5.8`); khoẻ → `+ 10/s`. Mất tín hiệu sức khoẻ → coi như quá tải (`BR-Q5.3`).
  - Ops override (kể cả `0` = tạm dừng khẩn cấp) lưu bền ở Redis, có hiệu lực ≤ 2s, giữ qua failover/restart (`BR-Q5.5`).
- **BR-Q6 & Q7:** Hết vé → báo `SOLD_OUT`, không admit thêm. Suất admit có TTL 15 phút; hết hạn → `EXPIRED`, xếp lại từ cuối hàng.

## 3. Đơn hàng & Thanh toán (`BR-O1` – `BR-O8`)

- **BR-O1 (Zero Oversell):** `HELD + PAID + ISSUED <= quota`. 4 lớp: Redis Lua (`hold.lua`, 32 bucket) → Postgres tx `UPDATE ... WHERE available >= qty` → `CHECK (available >= 0)` → đối soát Redis ↔ Postgres mỗi 10s.
- **BR-O2:** Giữ ghế 10 phút theo `expires_at` của server.
- **BR-O3:** 1 khách chỉ có 1 hold active/sự kiện. Gọi tạo hold lại → trả đúng hold đang có, không reset đồng hồ.
- **BR-O4:** Giới hạn `max_per_order` & `max_per_identity` (mặc định 4) tính gộp trên mọi đơn đang chiếm hạn mức: `HELD`, `PAYMENT_PENDING`, `PAID`, `ISSUED`, `REFUNDING` (kiểm lại trong transaction `PersistHold`).
- **BR-O5:** Mọi API ghi bắt buộc header `Idempotency-Key` (TTL 24h).
- **BR-O6:** Webhook payment exactly-once qua `UNIQUE(provider_txn_id)` + `payment_inbox` (webhook đến sớm) + job đối soát đơn treo > 15 phút.
- **BR-O7:** Trả kho idempotent (`WHERE released_at IS NULL` ở Postgres; xoá hold hash trước khi cộng kho ở `release.lua`).
- **BR-O8:** Vé phát hành gắn QR ký HMAC kèm `jti`; check-in `ISSUED → CHECKED_IN` đúng 1 lần.

## 4. Trợ lý AI (`BR-A1` – `BR-A7`) & Anti-bot (`BR-B1` – `BR-B2`)

- **BR-A1..A3:** API luôn async `202` + `job_id`; quota 10 câu/15 phút/khách; 4 queue RabbitMQ tách biệt (`ai.chat.q` TTL 60s, `ai.moderation.q`, `ai.anomaly.q`, `ai.report.q`).
- **BR-A4..A7:** Cấm hứa giữ vé hoặc bịa số liệu/tồn kho chính xác; số liệu phải lấy qua tool-call; ngân sách token theo sự kiện (80% cảnh báo, 100% FAQ-only); bọc dữ liệu người dùng chống prompt injection.
- **BR-B1..B2:** Anti-bot chấm `0..1` (`<0.3` qua · `0.3–0.6` challenge · `0.6–0.85` shadow slow-lane · `>0.85` chặn). Lưu danh sách rule (`R1–R7`) đã kích hoạt vào `bot_decisions` để giải thích. AI không tự chặn trực tiếp mà chỉ đề xuất rule cho người duyệt.
