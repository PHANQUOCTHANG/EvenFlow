# Bảng test case — Luồng mua vé (EV-198)

| Mục | Giá trị |
|---|---|
| Chức năng | Luồng mua vé: trang sự kiện → phòng chờ → chọn vé, giữ vé → thanh toán → nhận vé điện tử |
| Jira | EV-198 — E2E Playwright luồng đầy đủ (mã backlog EVF-128) |
| Phiên bản kiểm thử | `develop` @ `13c11a7` (TC-BF-01 → 15); `develop` @ `d0d8b45` + nhánh `feature/EV-198-buy-flow-error-e2e` (TC-BF-16 → 29) |
| Ngày chạy | 2026-12-13 |
| Mức kiểm thử | E2E (hệ thống, qua trình duyệt) + unit/component ở tầng dưới (mục 6) |
| Kỹ thuật | Kiểm thử hộp đen theo kịch bản (use-case), phân vùng tương đương (thành công / 401 / 403 / 409 / 422 / 503), kiểm thử chuyển trạng thái (hàng đợi, giữ vé, đơn), kiểm thử hợp đồng API, kiểm thử thời gian (giả lập đồng hồ máy khách bằng `page.clock`), kiểm thử khả năng truy cập (axe-core) |

> Định dạng tạm thời. Khi có mẫu tài liệu của môn học, chuyển nguyên nội dung sang đúng mẫu
> (xem `README.md` §8).

---

## 1. Phạm vi và giả định

**Được kiểm (thật):** web Next.js bản build production (`output: "standalone"`, chạy `server.js` giống
`web.Dockerfile`), router, `sessionStorage`/`localStorage`, các hook và client gọi API, giao diện.

**Được giả lập:** toàn bộ backend. Playwright chặn mọi request của trình duyệt tới `E2E_API_BASE`
(`http://localhost:8080`) và trả về phản hồi **đúng hợp đồng HTTP** mà frontend đang gọi
(`tests/e2e/fixtures/api-mock.ts`). Phần render phía server của Next (`/events`, `/events/[slug]`) đọc
từ `fixtures/stub-api.mjs`, dùng chung `events.json`.

**Cơ chế chống "xanh giả" của bộ giả lập** (được kiểm bằng TC-BF-13, TC-BF-14): request tới API mà không
có handler, hoặc request `/v1/**` đi nhầm vào origin của web, đều bị ghi thành vi phạm và làm test fail kèm URL.

**Ngoài phạm vi lần chạy này:** backend thật (gateway, waitingroom, ticketing, payment, order), chạy trên
compose (AC Jira "chạy trên compose" vẫn **chưa đạt**, xem `docs/workflow/EV-198-e2e-playwright/spec.md` §1),
trình duyệt khác Chromium.

### Dữ liệu kiểm thử dùng chung

| Dữ liệu | Giá trị |
|---|---|
| Sự kiện | "Vietnam Tech Summit 2026", slug `vietnam-tech-summit-2026`, id `3f2c8a10-5b7e-4d21-9c3a-0e1f2a3b4c5d` |
| Hạng vé | "All-Access Executive Pass", 2.500.000 đ/vé |
| Số lượng mua | 2 → tổng **5.000.000 đ** |
| Người mua | Phiên đã đăng nhập (token ghi sẵn vào `localStorage`), role `buyer` |
| Token phòng chờ | `qt-e2e-7f3c2a91`, thứ hạng `42` |
| Đơn / phiên giữ vé | `order_id` `5b0e7c3a-…-2c9d4b6f8a01`, `hold_id` `9e4a1d72-…-3a1c5e8d2b04` |
| Mã vé trả về | `E2E00001`, `E2E00002` |
| Người nhận | "Nguyễn Văn E2E", `e2e@example.com`, `0901234567` |

## 2. Môi trường và cách chạy lại

| Thành phần | Phiên bản |
|---|---|
| Hệ điều hành | Windows 11 |
| Node.js | 22.12.0 |
| Playwright / trình duyệt | `@playwright/test` 1.49.1 / Chromium 131.0.6778.33 (headless) |
| Kiểm khả năng truy cập | `@axe-core/playwright` 4.10.2, thẻ `wcag2a, wcag2aa, wcag21a, wcag21aa` |
| Cấu hình | `retries: 0`, `timeout: 60s`, không dùng `waitForTimeout` (CI chặn) |

