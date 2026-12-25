# EventFlow — Tài liệu Kiểm thử phần mềm

Thư mục này gom tài liệu kiểm thử để nộp cho môn **Kiểm thử phần mềm**. Dự án đồng thời là bài
Project 1, nên artifact kỹ thuật nằm ở `docs/workflow/<task>/`, còn đây là nơi tổng hợp lại theo
góc nhìn kiểm thử.

> **Định dạng tạm thời.** Chủ nhiệm đồ án sẽ đưa **mẫu (template)** của môn học sau. Mọi file ở
> đây đang để ở dạng đơn giản, dễ nắn lại — **chưa** dựng cấu trúc phức tạp để tránh phải làm lại
> từ đầu khi có mẫu. Khi có mẫu thì chuyển toàn bộ nội dung sang đúng mẫu đó.

---

## 1. Phạm vi hiện tại

Dự án hiện có kiểm thử phủ đồng bộ cả **Frontend (`apps/web`)**, **Backend Go (8 service + `libs/go`)** và **AI Worker Python (`services/ai-worker`)**. Một phần bộ test và tài liệu mở rộng được phát triển trên các nhánh chuyên biệt trước khi merge vào `develop` (`feature/EV-174-antibot-service`, `feature/EV-180-frontend-unit-tests`, `feature/EV-198-e2e-full-journeys`, `feature/EV-165-ai-worker-core-tests`).

| Tầng | Công cụ | Trạng thái |
|---|---|---|
| Unit + Component (frontend) | Vitest 2.1.8 + React Testing Library + jsdom | **Đang chạy**: baseline `develop` 1936 test / 108 file; bổ sung thêm unit test cho Auth, Device, Idempotency, Showcase, Unauthorized, Checkout & WaitingRoom edges trên `feature/EV-180-frontend-unit-tests` |
| E2E | Playwright (`tests/e2e`), backend **giả lập** bằng `page.route` | **Đang chạy mỗi PR** (`e2e-web.yml`): luồng mua vé đầy đủ + a11y + i18n + smoke (39/39, lặp 20 lần: 120/120, 0 flaky); mở rộng thêm `auth-flow.spec.ts`, `assistant-chat.spec.ts`, `buyer-edge-cases.spec.ts` trên `feature/EV-198-e2e-full-journeys`. Chạy trên compose thật **chưa đạt** (xem `docs/workflow/EV-198-e2e-playwright/spec.md` §1) |
| Unit (Go) | `go test -race` + `archlint` + `check-domain-coverage.sh >= 70%` | **Đang chạy** (`ci.yml` `test-go`): `libs/go`, `gateway`, `identity`, `event`, `waitingroom`, `ticketing`, `payment`, `notification`, cùng `services/antibot` (R1–R7, coverage domain/app 77.3%, `feature/EV-174-antibot-service`) |
| Unit + Eval (Python) | `pytest` + `ruff` + `app.eval.runner --strict` | **Đang chạy** (`ci.yml` `test-python`): `test_degradation.py`, `test_ops_api.py`, cổng đánh giá 200 câu `--strict`; bổ sung `test_budget.py`, `test_degradation_writer.py`, `test_admin_endpoints.py` trên `feature/EV-165-ai-worker-core-tests` |
| Integration | testcontainers | `make test-integration`, cần Docker |
| Cổng không oversell | `make test-oversell` (TestNoOversell ×200) | Có workflow riêng `oversell-gate.yml` |
| Quét lỗ hổng image | Trivy, chặn mức CRITICAL | `trivy.yml` |
| **Hiện vật build** | `gates.sh` check C4.3 + C4.5 (grep `.next/server/**`) | **Đang chạy** — xem §7.1 |
| **Container thật** | `docker build` + `docker kill -s SIGTERM` | **Đã chạy** — xem §7.2 |
| Kubernetes | `kubectl --dry-run=server`, probe qua kubelet | **Chưa chạy** — chưa bật Kubernetes trong Docker Desktop |

### Bộ tài liệu kiểm thử phục vụ môn học

