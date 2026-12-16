# EventFlow — API Test (Postman / Newman)

| File | Nội dung |
|---|---|
| `EventFlow.postman_collection.json` | Collection Postman v2.1, 148 request, 10 folder theo nhóm API |
| `EventFlow.local.postman_environment.json` | Environment local (`base_url`, `mailpit_url`, `event_id`, email tài khoản seed). **Không chứa mật khẩu/token thật**: `demo_password` là placeholder |
| `testcases.csv` | Danh sách test case (1 dòng = 1 request), cột `ID, API, Item, Testcase name, Precondition, Test data, Params, Body, Expected status, Expected body, Technique` — đầu vào cho `tests/report/build_excel.py` |
| `report/` | Kết quả chạy newman (HTML + JUnit), tạo khi chạy, không commit |

Tên mỗi request bắt đầu bằng ID test case (`API-001 …`), và mọi `pm.test` cũng mang ID đó, nên JUnit map được 1–1 với `testcases.csv`.

## 1. Khởi động hệ thống

Cần Docker Desktop đang chạy. Tại thư mục gốc repo:

```bash
make up          # build + chạy toàn bộ service, gateway ở http://localhost:8080, Mailpit ở http://localhost:8025
make migrate     # tạo schema
RESET=1 make seed   # 4 tài khoản seed + sự kiện demo 11111111-1111-4111-8111-111111111111 (ON_SALE, Standard/VIP)
```

**Chạy lại `RESET=1 make seed` trước mỗi lần chạy collection.** Collection mua 1 vé thật cho `demo@eventflow.local`
(giới hạn 4 vé/người — BR-O4), dùng 3 câu hỏi AI (hạn mức 10 câu/15 phút) và tạo override admit rate;
reset trả lại tồn kho và xoá trạng thái Redis của sự kiện.

## 2. Thông tin đăng nhập

- Tài khoản seed (do `deploy/scripts/seed.sh` tạo, đã xác thực OTP): `demo@eventflow.local` (buyer),
  `organizer@eventflow.local`, `moderator@eventflow.local`, `ops@eventflow.local`. Mật khẩu chung là mật khẩu demo
  ghi trong `seed.sh` / `tests/demo/eventflow.http`; truyền vào khi chạy bằng `--env-var demo_password=...`
  (không lưu trong file environment).
- Access token **không** cần lấy thủ công: request `API-001..004` đăng nhập và lưu `buyer_token`, `organizer_token`,
  `moderator_token`, `ops_token` vào biến collection. Các request sau dùng `Authorization: Bearer {{…_token}}`.
- Luồng đăng ký mới (`API-020..023`) không cần email thật: OTP được gửi tới Mailpit (SMTP giả lập trong compose);
  pre-request script của `API-023` đọc mã 6 số qua Mailpit API (`GET {{mailpit_url}}/api/v1/search`).

## 3. Chạy bằng newman

```bash
npx -p newman -p newman-reporter-htmlextra newman run tests/postman/EventFlow.postman_collection.json \
  -e tests/postman/EventFlow.local.postman_environment.json \
  --env-var demo_password=<mat-khau-demo> \
  --delay-request 120 \
  -r cli,htmlextra,junit \
  --reporter-htmlextra-export tests/postman/report/newman.html \
  --reporter-junit-export tests/postman/report/junit.xml
```

- `newman-reporter-htmlextra` là gói npm riêng, nên phải thêm `-p newman-reporter-htmlextra` (hoặc
  `npm i -g newman newman-reporter-htmlextra`).
- `--delay-request 120`: gateway giới hạn 10 req/s (burst 30) mỗi người; không có delay buyer sẽ bị 429 ngoài ý muốn.
- Chạy theo thứ tự, **không** chạy lẻ folder: các request truyền biến cho nhau
  (`buyer_token → queue_token → order_id/hold_id → payment_id → qr_payload`, `job_id`, `new_event_id`).
- Folder `10 Rate limit & quota` cố ý làm cạn hạn mức nên nằm cuối.

Sau khi chạy: `python tests/report/build_excel.py` đọc `testcases.csv` + `report/junit.xml` để điền kết quả vào Excel.

## 4. Thiết kế test (hộp đen)

| Kỹ thuật | Áp dụng |
|---|---|
| EP | lớp hợp lệ / không hợp lệ cho mọi endpoint: thiếu token, token giả, ID không tồn tại, sai kiểu, JSON hỏng |
| BVA | `quantity` giữ ghế −1/0/1/5 (max_per_order = 4); câu hỏi AI 0/1/500/501 ký tự; `rate_per_sec` override −1/0/10000/10001; `reason` 2/3/200/201 ký tự; `device_fingerprint` 7/8/257 ký tự; mật khẩu 7/8 ký tự; `Idempotency-Key` 256 ký tự (max 255); burst rate limit (auth 10, queue poll 3) và hạn mức AI 10 câu |
| Decision table | vai trò × endpoint (buyer/organizer/ops/moderator → 200/403), cùng Idempotency-Key × body giống/khác (replay 200 / 422 key-reused), trạng thái đơn × hành động (HELD → issue 422; PAID → pay lại 409, huỷ hold 409), vé chưa/đã check-in (200/409), queue token của người khác (403) |
| Error guessing | header danh tính giả mạo, gọi `/internal`, `/metrics`, refresh token đã xoay vòng, QR bị sửa, webhook gửi lặp, double-submit |

Assertion chung (mức collection): không có 5xx, thời gian phản hồi < 5 s. Mỗi request kiểm tra mã trạng thái,
dạng lỗi `application/problem+json` (RFC 7807: `type`, `title`, `status`, `detail`; `type` cụ thể như
`/problems/quantity-not-allowed`) và các trường JSON chính. Header `Idempotency-Key` được sinh UUID mới ở
pre-request mức collection (`{{idem_key}}`); test idempotency dùng khoá cố định `{{hold_key}}`/`{{pay_key}}`.

Ghi chú: lỗi của identity (`/api/v1/auth/*`) trả `Content-Type: application/json` với cùng các trường RFC 7807
(không phải `application/problem+json`), test chấp nhận cả hai cho nhóm này.