```bash
# 1. Build web production, API base trỏ tới backend giả
cd apps/web
npm ci
NEXT_PUBLIC_API_BASE=http://localhost:8080 npm run build
cp -r .next/static .next/standalone/apps/web/.next/static
cp -r public .next/standalone/apps/web/public
cd .next/standalone/apps/web && HOSTNAME=127.0.0.1 PORT=3000 node server.js   # để chạy

# 2. Chạy E2E (terminal khác)
cd tests/e2e
npm ci && npx playwright install chromium
BASE_URL=http://127.0.0.1:3000 E2E_API_BASE=http://localhost:8080 npx playwright test

# 3. Kiểm độ ổn định
BASE_URL=http://127.0.0.1:3000 npx playwright test specs/buy-flow.spec.ts --repeat-each=20 --retries=0
```

> **Lưu ý trên Windows:** dùng `BASE_URL=http://127.0.0.1:3000`, không dùng `localhost`. Lần chạy đầu
> với `localhost`, 4 test trong `i18n.spec.ts` (gọi HTTP trực tiếp, không qua trình duyệt) fail với
> `ECONNREFUSED ::1:3000`: Windows phân giải `localhost` ra IPv6 `::1` trong khi web chỉ nghe ở
> `127.0.0.1`. Đây là lỗi cấu hình môi trường, không phải lỗi sản phẩm; đổi sang `127.0.0.1` thì 39/39 đạt.
> Trên CI (Ubuntu) không gặp vì `localhost` ra `127.0.0.1`.

## 3. Tổng hợp kết quả

| Lần chạy | Số ca | Đạt | Không đạt | Thời gian |
|---|---|---|---|---|
| Toàn bộ bộ E2E (`tests/e2e`, 6 spec) | 39 | 39 | 0 | 46,9 s |
| Tình huống lỗi **mới** `buy-flow-errors.spec.ts` (G-1 → G-8, TC-BF-16 → 29), lần chạy đầu | 18 | 15 | **3** (TC-BF-28 EXPIRED: lỗi locator của test; TC-BF-28 DROPPED, TC-BF-29: lỗi sản phẩm) | 42 s |
| Sau bản sửa DEF-BF-01, 02: toàn bộ bộ E2E (7 spec), web build lại | 57 | 57 | 0 | 1,3 phút |
| Độ ổn định: `buy-flow-errors.spec.ts` × 20 lần, `retries: 0` | 360 | 360 | 0 | 7,2 phút |
| Unit web sau bản sửa (`npx vitest run`, thêm 3 test) | 2732 | 2732 | 0 | — |
| Riêng các test của luồng mua vé (bảng mục 4) | 10 test Playwright → 15 test case | 15 | 0 | — |
| Độ ổn định: `buy-flow.spec.ts` × 20 lần, `retries: 0` | 100 | 100 | 0 | 3,1 phút |
| Unit/component tầng dưới (Vitest, mục 6) | 525 (39 file) | 525 | 0 | — |

Kết luận: **toàn bộ 15 test case đạt**. Chưa phát hiện lỗi sản phẩm mới trong lần chạy này.

Tình huống lỗi (G-1 → G-8): **12/14 test case đạt** ở lần chạy đầu. Phát hiện **2 lỗi sản phẩm** (mục 7):
chỉnh lùi giờ máy khi đang giữ vé thì đồng hồ giữ vé **dài thêm** đúng bằng số phút chỉnh (DEF-BF-01), và khách
**mất chỗ** trong hàng đợi (DROPPED) thì không được báo, trang cứ hỏi trạng thái mãi (DEF-BF-02). Cả hai lỗi
nằm giữa các tầng: unit test của từng phần đều xanh.

## 4. Bảng test case tổng hợp

Mức ưu tiên: **Cao** = chặn luồng mua vé hoặc sai tiền; **TB** = sai trải nghiệm nhưng không mất tiền/vé.

