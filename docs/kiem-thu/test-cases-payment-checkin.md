# Bảng Test Case — Kho Vé, Thanh Toán, Edge Cases & Check-in

| Mục | Giá trị |
|---|---|
| Chức năng | Giữ vé (Zero Oversell, 10:00 TTL, Per-Identity Limit, Hủy giữ vé), Trạng thái biên Phòng chờ (`SOLD_OUT`, `EXPIRED`), Idempotency, Thanh toán Webhook, Đối soát & Vé QR Check-in |
| Tham chiếu nghiệp vụ | `docs/01-nghiep-vu.md` §2.2 (`BR-Q6`, `BR-Q7`), §2.3 (`BR-O1..O8`), `AGENTS.md` |
| Công cụ kiểm thử | Go `go test -race` (`TestNoOversell ×200`), Vitest (`apps/web`), Playwright E2E (`buyer-edge-cases.spec.ts`, `buy-flow.spec.ts`) |
| Nhánh chứa bộ test mở rộng | `feature/EV-180-frontend-unit-tests`, `feature/EV-198-e2e-full-journeys`, `develop` (`services/ticketing`) |
| Ngày cập nhật | 2026-12-15 |

---

## 1. Phạm vi và Giả định

- **Bất biến đồng thời & kho vé:** Kiểm trực tiếp trên mã Go + Postgres/Redis trong `services/ticketing` qua `oversell-gate.yml` (`TestNoOversell` 200 lượt chạy đồng thời).
- **Trải nghiệm biên người mua (UI & E2E):** Kiểm trên `apps/web` (`CheckoutView`, `CancelHoldDialog`, `WaitingRoom`, `useHoldTimer`, `hold-client.ts`, `idempotency.ts`) qua Vitest và Playwright `buyer-edge-cases.spec.ts`.

---

## 2. Cách chạy lại

```powershell
# 1. Frontend unit tests (idempotency, waiting-room edges, checkout-page-client)
npm --prefix apps/web test -- src/lib/idempotency.test.ts src/components/queue/waiting-room.edges.test.tsx src/components/checkout

# 2. Playwright E2E Buyer Edge Cases (web production chạy ở 127.0.0.1:3000)
$env:BASE_URL = "http://127.0.0.1:3000"
npx --prefix tests/e2e playwright test specs/buyer-edge-cases.spec.ts

# 3. Go Zero-Oversell Gate (cần Docker chạy Postgres/Redis testcontainers)
docker run --rm -v "${PWD}:/repo" -w /repo/services/ticketing golang:1.26 go test -race -count=1 ./internal/...
```

---

## 3. Bảng Test Case Tổng hợp