| Tài liệu | Nội dung chính | Liên kết |
|---|---|---|
| Kế hoạch kiểm thử tổng thể | Phạm vi, tháp kiểm thử 6 tầng, kỹ thuật thiết kế, tiêu chí vào/ra, rủi ro | [`test-plan.md`](test-plan.md) |
| Hồ sơ lỗi thực tế | 9 lỗi product & environment tiêu biểu (Kèm nguyên nhân gốc rễ & cách phòng ngừa) | [`defect-log.md`](defect-log.md) |
| Ma trận Mua vé (15 ca) | Sự kiện → Phòng chờ → Giữ vé → Thanh toán → Vé QR (`EV-198`) | [`test-cases-buy-flow.md`](test-cases-buy-flow.md) |
| Ma trận Auth & RBAC (14 ca) | Đăng nhập, Đăng ký OTP/Telegram, Quên MK, Google OAuth, `RoleGuard` | [`test-cases-auth-rbac.md`](test-cases-auth-rbac.md) |
| Ma trận Organizer & Ops (14 ca) | Tạo sự kiện, Duyệt AI, Doanh số, War Room Ops, Admit Controller | [`test-cases-organizer-ops.md`](test-cases-organizer-ops.md) |
| Ma trận Trợ lý AI & Anti-Bot (16 ca) | Chat Drawer, Quota/Suy biến, Token Budget, Circuit Breaker, R1–R7 | [`test-cases-ai-antibot.md`](test-cases-ai-antibot.md) |
| Ma trận Kho vé, Thanh toán & Check-in (14 ca) | 0 Oversell ×200, Hold 422/Cancel, Queue edges, Webhook, Check-in QR | [`test-cases-payment-checkin.md`](test-cases-payment-checkin.md) |

## 2. Cách chạy

```bash
cd apps/web
npm run test            # chạy test, không áp ngưỡng coverage
npm run test:coverage   # chạy test + áp ngưỡng trong vitest.config.ts
npm run lint
npm run typecheck
npm run build
```

Ngưỡng coverage cấu hình tại `apps/web/vitest.config.ts`: lines / functions / statements **70%**,
branches **60%**.

> **Về số coverage.** `coverage.include` là `src/**/*.{ts,tsx}`; từ commit `a8fb8c9`,
> `coverage.exclude` có thêm `src/**/*.{test,spec}.{ts,tsx}`, nên file test **không còn** được tính như mã
> nguồn. Trước commit đó, file test (gần như luôn 100%) đẩy con số tổng lên giả tạo.

## 3. Thống kê hiện tại

Chạy ngày **2026-10-13** trên nhánh `feature/EV-188-a11y-i18n` (xếp trên EV-187 → EV-198, gốc `develop` @ `51c4729`).
**1936 test / 108 file**, 0 fail. Số đo bằng `npx vitest run --reporter=json`, không chép tay.
Mốc trước đó: 1086 test / 44 file (2026-10-05); 1345 test / 91 file trên `develop` @ `ad09bf3`
(đo ở `docs/workflow/EVF-1806-assistant-panel/baseline.md`).