| ID | Tên test case | Loại | Ưu tiên | Truy vết (AC) | Test tự động | Kết quả |
|---|---|---|---|---|---|---|
| TC-BF-01 | Vào phòng chờ từ trang sự kiện, thấy số thứ tự | Chức năng – luồng chính | Cao | AC-1 | `buy-flow.spec.ts:44` bước 1 | Đạt |
| TC-BF-02 | Được gọi lượt (ADMITTED) thì tự chuyển sang trang chọn vé | Chức năng – luồng chính | Cao | AC-1 | `buy-flow.spec.ts:44` bước 1 | Đạt |
| TC-BF-03 | Chọn 2 vé All-Access và giữ vé, thấy đồng hồ giữ vé | Chức năng – luồng chính | Cao | AC-1, AC-2 | `buy-flow.spec.ts:44` bước 2 | Đạt |
| TC-BF-04 | Request giữ vé gửi đúng token phòng chờ, khoá idempotency và body | Hợp đồng API | Cao | AC-2 | `buy-flow.spec.ts:44` bước 3 | Đạt |
| TC-BF-05 | Trang thanh toán hiện đúng hạng vé, số lượng, tổng tiền | Chức năng – luồng chính | Cao | AC-4 | `buy-flow.spec.ts:44` bước 4 | Đạt |
| TC-BF-06 | Thanh toán xong thấy đơn đã thanh toán, mã vé và QR | Chức năng – luồng chính | Cao | AC-1, AC-3 | `buy-flow.spec.ts:44` bước 5 | Đạt |
| TC-BF-07 | Request thanh toán gửi đúng đơn và đúng số tiền | Hợp đồng API | Cao | AC-3 | `buy-flow.spec.ts:44` bước 6 | Đạt |
| TC-BF-08 | Vào phòng chờ khi chưa xác thực (join trả 401) | Chức năng – ngoại lệ | Cao | AC-5 | `buy-flow.spec.ts:118` | Đạt |
| TC-BF-09 | Giữ vé khi hạng vé vừa hết (hold trả 409) | Chức năng – ngoại lệ | Cao | AC-6 | `buy-flow.spec.ts:135` | Đạt |
| TC-BF-10 | Trang chủ tải được | Smoke | TB | AC-10 | `smoke.spec.ts:3` | Đạt |
| TC-BF-11 | Luồng mua vé không có lỗi truy cập mức serious/critical (giao diện sáng và tối) | Khả năng truy cập | TB | EV-188 AC-1 | `a11y.spec.ts:130` × 2 theme | Đạt |
| TC-BF-12 | Phòng chờ báo lỗi 401 không có lỗi truy cập (sáng và tối) | Khả năng truy cập | TB | EV-188 AC-1 | `a11y.spec.ts:166` × 2 theme | Đạt |
| TC-BF-13 | Bộ giả lập ghi vi phạm khi request đi sai địa chỉ hoặc không có handler | Kiểm tra công cụ kiểm thử | Cao | AC-7 | `buy-flow.spec.ts:157` | Đạt |
| TC-BF-14 | Có vi phạm thì teardown làm test fail kèm URL | Kiểm tra công cụ kiểm thử | Cao | AC-7 | `buy-flow.spec.ts:182` | Đạt |
| TC-BF-15 | Bộ test luồng mua vé ổn định qua 20 lần chạy liên tiếp | Độ ổn định | Cao | AC-8 | `buy-flow.spec.ts` × 20 | Đạt (100/100) |
| TC-BF-16 | G-1: hết giờ giữ vé ngay trên trang chọn vé → báo hết hạn, mất nút tiếp tục; "Chọn lại vé" về trạng thái đầu | Chức năng – ngoại lệ | Cao | BR-O2 | `buy-flow-errors.spec.ts:97` | Đạt |
| TC-BF-17 | G-1: hết giờ giữ vé khi đang ở trang thanh toán → khoá form và nút, không gửi thanh toán | Chức năng – ngoại lệ | Cao | BR-O2 | `buy-flow-errors.spec.ts:113` | Đạt |
| TC-BF-18 | G-1: server báo hold hết hạn lúc bấm thanh toán (409) → báo hết hạn, ở lại trang, đúng 1 request | Chức năng – ngoại lệ | Cao | BR-O2 | `buy-flow-errors.spec.ts:128` | Đạt |
| TC-BF-19 | G-2: thanh toán thất bại → báo thất bại kèm lý do của cổng, không có vé, "Thử thanh toán lại" mang đúng đơn | Chức năng – ngoại lệ | Cao | AC-6 | `buy-flow-errors.spec.ts:161` | Đạt |
| TC-BF-20 | G-2: đơn EXPIRED / CANCELLED → thông báo riêng từng trạng thái, không báo đã thanh toán, không có vé | Chức năng – ngoại lệ | Cao | AC-6 | `buy-flow-errors.spec.ts:186` × 2 | Đạt |
| TC-BF-21 | G-3: vào thẳng trang chọn vé khi chưa xếp hàng → chặn ngay ở trình duyệt, không gọi giữ vé | Chức năng – ngoại lệ | Cao | BR-Q4 | `buy-flow-errors.spec.ts:200` | Đạt |
| TC-BF-22 | G-3: server trả 403 (chưa được gọi lượt) → banner quay lại phòng chờ | Chức năng – ngoại lệ | Cao | BR-Q4 | `buy-flow-errors.spec.ts:215` | Đạt |
| TC-BF-23 | G-3: token phòng chờ hết hạn (403 `/problems/queue-token-expired`) → xoá token cũ, link về phòng chờ | Chức năng – ngoại lệ | Cao | AC-10 | `buy-flow-errors.spec.ts:228` | Đạt |
| TC-BF-24 | G-4: vượt giới hạn (422 `per-identity-limit` / `quantity-not-allowed`) → báo đúng lý do, cho chọn lại | Chức năng – ngoại lệ | Cao | BR-O4 | `buy-flow-errors.spec.ts:248` × 2 | Đạt |
| TC-BF-25 | G-4: giao diện không cho chọn quá `max_per_order` (4) | Giá trị biên | TB | BR-O4 | `buy-flow-errors.spec.ts:261` | Đạt |
| TC-BF-26 | G-5: giữ vé trả 503 → "chưa xác định được kết quả", không mời bấm lại; tải lại trang và giữ lại thì dùng **cùng** `Idempotency-Key` | Chức năng – ngoại lệ | Cao | BR-O5 | `buy-flow-errors.spec.ts:273` | Đạt |
| TC-BF-27 | G-6: bấm đúp nút giữ vé và nút thanh toán → mỗi loại đúng 1 request | Chức năng – ngoại lệ | Cao | BR-O5 | `buy-flow-errors.spec.ts:304` | Đạt |
| TC-BF-28 | G-7: suất mua EXPIRED / mất chỗ DROPPED / hết vé SOLD_OUT → thông điệp riêng, không vào checkout; "Xếp hàng lại" vào lại hàng | Chuyển trạng thái | Cao | BR-Q6, BR-Q7, EVF-58 | `buy-flow-errors.spec.ts:353` × 2, `:384` | **Không đạt** (DROPPED) → DEF-BF-02; sau bản sửa: Đạt |
| TC-BF-29 | G-8: máy khách lệch giờ khi mở trang, rồi bị chỉnh lùi 5 phút khi đang giữ vé → đồng hồ vẫn theo giờ server | Thời gian / bảo mật | Cao | BR-O2 | `buy-flow-errors.spec.ts:412` | **Không đạt** → DEF-BF-01; sau bản sửa: Đạt |

