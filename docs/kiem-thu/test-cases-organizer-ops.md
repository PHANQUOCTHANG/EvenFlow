# Bảng Test Case — Ban Tổ Chức (Organizer) & War Room Vận Hành (Ops)

| Mục | Giá trị |
|---|---|
| Chức năng | Tạo & quản lý sự kiện (`EventWizard`), kiểm duyệt sự kiện, Dashboard doanh số Organizer, War Room Ops (`Queue`, `Inventory`, `AI Mode`), Admit Controller |
| Tham chiếu nghiệp vụ | `docs/01-nghiep-vu.md` §2.1 (`BR-E1..E5`), §2.2 (`BR-Q5.1..Q5.9`), §3 (RBAC) |
| Công cụ kiểm thử | Vitest (`apps/web`), `go test -race` (`services/event`, `services/waitingroom`), `pytest` (`services/ai-worker/tests/test_ops_api.py`), Playwright E2E (`ops-warroom` contracts) |
| Ngày cập nhật | 2026-12-15 |

---

## 1. Phạm vi và Giả định

- **Frontend Organizer & Ops (`apps/web`):** Kiểm tra render dữ liệu thật theo hợp đồng HTTP (`ops-service.ts`, `organizer-service.ts`), hook `useOpsWarRoom`, `useOrganizerSales`, `OpsWarRoom`, `EventWizard`, `SalesDashboard`, `ModerationStatusCard`, trạng thái lỗi/404 (`OpsNotFoundView`).
- **Backend Go (`services/event`, `services/waitingroom`):** Kiểm tra ràng buộc vòng đời sự kiện (`BR-E1..E3`), cơ chế Admit Controller (`BR-Q5.1..Q5.9`: fencing token, adaptive throttling, leader handoff, Redis manual override).
- **Backend AI Worker (`services/ai-worker`):** Kiểm tra hợp đồng API `GET /v1/ops/ai/mode` (kiểm tra header `X-Identity-Id` UUID, `X-Identity-Role: ops`, loại bỏ `policy` khỏi response Ops).

---

## 2. Cách chạy lại

```powershell
# Frontend Organizer & Ops unit tests
npm --prefix apps/web test -- src/components/organizer src/components/ops src/lib/ops-service.test.ts src/lib/organizer-service.test.ts src/hooks/use-ops-war-room.test.tsx src/hooks/use-organizer-sales.test.tsx

# AI Worker Ops API contract tests (trong Docker CI image)
docker run --rm -v "${PWD}/services/ai-worker:/app" -w /app ghcr.io/astral-sh/uv:0.9.30-python3.12-bookworm-slim sh -c "uv run pytest -q tests/test_ops_api.py"
```

---

## 3. Bảng Test Case Tổng hợp

| ID | Tên test case | Loại | Ưu tiên | Truy vết | Test tự động |
|---|---|---|---|---|---|
| `TC-OO-01` | Tạo sự kiện qua `EventWizard` kèm hạng vé hợp lệ (`quota > 0`) | Chức năng | Cao | BR-E1 | `event-wizard.test.tsx`, `services/event` |
| `TC-OO-02` | Chặn chuyển `SCHEDULED` nếu `sale_start_at < now + 30 phút` | Nghiệp vụ biên | Cao | BR-E2 | `services/event` |
| `TC-OO-03` | Khi đang `ON_SALE`: cấm giảm `quota`, cho phép tăng `quota` | Bất biến nghiệp vụ | Cao | BR-E3 | `services/event` |
| `TC-OO-04` | Hiển thị kết quả AI scan (`AUTO_APPROVED`/`NEEDS_HUMAN`/`REJECTED`) | Chức năng | TB | BR-E4, BR-E5 | `moderation-status-card.test.tsx` |
| `TC-OO-05` | Organizer xem danh sách sự kiện, trạng thái rỗng & retry khi lỗi | Chức năng | TB | — | `event-list.test.tsx`, `organizer-service.test.ts` |
| `TC-OO-06` | Dashboard doanh số Organizer tính đúng doanh thu & cổng thanh toán | Chức năng | Cao | — | `sales-dashboard.test.tsx`, `use-organizer-sales.test.tsx` |
| `TC-OO-07` | Ops War Room tải tổng hợp 3 API (`queue`, `inventory`, `ai/mode`) | Chức năng / Hợp đồng | Cao | — | `ops-warroom.test.tsx`, `use-ops-war-room.test.tsx`, `ops-service.test.ts` |
| `TC-OO-08` | Ops ghi đè `admit_rate` thủ công kèm lý do audit | Vận hành / Audit | Cao | BR-Q5.5 | `ops-warroom.test.tsx`, `services/waitingroom` |
| `TC-OO-09` | Ops tạm dừng khẩn cấp (`rate = 0`) và xóa ghi đè về tự động | Vận hành khẩn cấp | Cao | BR-Q5.5 | `ops-warroom.test.tsx`, `services/waitingroom` |
| `TC-OO-10` | Từ chối `admit_rate` âm hoặc vượt trần `MaxRate` (`400 Bad Request`) | Biên / Validation | Cao | BR-Q5.4 | `ops-service.test.ts`, `services/waitingroom` |
| `TC-OO-11` | Fencing token từ chối leader cũ & giữ nguyên nhịp khi đổi leader | Đồng thời / HA | Cao | BR-Q5.1, Q5.6, Q5.7 | `services/waitingroom` |
| `TC-OO-12` | Giảm tốc ×0,7 khi `p99 > 800ms` / `error > 2%` / mất tín hiệu | Hiệu năng / Backpressure | Cao | BR-Q5.2, Q5.3, Q5.8 | `services/waitingroom` |
| `TC-OO-13` | `GET /v1/ops/ai/mode` kiểm tra `X-Identity-Id`/`Role` & schema chuẩn | Hợp đồng API / Bảo mật | Cao | Contracts §5.1 | `services/ai-worker/tests/test_ops_api.py` |
| `TC-OO-14` | War Room xử lý `404 Not Found` (`OpsNotFoundView`) & hết phiên | Ngoại lệ UI | TB | — | `not-found.test.tsx`, `ops-warroom.test.tsx` |

