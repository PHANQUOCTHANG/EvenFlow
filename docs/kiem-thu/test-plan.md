# Kế hoạch Kiểm thử Phần mềm (Master Test Plan) — EventFlow

| Mục | Nội dung |
|---|---|
| Dự án | **EventFlow** — Nền tảng phân phối & bán vé sự kiện chịu tải đột biến |
| Mã tài liệu | `TP-EV-MASTER-01` |
| Phiên bản | `1.0` (Cập nhật đồng bộ kiến trúc Go + Next.js 15 + Python AI Worker) |
| Ngày lập | 2026-12-15 |
| Tài liệu tham chiếu | `docs/01-nghiep-vu.md`, `docs/kiem-thu/README.md`, `AGENTS.md`, `.github/workflows/ci.yml`, `.github/workflows/e2e-web.yml` |

> **Lưu ý về định dạng.** Tài liệu tuân theo cấu trúc chuẩn **IEEE 829** gọn nhẹ (dễ chuyển sang template riêng của giảng viên môn Kiểm thử phần mềm khi có mẫu chính thức). Mọi số liệu, cổng kiểm thử và kịch bản đều bám sát cấu hình CI và mã nguồn thực tế của dự án.

---

## 1. Mục tiêu và Phạm vi Kiểm thử

### 1.1 Mục tiêu
1. Bảo vệ các **bất biến nghiệp vụ cốt lõi** (Zero Oversell `BR-O1`, công bằng phòng chờ `BR-Q1..Q7`, idempotency `BR-O5`, kiểm soát ngân sách & an toàn AI `BR-A1..A7`, phòng thủ bot minh bạch `BR-B1..B2`).
2. Ngăn ngừa hồi quy ở cả **4 tầng** (mã nguồn đơn lẻ, luồng nhiều trang E2E, hiện vật build sau minify/bundle, hành vi tiến trình thật trong container Linux).
3. Xây dựng bộ bằng chứng kiểm thử đầy đủ (Test Plan, Defect Log, ma trận Test Case cho toàn bộ phân hệ) phục vụ đánh giá môn **Kiểm thử phần mềm**.

### 1.2 Trong phạm vi (In-Scope)
- **Frontend (`apps/web`, Next.js 15 / React / TypeScript):**
  - Unit & Component test bằng Vitest + React Testing Library + jsdom (thư viện `lib/*`, hooks, component Auth/Queue/Checkout/Assistant/Organizer/Ops/UI, i18n `vi`/`en`, theme, route layouts & pages, API routes `/api/healthz`, `/api/readyz`, `/api/time`, graceful shutdown `instrumentation.ts`).
  - E2E Playwright (`tests/e2e`) trên bản build production (`output: "standalone"`): luồng mua vé đầy đủ (`buy-flow.spec.ts`), xác thực & phân quyền (`auth-flow.spec.ts`), trợ lý AI phòng chờ (`assistant-chat.spec.ts`), ca biên người mua (`buyer-edge-cases.spec.ts`), kiểm tra khả năng truy cập WCAG 2.1 AA (`a11y.spec.ts`), đa ngôn ngữ (`i18n.spec.ts`), smoke & responsive UI/UX.
  - Build artifact gates (`.github/scripts/gates.sh` C4.1–C4.5) và container POSIX signal (`SIGTERM` / `SIGINT` drain).
- **Backend Go (`libs/go` & 8 microservices):**
  - `gateway`, `identity`, `event`, `waitingroom`, `ticketing`, `payment`, `antibot`, `notification`: `go vet`, `go test -race`, `archlint` (Clean Architecture dependency rules), coverage `domain`/`app` tối thiểu **70%**, test tái hiện lỗi `bugrepro`, và cổng đồng thời `TestNoOversell ×200`.
