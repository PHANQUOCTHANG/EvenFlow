# Hồ sơ Lỗi Thực tế (Defect Log) — EventFlow

| Mục | Giá trị |
|---|---|
| Dự án | **EventFlow** |
| Ngày cập nhật | 2026-12-15 |
| Nguồn đối chiếu | `docs/kiem-thu/README.md` §7, `docs/kiem-thu/test-cases-buy-flow.md` §2 & §5, `docs/01-nghiep-vu.md` §2.3, `.github/scripts/gates.sh` |

> Hồ sơ này ghi nhận các **lỗi thật** (product defects & environment/tooling defects) đã được phát hiện trong quá trình phát triển và kiểm thử EventFlow, kèm nguyên nhân gốc rễ, cách khắc phục và test/gate chống hồi quy.

---

## 1. Thống kê tổng hợp

| Mức độ | Tổng số | Đã đóng (Closed / Resolved) | Đang mở (Open) |
|---|---:|---:|---:|
| **Critical (P0)** | 3 | 3 | 0 |
| **High (P1)** | 3 | 3 | 0 |
| **Medium (P2)** | 1 | 1 | 0 |
| **Low / Env** | 2 | 2 | 0 |
| **Tổng cộng** | **9** | **9** | **0** |

---

## 2. Danh sách lỗi tổng hợp

| ID | Tóm tắt lỗi | Phân hệ | Mức độ | Tầng phát hiện | Trạng thái |
|---|---|---|---|---|---|
| `DEF-001` | Nhánh `503` của `/api/readyz` bị xóa khỏi bản build production | `apps/web` (Readiness) | Critical | Kiểm tra build artifact (`gates.sh` C4.5) | Đã đóng |
| `DEF-002` | `process.once("SIGTERM")` làm SIGTERM thứ 2 giết pod exit `143` | `apps/web` (`instrumentation.ts`) | High | Container Linux (`docker kill -s SIGTERM`) | Đã đóng |
| `DEF-003` | Lệch tên khóa `sessionStorage` token phòng chờ giữa WaitingRoom và Checkout | `apps/web` (`queue-token.ts`) | Critical | Playwright E2E (`EV-198` B1) | Đã đóng |
| `DEF-004` | Client gọi `/v1/**` theo URL tương đối vào origin web thay vì gateway | `apps/web` (API clients) | Critical | Playwright E2E (`EV-198` B2) | Đã đóng |
| `DEF-005` | Trang thanh toán không đọc `tierId`/`quantity` trên URL → sai tiền | `apps/web` (`checkout-view.tsx`) | High | Playwright E2E (`EV-198` B3) | Đã đóng |
| `DEF-006` | `vitest.config.ts` tính cả file `.test.*` vào tỷ lệ coverage mã nguồn | `apps/web` (Test config) | Medium | Code Review & Coverage Audit (`a8fb8c9`) | Đã đóng |
| `DEF-007` | Kiểm tra `max_per_identity` chỉ đếm đơn `PAID`, bỏ sót đơn `HELD` / `PAYMENT_PENDING` | `services/ticketing` | High | Review & Nghiệp vụ (`EV-130` BR-O4) | Đã đóng |
| `DEF-008` | Windows phân giải `localhost` ra IPv6 `::1` gây `ECONNREFUSED` khi chạy E2E | Môi trường Windows / Playwright | Low (Env) | Playwright E2E (`i18n.spec.ts`) | Đã xử lý |
| `DEF-009` | Cache `.next/types` cũ còn sót khi đổi nhánh Git làm hỏng `tsc --noEmit` | Môi trường Dev / Build cache | Low (Env) | `gates.sh` C4.1 | Đã xử lý |

---

## 3. Chi tiết từng lỗi