TC-BF-16 → 29 nằm trong `tests/e2e/specs/buy-flow-errors.spec.ts`. Mã lỗi giả lập lấy đúng theo backend:
ticketing trả 403 kèm `/problems/queue-token-*` hoặc 403 không kèm type, 422 kèm `/problems/per-identity-limit` /
`/problems/quantity-not-allowed`; `GET /v1/orders/{id}` trả trạng thái đã dịch cho web (`orderStatusForClient`).

TC-BF-01 đến TC-BF-07 là các bước (`test.step`) nối tiếp nhau trong **một** test Playwright. Bước trước
fail thì các bước sau không chạy, nên chúng được ghi là test case riêng nhưng có tiền điều kiện là bước liền trước.

## 5. Chi tiết test case

### TC-BF-01 — Vào phòng chờ từ trang sự kiện, thấy số thứ tự

| | |
|---|---|
| Tiền điều kiện | Người mua đã đăng nhập. Sự kiện đang mở bán. API join trả `200 { state: "QUEUED", queue_token: "qt-e2e-7f3c2a91", rank: 42, poll_after_ms: 3500 }`; lần hỏi trạng thái đầu trả `QUEUED`, rank 42 |
| Bước | 1. Mở `/events/vietnam-tech-summit-2026`<br>2. Bấm nút "Vào phòng chờ mua vé" |
| Kết quả mong đợi | URL chuyển tới `/waiting/3f2c8a10-…`. Vùng "Thông tin vị trí hàng đợi" hiện "Số thứ tự của bạn" và số `42`. Có đúng 1 request `POST …/queue/join`. Không mở luồng SSE (`/queue/stream`), vì `poll_after_ms` 3500 > ngưỡng 3000 nên client phải dùng polling |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-BF-02 — Được gọi lượt thì tự chuyển sang trang chọn vé

| | |
|---|---|
| Tiền điều kiện | TC-BF-01 đạt. Lần hỏi trạng thái thứ hai trả `ADMITTED`, hạn mua 15 phút |
| Bước | 1. Chờ server trả `ADMITTED` (không thao tác gì) |
| Kết quả mong đợi | Tự chuyển tới `/checkout/3f2c8a10-…`, thấy tiêu đề cấp 1 "Chọn vé…" |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-BF-03 — Chọn 2 vé và giữ vé

| | |
|---|---|
| Tiền điều kiện | TC-BF-02 đạt. API hold trả `200 { order_id, hold_id, expires_at: now + 10 phút }` |
| Bước | 1. Bấm "Tăng số lượng All-Access Executive Pass" hai lần<br>2. Bấm "Giữ vé và thanh toán" |
| Kết quả mong đợi | Ô số lượng lần lượt hiện `1`, rồi `2`. Sau khi giữ vé thấy "Thời gian giữ vé còn…" và nút "Tiếp tục thanh toán" |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-BF-04 — Request giữ vé đúng hợp đồng