- **AI Worker Python (`services/ai-worker`, FastAPI + Gemini + RabbitMQ + Redis):**
  - `ruff check .` (PEP8 / lint, `line-length = 100`, Python 3.12).
  - `pytest -q`: logic suy biến 4 nấc (`degradation.py`), `SignalWriter` & `GeminiCircuitTracker`, quản lý ngân sách token `EventTokenBudget`, API Ops `/v1/ops/ai/mode`, API Admin/Health (`/healthz`, `/readyz`, `/metrics`, `/admin/mode/*`, `/admin/budget/*`).
  - Prompt Eval Gate (`python -m app.eval.runner --strict`): kiểm thử an toàn 200 câu hỏi (prompt injection, từ chối ngoài phạm vi, chống bịa số).
- **Hạ tầng & Bảo mật (CI Validation):**
  - `docker compose config`, `kubeconform -strict`, `promtool check/test rules`, `actionlint`, quét lỗ hổng image Trivy.

### 1.3 Ngoài phạm vi (Out-of-Scope / Ghi nhận trung thực chưa kiểm)
- Chạy E2E Playwright trực tiếp trên Docker Compose đầy đủ tất cả service thật (hiện E2E web dùng backend giả lập theo đúng hợp đồng HTTP tại `tests/e2e/fixtures/api-mock.ts`).
- Kiểm thử vận hành trên cụm Kubernetes sống (`kubectl apply`, HPA, Ingress thực tế) do chưa bật Kubernetes trên Docker Desktop ở môi trường dev.
- Kiểm thử tương thích đa trình duyệt ngoài Chromium Desktop/Mobile viewport.

---

## 2. Chiến lược & Kỹ thuật Kiểm thử

### 2.1 Tháp kiểm thử 6 tầng

| Tầng | Mục tiêu phát hiện lỗi | Công cụ / Cổng | Workflow CI bảo vệ |
|---|---|---|---|
| **1. Tĩnh & Kiến trúc** | Lỗi cú pháp, type, import vi phạm Clean Architecture, rule CI | `npm run lint`, `npm run typecheck`, `go vet`, `golangci-lint`, `archlint`, `ruff check`, `actionlint` | `ci.yml` (`lint-go`, `lint-web`, `lint-python`, `lint-ci`) |
| **2. Unit & Component** | Logic hàm, hook, state UI, rule domain & application | Vitest + Testing Library, `go test -race`, `pytest` | `ci.yml` (`test-go`, `test-web`, `test-python`) |
| **3. Hợp đồng API & Mock Guard** | Request gửi nhầm origin, thiếu header `Idempotency-Key`/`X-Queue-Token`, sai schema | `api-mock.ts` anti-false-green, `test_ops_api.py` | `e2e-web.yml`, `ci.yml` |
| **4. Tích hợp, Đồng thời & AI Eval** | Race condition oversell, Redis/RabbitMQ integration, prompt injection | `TestNoOversell ×200`, `testcontainers`, `app.eval.runner --strict` | `oversell-gate.yml`, `integration.yml`, `ci.yml` |
| **5. E2E & Accessibility** | Lỗi nối giữa các trang (storage key, URL query), flow auth/RBAC, WCAG AA | Playwright (`tests/e2e`), `@axe-core/playwright` | `e2e-web.yml` |
| **6. Hiện vật Build & Container** | Dead-code elimination khi bundle/minify, giao nhận POSIX `SIGTERM` | `gates.sh` C4.1–C4.5, Docker + `docker kill -s SIGTERM` | `ci.yml` (`gates-web`), `runbook.md` |

### 2.2 Kỹ thuật thiết kế test case
1. **Phân vùng tương đương (Equivalence Partitioning):** Phân chia phản hồi API (`200/201/204` vs `401` chưa đăng nhập / hết hạn vs `403` sai quyền/chưa admit vs `409` hết vé/idempotency đang xử lý vs `422` vượt hạn mức vs `429` rate limit); phân loại câu hỏi Trợ lý AI (FAQ chip 0 token / câu hỏi ngoài phạm vi / câu hỏi mở hợp lệ).
2. **Phân tích giá trị biên (Boundary Value Analysis):**
   - Ngân sách token AI: `79.9%` (`NORMAL`), `80.0%` (`WARNING_80` kích alert đúng 1 lần), `99.9%`, `100.0%` (`EXHAUSTED_100`), giá trị âm / `0` / overflow.
   - Suy biến độ trễ hàng đợi: `< 30s`, `>= 30s` (`SAVING`), `>= 120s` (`FAQ_ONLY`), circuit breaker `failure_threshold - 1` vs `failure_threshold`.
   - Anti-Bot score: `< 0.30` (Allow), `0.30..0.60` (Challenge), `0.60..0.85` (SlowLane), `> 0.85` (Block); ngưỡng thao tác `R2 < 120ms`.
   - Thời gian mở bán sự kiện `sale_start_at >= now + 30m` (`BR-E2`).