---

## 4. Chi tiết Test Case

### TC-OO-01 — Tạo sự kiện mới qua `EventWizard` (`BR-E1`)
| | |
|---|---|
| Tiền điều kiện | Người dùng có vai trò `organizer` đang ở `/organizer/events/new`. |
| Bước | 1. Điền tên, địa điểm, thời gian mở bán<br>2. Thêm ít nhất 1 hạng vé với `quota > 0` và `price >= 0`<br>3. Submit biểu mẫu |
| Kết quả mong đợi | Wizard hợp lệ ở trạng thái cho phép gửi; nếu chưa có hạng vé nào có `quota > 0` thì chặn chuyển sang `SCHEDULED`. |

### TC-OO-02 — Kiểm tra ngưỡng pre-warm tối thiểu 30 phút (`BR-E2`)
| | |
|---|---|
| Tiền điều kiện | Sự kiện ở trạng thái `PENDING_REVIEW` có `sale_start_at` cách hiện tại 29 phút 59 giây (dưới biên) và 30 phút 01 giây (trên biên). |
| Bước | 1. Gọi nghiệp vụ duyệt sự kiện |
| Kết quả mong đợi | Ca 29p59s bị từ chối vì không đủ thời gian pre-warm hạ tầng; ca 30p01s chuyển `SCHEDULED` hợp lệ. |

### TC-OO-03 — Cấm giảm `quota` khi đang mở bán (`BR-E3`)
| | |
|---|---|
| Tiền điều kiện | Sự kiện đang ở trạng thái `ON_SALE`, hạng vé có `quota = 500`. |
| Bước | 1. Thử cập nhật `quota = 450` (giảm)<br>2. Thử cập nhật `quota = 600` (tăng) |
| Kết quả mong đợi | Thao tác giảm bị từ chối; thao tác tăng thành công và phát sự kiện `inventory.increased`. |

### TC-OO-04 — Hiển thị thẻ kiểm duyệt AI & cho phép Moderator lật ngược (`BR-E4`, `BR-E5`)
| | |
|---|---|
| Tiền điều kiện | Có snapshot kết quả kiểm duyệt kèm điểm rủi ro và lý do (`NEEDS_HUMAN`, `AUTO_REJECTED`, `AUTO_APPROVED`). |
| Bước | 1. Render `ModerationStatusCard` cho từng trạng thái |
| Kết quả mong đợi | Hiển thị badge trạng thái đúng, lý do kiểm duyệt minh bạch để Organizer hiểu và Moderator xử lý. |

### TC-OO-05 & TC-OO-06 — Danh sách sự kiện & Dashboard Doanh số Organizer
| | |
|---|---|
| Tiền điều kiện | Organizer truy cập `/organizer/events` và `/organizer/events/{id}/sales`. |
| Bước | 1. Kiểm tra render danh sách sự kiện khi có dữ liệu, khi rỗng và bấm `"Thử lại"` khi API 5xx<br>2. Kiểm tra `SalesDashboard` nhận JSON từ `/v1/organizer/events/{id}/sales` |
| Kết quả mong đợi | Tổng doanh thu (`gross_revenue_cents`), `tickets_sold`/`quota`, từng hạng vé và breakdown theo cổng thanh toán (`vnpay`, `sandbox`) hiển thị khớp dữ liệu API. |