| | |
|---|---|
| Tiền điều kiện | TC-BF-03 đạt |
| Bước | 1. Kiểm request mà trình duyệt đã gửi khi giữ vé |
| Kết quả mong đợi | Đúng **1** request `POST http://localhost:8080/v1/events/{id}/holds` (không gửi nhầm vào origin của web). Header `X-Queue-Token` = `qt-e2e-7f3c2a91` (đúng token join trả về). Header `Idempotency-Key` không rỗng. Body = `{ ticket_type_id: "b6f0c2d4-…", quantity: 2 }`. Bộ giả lập không ghi vi phạm nào |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |
| Ghi chú | Ca này chặn lại hai lỗi đã từng có: lệch khoá lưu token phòng chờ (B1) và gọi URL tương đối (B2), xem `spec.md` §2 |

### TC-BF-05 — Trang thanh toán hiện đúng lựa chọn

| | |
|---|---|
| Tiền điều kiện | TC-BF-04 đạt |
| Bước | 1. Bấm "Tiếp tục thanh toán" |
| Kết quả mong đợi | URL `/checkout/{id}/payment` có `orderId` = `5b0e7c3a-…`, `holdId` = `9e4a1d72-…`. Thấy tiêu đề "Thanh toán đơn hàng", "All-Access Executive Pass", "2 vé", "5.000.000 đ", nút "Thanh toán 5.000.000 đ" |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |
| Ghi chú | Chặn lỗi cũ B3: trang thanh toán luôn hiện hạng vé đầu tiên × 1, sai số tiền |

### TC-BF-06 — Thanh toán xong nhận được vé

| | |
|---|---|
| Tiền điều kiện | TC-BF-05 đạt. API thanh toán trả `PENDING` kèm `redirect_url`; `GET /v1/orders/{id}` trả đơn `PAID` có 2 vé |
| Bước | 1. Nhập họ tên "Nguyễn Văn E2E", email `e2e@example.com`, SĐT `0901234567`<br>2. Bấm "Thanh toán 5.000.000 đ" |
| Kết quả mong đợi | Chuyển tới `/checkout/{id}/result`, URL có `e2e=paid-ok` (chứng tỏ chuyển trang theo phản hồi của server, không phải nhánh sandbox giả thành công) và `orderId` đúng. Thấy "Đã thanh toán thành công". Vùng "Danh sách vé điện tử" có `E2E00001`, `E2E00002`, mỗi vé có mã QR (SVG) ở trạng thái `ready`. Có ít nhất 1 request `POST /v1/orders/{id}/issue-tickets` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-BF-07 — Request thanh toán đúng đơn

| | |
|---|---|
| Tiền điều kiện | TC-BF-06 đạt |
| Bước | 1. Kiểm request thanh toán trình duyệt đã gửi |
| Kết quả mong đợi | Đúng **1** request `POST …/payments`, có `Idempotency-Key`. Body có `order_id` và `hold_id` khớp kết quả giữ vé, `amount` = `5000000`. Có ít nhất 1 request `GET /v1/orders/{id}` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-BF-08 — Vào phòng chờ khi chưa xác thực (401)

| | |
|---|---|
| Tiền điều kiện | API join trả `401 { title: "Unauthorized", detail: "identity required" }`. Gọi `/queue/status` hoặc `/queue/stream` bị coi là vi phạm |
| Bước | 1. Mở trang sự kiện<br>2. Bấm "Vào phòng chờ mua vé" |
| Kết quả mong đợi | Thấy thông báo (role `alert`) "Không thể vào phòng chờ" và "Bạn cần đăng nhập và xác thực OTP". Vẫn ở `/waiting/{id}`, không chuyển trang. Join chỉ gọi 1 lần, không hỏi trạng thái hàng đợi |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-BF-09 — Giữ vé khi hạng vé vừa hết (409)

| | |
|---|---|
| Tiền điều kiện | Đã vào phòng chờ và được gọi lượt như TC-BF-01, TC-BF-02. API hold trả `409 { title: "Conflict", detail: "sold out" }`. Gọi thanh toán bị coi là vi phạm |
| Bước | 1. Chọn All-Access × 2<br>2. Bấm "Giữ vé và thanh toán" |
| Kết quả mong đợi | Trong vùng "Tóm tắt đơn hàng" thấy thông báo "Đã hết vé" và "Phần vé bạn chọn vừa được người khác mua hết". Không có nút "Tiếp tục thanh toán". Hold gọi đúng 1 lần, không gọi thanh toán, vẫn ở `/checkout/{id}` |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-BF-10 — Trang chủ tải được

| | |
|---|---|
| Tiền điều kiện | Web đang chạy |
| Bước | 1. Mở `/` |
| Kết quả mong đợi | Tiêu đề cấp 1 là "EventFlow" |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-BF-11 — Khả năng truy cập của luồng mua vé (sáng và tối)