3. **Kiểm thử chuyển trạng thái (State Transition Testing):**
   - Phòng chờ: `LOBBY → QUEUED → ADMITTED → EXPIRED / COMPLETED`, và `SOLD_OUT`, `DROPPED`, `RECONNECTING`.
   - Giữ vé: `idle → creating → active → cancelling → idle` (hoặc `expired` / `ambiguous`).
   - Đơn hàng: `HELD → PAYMENT_PENDING → PAID → ISSUED → CHECKED_IN` / `CANCELLED` / `EXPIRED` / `REFUNDING`.
4. **Kiểm thử tải đồng thời & lặp ổn định (Concurrency & Anti-Flake):**
   - `go test -race` và `TestNoOversell ×200`.
   - Playwright `retries: 0`, cấm tuyệt đối `waitForTimeout(`, `.skip(`, `.only(`, `.todo(`, `.fixme(`, hỗ trợ chạy `--repeat-each=20`.

---

## 3. Tiêu chí Vào / Ra / Tạm dừng (Entry, Exit, Suspension Criteria)

### 3.1 Tiêu chí bắt đầu (Entry Criteria)
- Mã nguồn biên dịch sạch (`next build`, `go build ./...`, `python -c "import app.main"`).
- Phụ thuộc được khóa phiên bản (`package-lock.json`, `go.sum`, `services/ai-worker/uv.lock`).
- Đặc tả nghiệp vụ và Acceptance Criteria (`AC`) được chốt trước khi viết test.

### 3.2 Tiêu chí hoàn thành (Exit Criteria)
| Cổng / Chỉ số | Ngưỡng bắt buộc |
|---|---|
| Test failure | **0** test thất bại trên tất cả các tầng |
| Test hygiene | **0** `.skip`, `.only`, `.todo`, `.fixme`, `waitForTimeout` mới thêm |
| Frontend Vitest Coverage (`apps/web`) | Lines / Functions / Statements **≥ 70%**, Branches **≥ 60%** (loại trừ file `.test.*`) |
| Go Domain/App Coverage | **≥ 70%** cho toàn bộ module Go (`check-domain-coverage.sh`) |
| Go Architecture Lint | `archlint` exit 0 |
| Web Build Gate (`gates.sh`) | C4.1–C4.5 đạt 100% (marker `__eventflowWebReadiness__`, nhánh 503 còn trong bundle) |
| AI Worker Prompt Eval Gate | `app.eval.runner --strict` đạt **200/200** |
| Container Image Security | Trivy **0** CVE mức CRITICAL |

### 3.3 Tiêu chí tạm dừng & tiếp tục (Suspension & Resumption)
- **Tạm dừng:** Cổng E2E hoặc unit test phát hiện vi phạm bất biến `P0` (oversell, sai tiền đơn hàng, lọt nhánh `503` khỏi `/api/readyz`, hoặc bypass `RoleGuard`), hoặc môi trường phụ thuộc bị sập dẫn đến dương tính/âm tính giả hàng loạt.
- **Tiếp tục:** Lỗi được ghi nhận vào `defect-log.md`, vá cùng với test chống hồi quy đi kèm (đã chứng minh test/gate đó từng **fail** trước khi vá), và toàn bộ suite liên quan chạy xanh trở lại.

---

## 4. Môi trường & Dữ liệu Kiểm thử