| ID | Tên test case | Phân hệ | Ưu tiên | Truy vết | Test tự động |
|---|---|---|---|---|---|
| `TC-PC-01` | 200 yêu cầu giữ vé đồng thời không vượt `quota` (`HELD+PAID+ISSUED <= quota`) | Ticketing Concurrency | **P0** | BR-O1 | `TestNoOversell ×200` (`oversell-gate.yml`) |
| `TC-PC-02` | Đồng hồ giữ vé 10:00 bám theo `expires_at` server + bù clock skew | Checkout UI | Cao | BR-O2 | `use-server-countdown.test.tsx`, `use-hold-timer.test.tsx` |
| `TC-PC-03` | 1 khách chỉ có 1 hold/sự kiện (`ALREADY_HOLDING` trả lại hold cũ) | Ticketing / Hold | Cao | BR-O3 | `services/ticketing` |
| `TC-PC-04` | Giữ vé trả `422 /problems/per-identity-limit` → alert cảnh báo & chặn TT | Buyer Edge / E2E | Cao | BR-O4 | `buyer-edge-cases.spec.ts`, `hold-client.test.ts` |
| `TC-PC-05` | Giữ vé trả `422 /problems/quantity-not-allowed` → báo lỗi số lượng đơn | Checkout UI | Cao | BR-O4 | `checkout-view.test.tsx`, `hold-client.test.ts` |
| `TC-PC-06` | `Idempotency-Key` bắt buộc & sinh khóa ổn định trên API ghi | Ticketing + Web | Cao | BR-O5 | `idempotency.test.ts`, `buy-flow.spec.ts`, `services/ticketing` |
| `TC-PC-07` | Hủy giữ vé tự nguyện: `"Giữ lại"` giữ hold; xác nhận gọi `DELETE /holds/{id}` | Buyer Edge / E2E | Cao | AC-11 | `buyer-edge-cases.spec.ts`, `checkout-view.test.tsx` |
| `TC-PC-08` | Phòng chờ nhận `SOLD_OUT` lúc join → dừng poll `/status` & `/stream` | WaitingRoom / E2E | Cao | BR-Q6 | `buyer-edge-cases.spec.ts`, `waiting-room.edges.test.tsx` |
| `TC-PC-09` | Phòng chờ nhận `EXPIRED` → hiển thị panel hết hạn & `"Xếp hàng lại"` | WaitingRoom / E2E | Cao | BR-Q7 | `buyer-edge-cases.spec.ts`, `waiting-room.edges.test.tsx` |
| `TC-PC-10` | Queue token lỗi (`401`/`403`) ở checkout → xóa token & mời về phòng chờ | Checkout Recovery | TB | AC-10 | `checkout-view.test.tsx`, `hold-client.test.ts` |
| `TC-PC-11` | Webhook thanh toán exactly-once (`provider_txn_id` UNIQUE + `payment_inbox`) | Payment / Ticketing | **P0** | BR-O6 | `services/payment`, `services/ticketing` |
| `TC-PC-12` | Trả kho idempotent (`WHERE released_at IS NULL`) chống double-release | Ticketing | **P0** | BR-O7 | `services/ticketing` |
| `TC-PC-13` | Reconcile job tự xử lý đơn `PAYMENT_PENDING` treo quá 15 phút | Payment / Ticketing | Cao | §2.3 | `services/payment`, `services/ticketing` |
| `TC-PC-14` | Phát hành vé QR ký HMAC (`jti`) & check-in 1 lần (`ISSUED → CHECKED_IN`) | Ticketing / Gate | Cao | BR-O8 | `buy-flow.spec.ts`, `order-result-view.test.tsx`, `services/ticketing` |

---

## 4. Chi tiết Test Case

### TC-PC-01 — Bất biến Zero Oversell (`BR-O1`, `TestNoOversell ×200`)
| | |
|---|---|
| Tiền điều kiện | Hạng vé có `quota = K` hữu hạn, chạy đồng thời nhiều người mua hơn `K` trên Postgres transaction + Redis Lua. |
| Bước | 1. Phóng đồng thời các goroutine gọi `CreateHold` vượt tổng `K`<br>2. Lặp kịch bản 200 lần trong `oversell-gate.yml` |
| Kết quả mong đợi | Tổng số vé ở các trạng thái chiếm chỗ (`HELD + PAID + ISSUED`) **không bao giờ** lớn hơn `K`; không âm cột `available` (`CHECK (available >= 0)`). |

### TC-PC-02 & TC-PC-03 — Đồng hồ 10:00 & `ALREADY_HOLDING` (`BR-O2`, `BR-O3`)
| | |
|---|---|
| Tiền điều kiện | Hold được tạo với `expires_at = now + 10m`; khách gọi `CreateHold` lần thứ hai khi hold cũ còn hạn. |
| Bước | 1. Đo đếm ngược so với `offsetMs` từ `/api/time`<br>2. Gửi yêu cầu tạo hold thứ hai khi đã có hold active |
| Kết quả mong đợi | Lần 2 trả lại đúng hold hiện có (cùng `hold_id`, `expires_at`, hạng vé, số lượng), không trừ thêm kho và không reset 10:00. |

### TC-PC-04 & TC-PC-05 — Vượt hạn mức vé (`422`, `BR-O4`)
| | |
|---|---|
| Tiền điều kiện | Người mua có `queue_token` hợp lệ tại `/checkout/{eventId}`. API `POST /v1/events/{id}/holds` trả `422` (`type: "/problems/per-identity-limit"` hoặc `"/problems/quantity-not-allowed"`). |
| Bước | 1. Chọn 2 vé và bấm `"Giữ vé và thanh toán"` |
| Kết quả mong đợi | Hiển thị `<Alert variant="warning">` chứa thông điệp `"Bạn đã đạt giới hạn số vé cho sự kiện này."` (hoặc vượt giới hạn một đơn). Nút `"Tiếp tục thanh toán"` không xuất hiện. |