| | |
|---|---|
| Tiền điều kiện | Như TC-BF-01 đến TC-BF-06; chạy lần lượt với giao diện sáng và tối |
| Bước | Đi hết luồng mua vé; quét axe-core ở 5 điểm dừng: phòng chờ (QUEUED), trang chọn vé trước khi giữ, sau khi giữ, trang thanh toán, trang kết quả |
| Kết quả mong đợi | Không có vi phạm WCAG 2.1 A/AA mức `serious` hoặc `critical` ở cả 5 điểm dừng, cả 2 giao diện |
| Kết quả thực tế | Không có vi phạm chặn (2/2 lần chạy đạt) |
| Trạng thái | **Đạt** |

### TC-BF-12 — Khả năng truy cập của phòng chờ khi bị 401 (sáng và tối)

| | |
|---|---|
| Tiền điều kiện | Như TC-BF-08 |
| Bước | Lặp lại TC-BF-08, sau đó quét axe-core |
| Kết quả mong đợi | Không có vi phạm `serious`/`critical` ở cả 2 giao diện |
| Kết quả thực tế | Như mong đợi (2/2) |
| Trạng thái | **Đạt** |

### TC-BF-13 — Bộ giả lập ghi vi phạm thay vì im lặng

| | |
|---|---|
| Tiền điều kiện | Web đang chạy, bộ giả lập API bật |
| Bước | Từ trang chủ, gọi bằng `fetch`:<br>1. `POST /v1/events/evt-x/holds` (URL tương đối → origin của web)<br>2. `GET http://localhost:8080/v1/events/evt-x/unknown` (không có handler) |
| Kết quả mong đợi | Cả hai nhận mã `599`. Có đúng 2 vi phạm: vi phạm thứ nhất nêu URL `/holds` và "origin cua web", vi phạm thứ hai nêu URL `/unknown` và "khong co handler" |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |

### TC-BF-14 — Có vi phạm thì test fail kèm URL

| | |
|---|---|
| Tiền điều kiện | Như TC-BF-13 |
| Bước | 1. Gọi `POST /v1/events/evt-x/payments` tới origin của web<br>2. Gọi hàm teardown của fixture |
| Kết quả mong đợi | Request nhận `599`, có 1 vi phạm ghi `POST {url}`. Teardown ném lỗi, thông điệp chứa URL và "Vi pham gia lap API (AC-7)" |
| Kết quả thực tế | Như mong đợi |
| Trạng thái | **Đạt** |
| Ghi chú | TC-BF-13 và TC-BF-14 kiểm chính công cụ kiểm thử: chứng minh một request đi sai sẽ làm test **đỏ**, không bị giả lập che đi |

### TC-BF-15 — Ổn định qua 20 lần chạy

| | |
|---|---|
| Tiền điều kiện | Web build production đang chạy |
| Bước | `npx playwright test specs/buy-flow.spec.ts --repeat-each=20 --retries=0` |
| Kết quả mong đợi | 5 test × 20 lần = 100 lần chạy, 0 fail, không có test chập chờn |
| Kết quả thực tế | **100 passed** (3,1 phút) |
| Trạng thái | **Đạt** |
| Ghi chú | CI đã chạy cùng phép thử trước đó: 120/120, 0 flaky (run `38299195317`, xem `README.md` §1) |

### TC-BF-28 — Hàng đợi kết thúc (G-7)

| | |
|---|---|
| Tiền điều kiện | Đã vào phòng chờ (QUEUED, số thứ tự 42). Lần hỏi trạng thái thứ hai trả về trạng thái kết thúc; giống waitingroom thật, trạng thái đó giữ nguyên tới khi khách vào lại hàng |
| Bước | 1. Chờ trang nhận trạng thái kết thúc<br>2. Bấm "Xếp hàng lại" |
| Kết quả mong đợi | EXPIRED: "Suất mua đã hết hạn"; DROPPED: "Chỗ của bạn đã được trả lại"; SOLD_OUT (ngay từ lúc join): "Đã hết vé", không hỏi trạng thái. Không chuyển sang trang chọn vé. "Xếp hàng lại" gọi join lần hai và thấy lại số thứ tự |
| Kết quả thực tế (lần đầu) | EXPIRED, SOLD_OUT đúng. DROPPED: trang hiện "Chưa xác định được trạng thái — vui lòng thử lại sau một lát" và tiếp tục hỏi trạng thái mỗi 3,5 giây |
| Trạng thái | **Không đạt** (DROPPED) → DEF-BF-02. Sau bản sửa: **Đạt** |
| Ghi chú | Bản đầu của test cho lần hỏi thứ ba quay về QUEUED, nên trang "tự khỏi" và che mất lỗi; đã đổi giả lập cho đúng waitingroom (giữ DROPPED). Ca EXPIRED fail lần đầu do locator của test (chữ xuất hiện 2 lần: thẻ `sr-only` và tiêu đề), đã đổi sang `getByRole("heading")` |