| Thành phần | Phiên bản / Cấu hình chuẩn | Lưu ý môi trường |
|---|---|---|
| Node.js / npm | Node `22` (khớp `web.Dockerfile`) | Build production với `NEXT_PUBLIC_API_BASE=http://localhost:8080` |
| Go Toolchain | Go `1.26` (`go.work`) | Chạy race detector trên Linux hoặc container `golang:1.26` |
| Python & uv | Python `>= 3.12`, `uv 0.9.30` | Dùng được trực tiếp trên máy hoặc qua `ghcr.io/astral-sh/uv:0.9.30-python3.12-bookworm-slim` |
| Playwright | Chromium headless (`tests/e2e`) | Trên Windows dùng `BASE_URL=http://127.0.0.1:3000` (tránh `localhost` phân giải ra IPv6 `::1`) |
| Cache `.next` | Xóa `apps/web/.next` khi đổi nhánh | Tránh `tsc --noEmit` đọc nhầm `.next/types` của nhánh cũ |

---

## 5. Bộ tài liệu & Ma trận Test Case liên kết

| Tài liệu | Phạm vi | Đường dẫn |
|---|---|---|
| Tổng quan & Hướng dẫn | Hiện trạng kiểm thử, số liệu gốc, bài học thực tế | [`README.md`](README.md) |
| Master Test Plan | Chiến lược, tiêu chí vào/ra, môi trường, rủi ro | [`test-plan.md`](test-plan.md) |
| Hồ sơ lỗi (Defect Log) | Tổng hợp 9 lỗi/sự cố thực tế đã bắt & xử lý | [`defect-log.md`](defect-log.md) |
| Luồng mua vé (15 ca) | Sự kiện → Phòng chờ → Giữ vé → Thanh toán → Vé QR | [`test-cases-buy-flow.md`](test-cases-buy-flow.md) |
| Xác thực & Phân quyền (14 ca) | Đăng nhập, Đăng ký OTP/Telegram, Quên MK, Google, RBAC | [`test-cases-auth-rbac.md`](test-cases-auth-rbac.md) |
| Ban tổ chức & Ops (14 ca) | Event Wizard, Moderation, Sales, War Room, Admit Controller | [`test-cases-organizer-ops.md`](test-cases-organizer-ops.md) |
| Trợ lý AI & Anti-Bot (16 ca) | Chat Drawer, Quota, Suy biến, Budget, Circuit Breaker, R1–R7 | [`test-cases-ai-antibot.md`](test-cases-ai-antibot.md) |
| Kho vé, Thanh toán & Check-in (14 ca) | 0 Oversell, Hold 422/Cancel, Queue edge, Webhook, QR Check-in | [`test-cases-payment-checkin.md`](test-cases-payment-checkin.md) |

---

## 6. Quản trị Rủi ro Kiểm thử

| Rủi ro | Mức độ | Biện pháp kiểm soát |
|---|---|---|
| E2E "xanh giả" khi backend thay đổi hoặc request gọi nhầm web origin | Cao | `api-mock.ts` bắt buộc mọi request tới `E2E_API_BASE` phải có handler, cấm `/v1/**` đi tới `WEB_ORIGIN`, kiểm tra `pageerror` & CORS ở teardown |
| Unit test xanh nhưng production build bị optimizer xóa nhánh quan trọng | Cao | Gate `gates.sh` C4.3 & C4.5 grep trực tiếp marker trong `.next/server/**` |
| Kiểm thử signal POSIX trên Windows không phản ánh tiến trình Linux thật | TB | Dùng container Linux + `docker kill -s SIGTERM` / `SIGINT` kiểm ExitCode và thời gian 503 |
| E2E flaky do bất đồng bộ / jitter / sleep cứng | Cao | Cố định jitter bằng `installDeterministicJitter`, dùng `createGate()`, CI cấm tuyệt đối `waitForTimeout` |
| Dữ liệu nhánh feature phân tách chưa merge đồng thời về `develop` | Thấp | Ghi rõ tên nhánh nguồn trong từng bảng ma trận test case; hợp nhất qua PR chuẩn vào `develop` |