| Nhóm | File | Số test |
|---|---|---|
| **Thư viện** | `lib/format.test.ts` | 94 |
|  | `lib/i18n/messages.test.ts` | 55 |
|  | `lib/ops-service.test.ts` | 53 |
|  | `lib/server-time.test.ts` | 39 |
|  | `lib/money.test.ts` | 24 |
|  | `lib/organizer-service.test.ts` | 22 |
|  | `lib/queue-status.test.ts` | 22 |
|  | `lib/readiness.test.ts` | 19 |
|  | `lib/sse.test.ts` | 17 |
|  | `lib/queue-token.test.ts` | 16 |
|  | `lib/assistant-client.test.ts` | 13 |
|  | `lib/hold-client.test.ts` | 12 |
|  | `lib/payment-client.test.ts` | 11 |
|  | `lib/theme.test.ts` | 11 |
|  | `lib/api-base.test.ts` | 7 |
|  | `lib/backoff.test.ts` | 7 |
|  | `lib/cn.test.ts` | 7 |
|  | `lib/jitter.test.ts` | 7 |
|  | `lib/queue-client.test.ts` | 6 |
|  | `lib/event-service.test.ts` | 5 |
| **Hook** | `hooks/use-server-countdown.test.tsx` | 48 |
|  | `hooks/use-ops-war-room.test.tsx` | 34 |
|  | `hooks/use-theme.test.tsx` | 13 |
|  | `hooks/use-hold-timer.test.tsx` | 12 |
|  | `hooks/use-queue-status.test.tsx` | 10 |
|  | `hooks/use-assistant.test.tsx` | 7 |
|  | `hooks/use-organizer-sales.test.tsx` | 6 |
|  | `hooks/use-payment-session.test.tsx` | 4 |
|  | `hooks/use-order-status.test.tsx` | 3 |
|  | `hooks/use-server-time-sync.test.tsx` | 3 |
|  | `hooks/use-auth.test.ts` | 2 |
| **Trợ lý AI** | `components/assistant/assistant-panel.test.tsx` | 180 |
|  | `components/assistant/chat-panel.test.tsx` | 8 |
|  | `components/assistant/faq-chips.test.tsx` | 4 |
|  | `components/assistant/streaming-message.test.tsx` | 4 |
| **Component miền** | `components/queue/queue-status-panel.test.tsx` | 112 |
|  | `components/checkout/order-summary.test.tsx` | 74 |
|  | `components/checkout/ticket-tier-card.test.tsx` | 52 |
|  | `components/event/event-card.test.tsx` | 41 |
|  | `components/event/event-action-panel.test.tsx` | 21 |
|  | `components/checkout/checkout-view.test.tsx` | 11 |
|  | `components/event/ticket-tier-list.test.tsx` | 8 |
|  | `components/checkout/order-result-view.test.tsx` | 7 |
|  | `components/queue/progress-ring.test.tsx` | 6 |
|  | `components/organizer/event-list.test.tsx` | 5 |
|  | `components/organizer/event-wizard.test.tsx` | 5 |
|  | `components/queue/waiting-room.test.tsx` | 5 |
|  | `components/checkout/payment-handoff-view.test.tsx` | 4 |
|  | `components/organizer/sales-dashboard.test.tsx` | 4 |
|  | `components/queue/admit-banner.test.tsx` | 4 |
|  | `components/queue/queue-position.test.tsx` | 4 |
|  | `components/organizer/moderation-status-card.test.tsx` | 3 |
|  | `components/event/lobby-notice.test.tsx` | 1 |
| **Component dùng chung** | `components/ui/server-expiry-countdown.test.tsx` | 43 |
|  | `components/ui/button.test.tsx` | 32 |
|  | `components/ui/input.test.tsx` | 23 |
|  | `components/ui/checkbox.test.tsx` | 20 |
|  | `components/ui/radio.test.tsx` | 18 |
|  | `components/ui/toast.test.tsx` | 18 |
|  | `components/ui/spinner.test.tsx` | 17 |
|  | `components/ui/field.test.tsx` | 16 |
|  | `components/ui/badge.test.tsx` | 15 |
|  | `components/ui/alert.test.tsx` | 14 |
|  | `components/ui/select.test.tsx` | 14 |
|  | `components/ui/card.test.tsx` | 11 |
| **Bố cục** | `components/layout/nav-config.test.ts` | 48 |
|  | `components/layout/workspace-shell.test.tsx` | 47 |
|  | `components/layout/public-header.test.tsx` | 43 |
|  | `components/layout/nav-link.test.tsx` | 37 |
|  | `components/layout/public-shell.test.tsx` | 14 |
|  | `components/layout/container.test.tsx` | 13 |
|  | `components/layout/skip-link.test.tsx` | 13 |
|  | `components/layout/public-footer.test.tsx` | 9 |
|  | `components/layout/focus-shell.test.tsx` | 4 |
| **Theme** | `components/theme/theme-script.test.tsx` | 13 |
|  | `components/theme/theme-toggle.test.tsx` | 10 |
| **Showcase** | `components/showcase/domain-gallery.test.tsx` | 8 |
| **War room Ops** | `components/ops/ops-war-room.test.tsx` | 74 |
| **Đa ngôn ngữ (i18n)** | `components/i18n/locale-provider.test.tsx` | 23 |
|  | `components/i18n/language-toggle.test.tsx` | 19 |
|  | `components/i18n/t.test.tsx` | 6 |
| **Route group** | `app/(ops)/layout.test.tsx` | 15 |
|  | `app/(organizer)/layout.test.tsx` | 14 |
|  | `app/(marketing)/layout.test.tsx` | 13 |
|  | `app/(checkout)/layout.test.tsx` | 11 |
|  | `app/(queue)/layout.test.tsx` | 11 |
|  | `app/auth/layout.test.tsx` | 2 |
| **Trang (page)** | `app/(marketing)/events/[slug]/page.test.tsx` | 7 |
|  | `app/(ops)/ops/events/[eventId]/page.test.tsx` | 7 |
|  | `app/(ops)/ops/events/page.test.tsx` | 5 |
|  | `app/(checkout)/checkout/[eventId]/page.test.tsx` | 4 |
|  | `app/(queue)/waiting/[eventId]/page.test.tsx` | 3 |
|  | `app/(checkout)/checkout/[eventId]/payment/page.test.tsx` | 2 |
|  | `app/(checkout)/checkout/[eventId]/result/page.test.tsx` | 2 |
|  | `app/(ops)/ops/events/[eventId]/not-found.test.tsx` | 2 |
|  | `app/(organizer)/organizer/events/[eventId]/review-status/page.test.tsx` | 2 |
|  | `app/(organizer)/organizer/events/[eventId]/sales/page.test.tsx` | 2 |
|  | `app/unauthorized/page.test.tsx` | 2 |
|  | `app/(marketing)/events/page.test.tsx` | 1 |
|  | `app/(marketing)/page.test.tsx` | 1 |
|  | `app/(organizer)/organizer/events/[eventId]/edit/page.test.tsx` | 1 |
|  | `app/(organizer)/organizer/events/new/page.test.tsx` | 1 |
|  | `app/(organizer)/organizer/events/page.test.tsx` | 1 |
|  | `app/(organizer)/organizer/page.test.tsx` | 1 |
| **API route** | `app/api/readyz/route.test.ts` | 19 |
|  | `app/api/healthz/route.test.ts` | 13 |
|  | `app/api/time/route.test.ts` | 1 |
| **Tắt êm (graceful shutdown)** | `instrumentation.test.ts` | 19 |