### DEF-001 — Nhánh 503 của `/api/readyz` bị optimizer xóa khi bundle production
| Trường | Chi tiết |
|---|---|
| Mức độ / Ưu tiên | **Critical (P0)** — ảnh hưởng zero-downtime rolling update trên Kubernetes |
| Điều kiện phát hiện | Toàn bộ 1086 unit test Vitest, lint, typecheck, `next build` đều xanh; kiểm tra bundle `.next/server/**` |
| Nguyên nhân gốc rễ | Cờ readiness ban đầu khai báo bằng biến `let` ở tầng module. Webpack đóng gói `instrumentation.ts` và `/api/readyz/route.ts` thành 2 bundle độc lập → biến `let` bị nhân bản thành 2 bản sao. Trong bundle `/api/readyz` không có lệnh ghi cờ, nên terser kết luận cờ luôn `true` và loại bỏ toàn bộ nhánh trả `503`. |
| Cách khắc phục | Lưu trạng thái readiness trên `globalThis["__eventflowWebReadiness__"]` dùng khóa chuỗi không bị minify. |
| Bằng chứng chống hồi quy | Gate `C4.5` trong `.github/scripts/gates.sh` grep marker `__eventflowWebReadiness__`, `not-ready`, `503`, `SIGTERM`, `SIGINT` trong `.next/server/**` (đã tiêm thử hồi quy để xác nhận gate fail với exit 1 khi mất marker). |

### DEF-002 — `process.once("SIGTERM")` làm tiến trình thoát exit 143 khi nhận SIGTERM thứ hai
| Trường | Chi tiết |
|---|---|
| Mức độ / Ưu tiên | **High (P1)** — cắt ngắn cửa sổ drain kết nối khi chạy dưới `--init` / tini |
| Điều kiện phát hiện | Chạy container `apps/web` với `--init`, gửi `docker kill -s SIGTERM` lần 1 rồi lần 2 ở `t = 2s` |
| Nguyên nhân gốc rễ | Dùng `process.once` gỡ listener ngay sau tín hiệu đầu tiên, khiến libuv trả hành vi xử lý tín hiệu về mặc định ở lần thứ hai. |
| Cách khắc phục | Chuyển sang `process.on` để giữ nguyên handler suốt thời gian drain 5s (`instrumentation.ts`). |
| Bằng chứng chống hồi quy | Kiểm thử container Linux: `/api/readyz` trả `503` dưới 0,5s, `/api/healthz` giữ `200`, tiến trình thoát `ExitCode 0` ở `t ≈ 5.1s` kể cả khi nhận `SIGTERM` thứ hai. |

### DEF-003 — Lệch khóa `sessionStorage` token phòng chờ (`EV-198` B1)
| Trường | Chi tiết |
|---|---|
| Mức độ / Ưu tiên | **Critical (P0)** — khách đã qua phòng chờ (`ADMITTED`) vẫn bị chặn không giữ được vé |
| Điều kiện phát hiện | Chạy luồng nối trang từ `WaitingRoom` sang `CheckoutView` trên build production (`buy-flow.spec.ts`) |
| Nguyên nhân gốc rễ | Hai màn hình tự đặt prefix khóa khác nhau (`ef:queue:token:` vs `evenflow_queue_token_`) nên `CheckoutView` đọc ra `null` và không gửi header `X-Queue-Token`. |
| Cách khắc phục | Chuẩn hóa đọc/ghi/xóa qua một module duy nhất `apps/web/src/lib/queue-token.ts` dùng chung khóa `ef:queue:token:{eventId}`. |
| Bằng chứng chống hồi quy | `lib/queue-token.test.ts` (16 tests) và E2E `TC-BF-04` (`buy-flow.spec.ts` kiểm header `X-Queue-Token == qt-e2e-7f3c2a91`). |

### DEF-004 — Request `/v1/**` gửi nhầm vào origin của web (`EV-198` B2)
| Trường | Chi tiết |
|---|---|
| Mức độ / Ưu tiên | **Critical (P0)** — request gọi nhầm tới Next.js server trả 404 trên production |
| Điều kiện phát hiện | Fixture `tests/e2e/fixtures/api-mock.ts` bắt request `/v1/**` gửi tới `BASE_URL` |
| Nguyên nhân gốc rễ | Client gọi đường dẫn tương đối thay vì ghép `NEXT_PUBLIC_API_BASE` qua `apiFetch`. |
| Cách khắc phục | Đưa toàn bộ API nghiệp vụ qua `apiFetch` (`apps/web/src/lib/api-client.ts`). |
| Bằng chứng chống hồi quy | Cơ chế anti-false-green trong `api-mock.ts` (`TC-BF-13`, `TC-BF-14`) fail ngay nếu có request `/v1/**` chạm `WEB_ORIGIN`. |