### TC-BF-29 — Chỉnh giờ máy khách khi đang giữ vé (G-8)

| | |
|---|---|
| Tiền điều kiện | Đồng hồ máy khách chậm 30 phút so với server (`page.clock.install`). Hold có `expires_at` = giờ server + 10 phút |
| Bước | 1. Giữ vé, đọc đồng hồ giữ vé<br>2. Chỉnh lùi giờ máy thêm 5 phút (`page.clock.setSystemTime`), chờ 1,5 giây, đọc lại |
| Kết quả mong đợi | Bước 1: ~10:00 (offset từ `/api/time` bù độ lệch, không phải 40:00). Bước 2: đồng hồ **không tăng** |
| Kết quả thực tế (lần đầu) | Bước 1 đúng (599 giây). Bước 2: **898 giây**, tức đồng hồ dài thêm đúng 5 phút |
| Trạng thái | **Không đạt** → DEF-BF-01. Sau bản sửa: **Đạt** |
| Ghi chú | Unit test cũ "Đổi giờ máy khách không kéo dài được thời gian giữ ghế" chỉ kiểm độ lệch **có sẵn trước** khi đồng bộ, nên xanh |

## 6. Tình huống chưa có E2E

Các tình huống dưới đây là danh sách ứng viên ban đầu. G-1 → G-8 **đã có** E2E từ lần chạy 2026-12-13
(TC-BF-16 → 29, cột cuối); chỉ còn G-9.
Đây là danh sách ứng viên để viết thêm test case E2E.

| # | Tình huống | Unit/component đã có | E2E |
|---|---|---|---|
| G-1 | Hết thời gian giữ vé trước khi thanh toán | `use-hold-timer.test.tsx` ("đánh dấu expired nếu hold … đã quá hạn"); `payment-handoff-view.test.tsx` ("khoá form … khi hold đã quá hạn"); `use-payment-session.test.tsx` ("chặn submit khi hold đã hết hạn", "lỗi HOLD_EXPIRED trong lúc submit") | Có: TC-BF-16, 17, 18 |
| G-2 | Thanh toán thất bại / đơn bị huỷ | `order-result-view.test.tsx` ("render trạng thái FAILED … nút thử lại", "EXPIRED", "CANCELLED") | Có: TC-BF-19, 20 |
| G-3 | Giữ vé khi chưa được gọi lượt (403) | `hold-client.test.ts` ("chuyển lỗi 403 thành NOT_ADMITTED"); `use-hold-timer.test.tsx` ("từ chối tạo hold nếu không có queueToken") | Có: TC-BF-21, 22, 23 |
| G-4 | Vượt giới hạn số vé (422) | `hold-client.test.ts` ("422 … LIMIT_EXCEEDED") | Có: TC-BF-24, 25 |
| G-5 | Mất mạng / 503 khi giữ vé (không rõ kết quả) | `hold-client.test.ts` ("lỗi mạng hoặc 503 thành AMBIGUOUS"); `use-hold-timer.test.tsx` ("chuyển sang ambiguous …") | Có: TC-BF-26 |
| G-6 | Bấm giữ vé nhiều lần liên tiếp | `use-hold-timer.test.tsx` ("Bấm đặt nhiều lần không tạo hold trùng") | Có: TC-BF-27 |
| G-7 | Suất mua trong hàng đợi hết hạn / bị loại (EXPIRED, DROPPED), hết vé khi đang xếp hàng (SOLD_OUT) | `queue-status-panel.test.tsx` (mọi trạng thái hàng đợi) | Có: TC-BF-28 (phát hiện DEF-BF-02) |
| G-8 | Đổi giờ máy khách để kéo dài thời gian giữ | `use-hold-timer.test.tsx` ("Đổi giờ máy khách không kéo dài được thời gian giữ ghế") | Có: TC-BF-29 (phát hiện DEF-BF-01) |
| G-9 | Cả luồng trên backend thật (compose) | — | Chưa có, chờ đủ gateway + payment + order |

Số liệu tầng dưới đo cùng ngày (`npx vitest run` trên các file của luồng mua vé, 39 file, **525/525 đạt**):