Tổng theo nhóm: thư viện 447, hook 142, trợ lý AI 196, component miền 367, component dùng chung 241, bố cục 228, theme 23, showcase 8, war room Ops 74, i18n 48, route group 66, trang (page) 44, API route 33, tắt êm (graceful shutdown) 19 — cộng lại đúng **1936**.

## 4. Quy trình sinh ra bộ test này

Theo `multi_agent_coding_workflow.pdf` của nhóm. Điểm quan trọng với môn kiểm thử:

**Người viết test KHÔNG phải người viết mã.** Mỗi task có một tác tử riêng viết test từ
acceptance criteria, **không được đọc mã hiện thực**. Nếu người viết mã cũng viết test thì test chỉ
mô tả lại mã, không phát hiện được sai lệch so với yêu cầu.

**Mỗi AC phải có ít nhất một test hoặc một bằng chứng chạy được**, ghi trong ma trận truy vết của
từng task.

**Không được sửa, xoá, skip test để cho qua.** Khi test đỏ, phải xác định test sai hay mã sai rồi
mới xử lý, và ghi lại kết luận. Trong `apps/web` hiện **không có** `.skip` / `.only` / `it.todo` nào.
`tests/e2e` cũng không còn: `test.skip` cuối cùng (`smoke.spec.ts:9`, kịch bản mua vé chờ viết) đã được
thay bằng `specs/buy-flow.spec.ts` ở EV-198. `e2e-web.yml` chặn mọi lời gọi `waitForTimeout(`,
`.skip(` / `.only(` / `.todo(` / `.fixme(` trong `tests/e2e` trước khi build; gate C4.2 vẫn chặn dòng
mới thêm như cũ.

## 5. Ma trận truy vết theo từng tính năng