### TC-PC-06 — Idempotency trên các API ghi (`BR-O5`)
| | |
|---|---|
| Tiền điều kiện | Gửi `POST /holds`, `DELETE /holds/{id}`, `POST /payments`. |
| Bước | 1. Gửi request kèm `Idempotency-Key` trong header<br>2. Gửi lặp lại cùng `Idempotency-Key` |
| Kết quả mong đợi | Mọi request ghi phía client đều đính `Idempotency-Key` khác rỗng (`lib/idempotency.test.ts`); server trả lại đúng response đã lưu của lần 1, không tạo hold/thanh toán trùng. |

### TC-PC-07 — Hủy giữ vé tự nguyện có hộp thoại xác nhận (`AC-11`, `buyer-edge-cases.spec.ts`)
| | |
|---|---|
| Tiền điều kiện | Đang có hold active trên `/checkout/{eventId}` với nút `"Tiếp tục thanh toán"` và `"Huỷ giữ vé"`. |
| Bước | 1. Bấm `"Huỷ giữ vé"` → trong hộp thoại `role="alertdialog"`, bấm `"Giữ lại"`<br>2. Bấm `"Huỷ giữ vé"` lần 2 → trong hộp thoại, bấm `"Huỷ giữ vé"` |
| Kết quả mong đợi | Sau bước 1: hộp thoại đóng, hold còn nguyên, không có request `DELETE`. Sau bước 2: có đúng 1 request `DELETE /v1/holds/{holdId}` mang `Idempotency-Key`, trả `204`, xóa hold cục bộ và khôi phục nút `"Giữ vé và thanh toán"`. |

### TC-PC-08 & TC-PC-09 — Trạng thái biên Phòng chờ `SOLD_OUT` & `EXPIRED` (`BR-Q6`, `BR-Q7`)
| | |
|---|---|
| Tiền điều kiện | Trường hợp A: `POST /queue/join` trả `state: "SOLD_OUT"`. Trường hợp B: `GET /queue/status` trả `state: "EXPIRED"`. |
| Bước | 1. Truy cập `/waiting/{eventId}` ở hai kịch bản |
| Kết quả mong đợi | TH A: hiển thị `"Đã hết vé"`, cấm gọi `/queue/status` và `/queue/stream`. TH B: hiển thị `"Suất mua đã hết hạn"` cùng giải thích không được ưu tiên và nút `"Xếp hàng lại"`. |

### TC-PC-10 — Hồi phục khi `queue_token` hết hạn ở Checkout (`AC-10`)
| | |
|---|---|
| Tiền điều kiện | `POST /holds` trả `401`/`403` với problem liên quan tới queue token. |
| Bước | 1. Thử giữ vé |
| Kết quả mong đợi | Tự động xóa `ef:queue:token:{eventId}` khỏi `sessionStorage` và hiển thị cảnh báo kèm liên kết quay lại `/waiting/{eventId}`. |

### TC-PC-11 .. TC-PC-13 — Webhook Exactly-Once, Trả kho Idempotent & Reconcile (`BR-O6`, `BR-O7`)
| | |
|---|---|
| Tiền điều kiện | Có giao dịch thanh toán hoặc hold hết TTL trong `services/payment` & `services/ticketing`. |
| Bước | 1. Gửi lặp 2 lần cùng `provider_txn_id`; gửi webhook trước khi có bản ghi đơn<br>2. Chạy nhả kho hold hết hạn 2 lần liên tiếp<br>3. Để đơn `PAYMENT_PENDING` quá 15 phút và chạy reconcile job |
| Kết quả mong đợi | Webhook trùng là no-op trả `200`; webhook đến sớm lưu `payment_inbox` để replay. Trả kho kiểm `WHERE released_at IS NULL` nên chỉ cộng lại tồn kho đúng 1 lần. Reconcile đồng bộ lại trạng thái `PAID` hoặc `CANCELLED` trả kho. |

### TC-PC-14 — Vé QR HMAC & Check-in 1 lần (`BR-O8`)
| | |
|---|---|
| Tiền điều kiện | Đơn hàng ở trạng thái `PAID`, gọi `POST /v1/orders/{id}/issue-tickets` tạo vé `ISSUED` kèm chữ ký `jti`. |
| Bước | 1. Hiển thị mã QR SVG ở trang `/checkout/{id}/result`<br>2. Quét check-in cùng vé 2 lần ở cổng soát vé |
| Kết quả mong đợi | Lần quét 1 chuyển `ISSUED → CHECKED_IN` hợp lệ; lần quét 2 bị từ chối chống dùng lại / sao chép vé. |