### DEF-005 — Trang thanh toán mất lựa chọn hạng vé & số lượng trên URL (`EV-198` B3)
| Trường | Chi tiết |
|---|---|
| Mức độ / Ưu tiên | **High (P1)** — hiển thị sai hạng vé và sai số tiền ở màn hình thanh toán |
| Điều kiện phát hiện | Chuyển từ màn hình giữ vé 2 vé All-Access sang trang `/checkout/{id}/payment` |
| Nguyên nhân gốc rễ | URL chuyển trang thiếu `tierId` và `quantity`, khiến Server Component trang thanh toán fallback về hạng vé đầu tiên × 1. |
| Cách khắc phục | Tạo helper `buildPaymentUrl` trong `checkout-view.tsx` đính kèm `orderId`, `holdId`, `tierId`, `quantity`. |
| Bằng chứng chống hồi quy | `checkout-view.test.tsx` và E2E `TC-BF-05` (`buy-flow.spec.ts` xác nhận đúng `"All-Access Executive Pass"`, `"2 vé"`, `"5.000.000 đ"`). |

### DEF-006 — Số coverage Vitest bị thổi phồng do bao gồm cả file test
| Trường | Chi tiết |
|---|---|
| Mức độ / Ưu tiên | **Medium (P2)** — sai lệch báo cáo chất lượng kiểm thử |
| Nguyên nhân gốc rễ | `coverage.include` quét `src/**/*.{ts,tsx}` nhưng `coverage.exclude` thiếu mẫu loại trừ `src/**/*.{test,spec}.{ts,tsx}`. |
| Cách khắc phục | Bổ sung `src/**/*.{test,spec}.{ts,tsx}` vào `coverage.exclude` trong `apps/web/vitest.config.ts` (commit `a8fb8c9`). |
| Bằng chứng chống hồi quy | `npm run test:coverage` phản ánh đúng coverage mã nguồn sản phẩm. |

### DEF-007 — Kiểm tra hạn mức `max_per_identity` bỏ sót đơn `HELD` / `PAYMENT_PENDING` (`EV-130`)
| Trường | Chi tiết |
|---|---|
| Mức độ / Ưu tiên | **High (P1)** — khách có thể lách giới hạn vé/người khi giữ nhiều đơn song song |
| Nguyên nhân gốc rễ | Truy vấn kiểm tra hạn mức trước đây chỉ cộng số lượng trên các đơn đã `PAID`. |
| Cách khắc phục | Kiểm tra tổng vé trên mọi trạng thái đang chiếm hạn mức (`HELD`, `PAYMENT_PENDING`, `PAID`, `ISSUED`, `REFUNDING`) bên trong transaction ghi đơn (`BR-O4`). |
| Bằng chứng chống hồi quy | Unit/concurrency tests trong `services/ticketing` và E2E `TC-PC-04` (`422 /problems/per-identity-limit`). |

### DEF-008 & DEF-009 — Lỗi cấu hình môi trường Windows & cache chuyển nhánh
- **`DEF-008` (Windows IPv6 `::1`):** Trên Windows, `http://localhost:3000` có thể phân giải sang `::1` trong khi `node server.js` bind `127.0.0.1`, làm 4 test `i18n.spec.ts` lỗi `ECONNREFUSED ::1:3000`. Khắc phục: luôn truyền `BASE_URL=http://127.0.0.1:3000`.
- **`DEF-009` (Stale `.next/types`):** Đổi giữa các nhánh Git khiến thư mục `apps/web/.next/types` còn giữ route type cũ, gây lỗi `tsc --noEmit` khi chạy `.github/scripts/gates.sh`. Khắc phục: xóa `apps/web/.next` trước khi chạy `gates.sh`.