| Tính năng | Ma trận truy vết | Đặc tả + AC |
|---|---|---|
| Design system, token, dark mode | `docs/workflow/EVF-1801/traceability.md` | `docs/workflow/EVF-1801/spec.md` |
| Route group + app shell | `docs/workflow/EVF-1801-route-groups/traceability.md` | `.../spec-plan.md` |
| Đồng hồ theo giờ server + panel hàng chờ | `docs/workflow/EVF-1803-queue-countdown/traceability.md` | `.../spec-plan.md` |
| Thẻ sự kiện, hạng vé, tóm tắt đơn | `docs/workflow/EVF-1802-event-cards/traceability.md` | `.../spec-plan.md` |
| Health endpoint + tắt êm + deploy k8s | `docs/workflow/deploy-k8s-web/traceability.md` | `.../spec.md`, `.../contracts.md` |
| Panel chat trợ lý trong phòng chờ (`ChatPanel`, EV-185) | `docs/workflow/EV-185/traceability.md` | `docs/workflow/EV-185/spec.md` |
| Panel trợ lý AI dạng thuần hiển thị (`AssistantPanel`) | `docs/workflow/EVF-1806-assistant-panel/traceability.md` | `.../spec-plan.md` |
| E2E luồng mua vé + sửa 3 lỗi nối trang (EV-198) | `docs/workflow/EV-198-e2e-playwright/traceability.md` | `.../spec.md`, `.../plan.md` |
| War room cho Ops (EV-187, dữ liệu mẫu) | `docs/workflow/EV-187-ops-war-room/traceability.md` | `.../spec.md`, `.../plan.md` |
| WCAG AA (quét axe) + i18n vi/en (EV-188) | `docs/workflow/EV-188-a11y-i18n/traceability.md` | `.../spec.md`, `.../plan.md` |

Riêng slice deploy còn có `docs/workflow/deploy-k8s-web/integration-report.md` (bằng chứng thô của
từng lần chạy, kể cả các lần **chưa** chạy được) và `runbook.md` (§6 liệt kê từng thứ chưa verify
được và vì sao). Hai file đó dùng được làm ví dụ về **báo cáo kiểm thử trung thực**: ghi cả phần
không đạt thay vì chỉ ghi phần xanh.

Mỗi task còn có `code-review.md` (hoặc mục tương đương trong `spec-plan.md`) ghi từng lỗi được
phát hiện kèm mức độ, vị trí `file:line` và cách xử lý — dùng được làm hồ sơ lỗi cho môn học.

## 6. Những gì KHÔNG kiểm được ở mức unit

Ghi lại để không ai tưởng là đã phủ:

| Hạng mục | Lý do | Cách kiểm thay thế |
|---|---|---|
| Ẩn/hiện theo breakpoint (menu mobile, sidebar) | jsdom không chạy CSS, không có viewport | Playwright với viewport thật |
| `prefers-reduced-motion` | `vitest.setup.ts` stub `matchMedia` luôn trả `matches: false` | Playwright `emulateMedia({ reducedMotion: "reduce" })` |
| Tỉ lệ tương phản màu, sticky, max-width | Thuộc tính CSS, jsdom không tính layout | Tính tay theo công thức WCAG (đã làm, lưu trong evidence của từng task) + kiểm bằng mắt |
| Tiết lưu `setInterval` ở tab background thật | Chỉ mô phỏng được bằng fake timer | Kiểm thủ công trên browser thật |
| `make test`, test Go/Python | Máy dev không có `make` và Go toolchain | CI (`ci.yml` chạy `test-go` / `test-python`) |
| Giao nhận **signal POSIX** (SIGTERM/SIGINT) | Windows không có signal POSIX: `child.kill('SIGTERM')` của Node thực chất gọi `TerminateProcess`, tiến trình chết ngay, không có handler nào chạy | Chạy container Linux rồi `docker kill -s SIGTERM` — **đã làm**, xem §7.2 |
| Hành vi của **mã sau khi bundle/minify** | Vitest không bundle: nó nạp đúng một module instance. Mọi lỗi chỉ xuất hiện khi webpack nhân bản module hoặc terser xoá nhánh đều **vô hình** với toàn bộ test unit | Grep marker trong `.next/server/**` — gate C4.5, xem §7.1 |
| Kubernetes: pod Ready, probe qua kubelet, HPA, Ingress, rolling update | Chưa bật Kubernetes trong Docker Desktop; Docker Desktop cũng không có metrics-server và ingress controller | `docs/workflow/deploy-k8s-web/runbook.md` §3–§5; phần chưa chạy liệt kê ở §6.2 của runbook đó |

## 7. Hai mức kiểm thử mà unit test không với tới

Phần này đáng ghi riêng cho môn học: đây là **hai lỗi thật** trong dự án mà toàn bộ bộ unit test —
1086 test, cộng lint, typecheck và `next build` — đều **không** phát hiện được, và cách bắt được chúng.