| Nhóm | File | Test |
|---|---|---|
| `lib/hold-client` (+ contract) | 2 | 37 |
| `lib/payment-client` (+ contract) | 2 | 40 |
| `lib/queue-client` (+ contract) | 2 | 18 |
| `lib/queue-status` | 1 | 22 |
| `lib/queue-token` | 1 | 16 |
| `hooks/use-hold-timer`, `use-order-status`, `use-payment-session` | 6 | 26 |
| `components/checkout` | 19 | 229 |
| `components/queue` | 6 | 137 |
| **Tổng** | **39** | **525** |

## 7. Lỗi phát hiện

### DEF-BF-01 — Chỉnh lùi giờ máy khi đang giữ vé thì đồng hồ giữ vé dài thêm

| | |
|---|---|
| Mức độ | Cao: khách thấy còn thời gian trong khi hold trên server đã hết; bấm thanh toán thì bị báo hết hạn và mất vé đang giữ. Ngược lại, chỉnh **tiến** giờ thì trang báo hết hạn sớm, khách bỏ đi dù vẫn còn giữ ghế. Server vẫn đúng (không ai kéo dài được hold thật), lỗi nằm ở thông tin hiển thị |
| Phát hiện bởi | TC-BF-29 |
| Vị trí | `apps/web/src/hooks/use-server-time-sync.ts`: đo độ lệch với server **một lần** lúc mount (`offsetMs`); mọi đồng hồ đếm ngược tính `expires_at - (Date.now() + offsetMs)`. Đổi giờ máy sau đó làm `Date.now()` nhảy mà `offsetMs` không đổi |
| Ảnh hưởng | Đồng hồ giữ vé (trang chọn vé, trang thanh toán) và đồng hồ suất mua 15 phút ở phòng chờ |
| Cách sửa | Mỗi giây so độ trôi của `Date.now()` với `performance.now()` (đồng hồ đơn điệu, không theo giờ hệ thống). Lệch quá 2 giây nghĩa là giờ máy vừa bị chỉnh → **đồng bộ lại** với `/api/time`. Không tự trừ bước nhảy vì trên một số hệ điều hành `performance.now()` dừng khi máy ngủ, khi đó server mới là nguồn đúng. Đồng bộ lại thất bại thì giữ offset cũ (vẫn đúng hơn giờ máy vừa bị chỉnh) |
| Kiểm lại | 2 unit test mới trong `use-server-time-sync.test.tsx` đỏ khi bỏ bản sửa; TC-BF-29 đạt |

### DEF-BF-02 — Khách mất chỗ trong hàng đợi (DROPPED) không được báo, trang hỏi trạng thái mãi

| | |
|---|---|
| Mức độ | Trung bình: khách rớt mạng quá hạn giữ chỗ (90 giây + 5 phút) chỉ thấy "Chưa xác định được trạng thái — thử lại sau một lát", không biết mình đã mất chỗ và phải xếp lại từ đầu; trang tiếp tục gọi `/queue/status` mỗi 3,5 giây |
| Phát hiện bởi | TC-BF-28 (DROPPED) |
| Vị trí | `apps/web/src/lib/queue-status.ts`, `KNOWN_STATES`: thiếu `DROPPED`, nên `normalizePosition` đổi `DROPPED` của waitingroom (`services/waitingroom/internal/domain/heartbeat.go`) thành `UNKNOWN` — trạng thái không phải kết thúc |
| Vì sao chưa ai thấy | Panel trạng thái có sẵn thông điệp DROPPED và `isTerminalState` có `DROPPED`, đều có unit test; nhưng không test nào đi từ **payload** của server tới panel |
| Cách sửa | Thêm `DROPPED` vào `KNOWN_STATES`; unit test mới trong `queue-status.test.ts` |

### Lỗi của chính bộ test (đã sửa)

| Lỗi | Biểu hiện | Cách sửa |
|---|---|---|
| Locator trùng (TC-BF-28 EXPIRED) | `getByText` khớp 2 phần tử: câu `sr-only` cho trình đọc màn hình và tiêu đề | Dùng `getByRole("heading")` |
| Giả lập che lỗi (TC-BF-28 DROPPED) | Bản đầu cho lần hỏi thứ ba quay về QUEUED, trang "tự khỏi" | Giữ DROPPED tới khi vào lại hàng, như waitingroom thật |
| Kết thúc test khi trang còn đang tải (TC-BF-27) | Lần chạy ×20 đầu tiên: 2/20 fail, chạy riêng ×30: 6/30. Test dừng ngay khi tới URL kết quả; lúc teardown gỡ route, request của trang còn đang bay (`/api/v1/events/…`, `issue-tickets`) rơi vào stub `:8080` (không có CORS) và bộ giả lập ghi vi phạm CORS. Không phải lỗi sản phẩm | Chờ trang kết quả tải xong (đơn PAID, QR ở trạng thái `ready`) như test luồng chính; chạy riêng ×40: 40/40 |