### TC-OO-07 — War Room tải dữ liệu trực tiếp với `Cache-Control: no-store`
| | |
|---|---|
| Tiền điều kiện | Tài khoản `ops` truy cập `/ops/events/{id}`. |
| Bước | 1. Kiểm tra các request `GET /v1/ops/events/{id}/queue`, `.../inventory`, `GET /v1/ops/ai/mode` |
| Kết quả mong đợi | Mọi request dùng `no-store`, hiển thị đủ số liệu `lobby`, `queued`, `admitted_active`, tồn kho từng tier, sức khỏe checkout (`p99_ms`, `error_rate`, `db_pool_usage`) và nấc AI. |

### TC-OO-08 & TC-OO-09 — Ops ghi đè nhịp mở cổng, tạm dừng (`rate = 0`) & khôi phục (`BR-Q5.5`)
| | |
|---|---|
| Tiền điều kiện | Ops đang xem War Room của sự kiện. |
| Bước | 1. Nhập `rate_per_sec = 100` + lý do, gửi `PUT /v1/ops/events/{id}/admit-override`<br>2. Thử tạm dừng khẩn cấp với `rate_per_sec = 0`<br>3. Bấm gỡ ghi đè (`DELETE .../admit-override`) |
| Kết quả mong đợi | Server trả `audit: "recorded"`, UI hiện badge đang ghi đè hoặc `"Tạm dừng"` khi `rate = 0`. Sau `DELETE`, controller quay lại nhịp tự động. |

### TC-OO-10 — Chặn `admit_rate` vượt biên (`BR-Q5.4`)
| | |
|---|---|
| Tiền điều kiện | Gửi `PUT /v1/ops/events/{id}/admit-override` với `rate_per_sec = -1`, `10001` (vượt trần), hoặc thiếu `reason`. |
| Bước | 1. Xác thực kiểm tra đầu vào phía client và handler |
| Kết quả mong đợi | Bị từ chối với HTTP `400` (`type: "/problems/invalid-override"`), không áp dụng ghi đè lên Redis. |

### TC-OO-11 & TC-OO-12 — Admit Controller: Fencing token, Đổi leader & Adaptive Throttling
| | |
|---|---|
| Tiền điều kiện | Chạy unit test `services/waitingroom` (hạ tầng controller + Redis fake/eval). |
| Bước | 1. Thử lệnh thả từ leader cũ mang fencing token lỗi thời<br>2. Giả lập `p99 > 800ms`, `error_rate > 2%`, `db_pool > 80%`, hoặc mất tín hiệu sức khỏe |
| Kết quả mong đợi | Fencing token cũ bị Redis từ chối; khi quá tải/mất tín hiệu controller giảm nhịp `×0.7` và giữ nhịp 5 tick chống dao động răng cưa (`BR-Q5.8`), không bao giờ dừng hẳn về 0 trừ khi Ops yêu cầu. |

### TC-OO-13 — Hợp đồng API `GET /v1/ops/ai/mode` (`test_ops_api.py`)
| | |
|---|---|
| Tiền điều kiện | Gọi ASGI app `services/ai-worker` với các tổ hợp header khác nhau. |
| Bước | 1. Gọi với `X-Identity-Id` là UUID và `X-Identity-Role: ops`<br>2. Gọi với role `buyer`, `organizer`, `moderator`, `""` hoặc thiếu UUID |
| Kết quả mong đợi | Role `ops` nhận `200` gồm đúng 4 khóa `{mode, manual_override, signals, generated_at}` (không có `policy`). Sai role trả `403 /problems/forbidden`; thiếu/sai UUID trả `401 /problems/unauthorized`. |

### TC-OO-14 — War Room xử lý `404` và hết hạn phiên
| | |
|---|---|
| Tiền điều kiện | `eventId` không tồn tại hoặc token trả `401 AUTH_REQUIRED`. |
| Bước | 1. Mở trang War Room cho sự kiện không tồn tại hoặc mô phỏng token hết hạn |
| Kết quả mong đợi | Hiển thị giao diện không tìm thấy sự kiện thân thiện (`OpsNotFoundView`) hoặc khối `SignInRequired` thay vì crash trắng màn hình. |