### 7.1 Lỗi chỉ tồn tại sau khi bundle: nhánh 503 bị xoá khỏi bản production

**Hiện tượng.** `/api/readyz` phải trả `503` khi ứng dụng đang tắt êm, để Kubernetes rút pod khỏi
danh sách nhận traffic. Cờ trạng thái lúc đầu là một `let` ở tầng module.

**Vì sao test không thấy.** Next đóng gói `instrumentation.ts` và **từng** route handler thành các
**bundle webpack riêng**, nên file giữ cờ bị nhân bản vào mỗi bundle — một `let` ở tầng module trở
thành **hai biến khác nhau**. Trong bundle của `/api/readyz` không có ai *ghi* cờ, nên terser chứng
minh được nó luôn `true` và **xoá hẳn nhánh 503** khỏi bản build. Trong bundle của
`instrumentation.ts` không có ai *đọc* cờ, nên `setReady(false)` thành dead code và cũng bị xoá.

Vitest **không** bundle — nó nạp đúng một module instance — nên cả 1086 test vẫn xanh, trong khi
production thì `/api/readyz` **luôn trả 200** và tính năng tắt êm không bao giờ quan sát được. Đây là
dương tính giả ở mức nguy hiểm nhất: test xanh, build xanh, tính năng không tồn tại.

**Cách bắt.** Gate `C4.5` trong `.github/scripts/gates.sh` grep chính file build ra:

| bundle | marker bắt buộc có | ý nghĩa nếu mất |
|---|---|---|
| `app/api/readyz/route.js` | `__eventflowWebReadiness__` | cờ không còn đọc từ `globalThis` ⇒ đã thành biến cục bộ của bundle |
| `app/api/readyz/route.js` | `not-ready`, `503` | nhánh 503 đã bị optimizer xoá |
| `instrumentation.js` | `__eventflowWebReadiness__` | `setReady(false)` đã bị xoá làm dead code |
| `instrumentation.js` | `SIGTERM`, `SIGINT` | không còn đăng ký handler ⇒ pod chết bằng exit 143/130 thay vì tắt êm |
| `app/api/healthz/route.js` | **không được có** `503` | logic readiness lọt vào liveness ⇒ k8s **restart** pod đang drain |

Hai bài học về **thiết kế chính cái check**:

- **Marker phải sống qua minify.** `__eventflowWebReadiness__` là một khoá **chuỗi** trên
  `globalThis`, và terser không đổi tên chuỗi. Ngược lại `grep -c setReady` **vô dụng** — tên hàm bị
  minify nên nó ra `0` ngay cả khi mã hoàn toàn đúng. Một check như vậy sẽ báo động giả rồi bị tắt đi.
- **Check chưa từng fail thì chưa phải bằng chứng.** Đã tiêm lại đúng hồi quy đó rồi chạy lại toàn bộ:
  lint, typecheck, **44 file / 1086 test**, `next build` đều xanh, bốn marker về `0`, và chỉ C4.5 fail
  với exit 1. Hoàn nguyên thì exit 0. Không có bước này thì C4.5 chỉ là một đoạn script *trông như*
  đang bảo vệ cái gì đó.

### 7.2 Lỗi chỉ xuất hiện dưới signal thật: tắt êm trên Windows là giả

**Hiện tượng.** Ban đầu AC "SIGTERM ⇒ readyz 503 ⇒ chờ 5s ⇒ exit 0" được kiểm bằng
`process.emit("SIGTERM")` ngay trong tiến trình.

**Vì sao chưa đủ.** `process.emit` chỉ gọi hàm handler, nó **không** đi qua đường giao nhận signal
của hệ điều hành. Và Windows **không có signal POSIX**: `child.kill('SIGTERM')` của Node thực chất
gọi `TerminateProcess`, tiến trình chết ngay, không handler nào chạy. Nên trên máy dev Windows thì
không có cách nào kiểm thật.

**Cách bắt.** Chạy container Linux rồi `docker kill -s SIGTERM`. Kết quả đo được:

| Quan sát | Kết quả |
|---|---|
| `/api/readyz` sau SIGTERM | 503 **dưới nửa giây** (77 ms lần đo đầu, ~316 ms khi P6 đo lại — xem `integration-report.md` §8) |
| `/api/healthz` suốt cửa sổ drain | **giữ 200** — liveness không được sập, nếu không kubelet sẽ restart pod giữa lúc drain |
| Thoát tiến trình | ExitCode **0** ở t=5129 ms |
| SIGTERM thứ hai ở t=2s, chạy dưới `--init` | **không** cắt ngắn drain |
| SIGINT | 503 trong ~1s, ExitCode 0 |

Ca cuối bảng là một lỗi riêng mà chỉ cách kiểm này mới lộ ra: `process.once` thay vì `process.on` làm
listener bị thao ngay sau lần gọi đầu, libuv trả signal về mặc định, nên **SIGTERM thứ hai** giết tiến
trình với exit 143 giữa cửa sổ drain. Lỗi này chỉ hiện khi node **không** phải PID 1 (`--init`, tini,
hay bất kỳ entrypoint wrapper) — tức một hồi quy ẩn, chỉ lộ khi đổi cách chạy container.

### 7.3 Kết luận dùng được cho báo cáo

Ba tầng, mỗi tầng thấy thứ tầng dưới không thấy:

| Tầng | Công cụ | Thấy được gì |
|---|---|---|
| Mã nguồn | Vitest (1936 test) | logic, hợp đồng hàm, hành vi component |
| Luồng người dùng qua nhiều trang | Playwright trên bản build production, backend giả lập (EV-198) | lỗi **nối giữa các trang**: khoá sessionStorage lệch, gọi sai origin, mất tham số URL — cả ba lọt qua unit test vì mỗi module đúng khi đứng riêng |
| Hiện vật build | `gates.sh` C4.3 + C4.5 | hệ quả của bundling/minify: nhánh bị xoá, module bị nhân bản, route bị prerender |
| Môi trường chạy | container + `docker kill -s`, `kubectl` | giao nhận signal, thứ tự tắt, probe qua kubelet |

Nguyên tắc chung lấy từ `multi_agent_coding_workflow.pdf`: **không tin báo cáo "đã xong", chỉ tin
bằng chứng kiểm chứng được độc lập** — và một check chống hồi quy thì bằng chứng của nó là **đã từng
fail đúng lúc cần fail**.

## 8. Việc còn phải làm cho môn kiểm thử

- [ ] Nhận **mẫu tài liệu** của môn học rồi chuyển nội dung từ các file trong `docs/kiem-thu/` sang đúng mẫu (nếu giảng viên phát mẫu riêng)
- [x] Viết test plan tổng (phạm vi, chiến lược, tiêu chí vào/ra, rủi ro): [`test-plan.md`](test-plan.md)
- [x] Tổng hợp hồ sơ lỗi thực tế (defect log): [`defect-log.md`](defect-log.md)
- [x] Bảng test case đầy đủ cho toàn bộ các phân hệ chính (tổng **73 test case** qua 5 bảng):
  - Luồng mua vé (15 ca): [`test-cases-buy-flow.md`](test-cases-buy-flow.md)
  - Xác thực & Phân quyền RBAC (14 ca): [`test-cases-auth-rbac.md`](test-cases-auth-rbac.md)
  - Ban tổ chức & War Room Ops (14 ca): [`test-cases-organizer-ops.md`](test-cases-organizer-ops.md)
  - Trợ lý AI & Chống Bot (16 ca): [`test-cases-ai-antibot.md`](test-cases-ai-antibot.md)
  - Kho vé, Thanh toán & Check-in (14 ca): [`test-cases-payment-checkin.md`](test-cases-payment-checkin.md)
- [x] Kịch bản E2E trong `tests/e2e` cho luồng mua vé, Auth/RBAC, Trợ lý AI và ca biên người mua (backend giả lập)
- [ ] Chạy cùng kịch bản E2E đó trên Docker Compose thật khi nối đủ gateway + payment + order backend
- [x] Test cho backend Go (`services/antibot`, `waitingroom`, `ticketing`, ...) và Python (`services/ai-worker`)
- [x] Sửa `coverage.exclude` (commit `a8fb8c9`); tổng hợp báo cáo coverage thật sau khi merge các nhánh test
- [ ] Bật Kubernetes trong Docker Desktop rồi chạy nốt phần cluster (`runbook.md` §3–§5): đây là
      **ô duy nhất còn “chưa chạy”** trong bảng ở §1
