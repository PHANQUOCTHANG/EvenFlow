# EventFlow — Kế hoạch hoàn thiện dự án

Cập nhật: 2026-10-19. Căn cứ: mã nguồn `origin/develop` tại `f2154d8` (sau PR #72, EV-133).
Tài liệu này thay phần "Trạng thái" của [09-ke-hoach-hoan-thien-backend.md](09-ke-hoach-hoan-thien-backend.md) (đã lỗi thời) và phủ cả frontend lẫn vận hành.
Mô tả gốc của từng issue nằm ở [04-jira-backlog.md](04-jira-backlog.md); mọi mã dưới đây là key Jira thật `EV-n`.

## 1. Hiện trạng

| Epic | Tổng | Xong | Dở dang | Chưa làm |
|---|---:|---:|---:|---:|
| E1 Nền móng | 8 | 4 | 3 | 1 |
| E2 Định danh & bảo mật | 6 | 1 | 2 | 3 |
| E3 Sự kiện & kiểm duyệt | 7 | 4 | 2 | 1 |
| E4 Ticketing | 11 | 9 | 2 | 0 |
| E5 Phòng chờ | 12 | 8 | 3 | 1 |
| E6 Thanh toán | 6 | 4 | 0 | 2 |
| E7 AI | 15 | 4 | 7 | 4 |
| E8 Anti-bot | 6 | 0 | 0 | 6 |
| E9 Frontend | 9 | 4 | 5 | 0 |
| E10 Vận hành | 9 | 0 | 4 | 5 |
| **Tổng** | **89** | **38** | **28** | **23** |

Đã xong: EV-101, 102, 106, 107, 110, 117, 119, 120, 121, 125–127, 129–134, 138–144, 148, 150–153, 157, 159, 166, 171, 180, 182–184.

### Lỗ hổng không nằm gọn trong issue nào

Ba việc này chặn luồng mua vé thật, nên được tạo issue mới (đề xuất mã `EV-NEW-n`, đổi sang key thật khi tạo trên Jira):

| Mã đề xuất | Việc | Vì sao gấp |
|---|---|---|
| EV-NEW-1 | **Gateway thật**: định tuyến tới các service, xác thực JWT, gắn `X-Identity-Id` từ token, rate limit, chặn `/internal/*` từ ngoài | `services/gateway` mới chỉ có `/healthz`. Waitingroom đang tin header `X-Identity-Id` do client gửi; API event (kể cả duyệt/kiểm duyệt và `PATCH /internal/v1/events/{id}/ai-verdict`) không có auth |
| EV-NEW-2 | **API đơn hàng của ticketing**: `GET /v1/orders/{id}`, `DELETE /v1/holds/{id}` (khách tự huỷ hold), `GET /v1/events/{id}/availability` | Web (EV-184) đã gọi `GET /orders/{id}` nhưng backend không có route nào phục vụ |
| EV-NEW-3 | **Chốt PR #55** (`libs/go/outbox`: lease, đếm lần thử, cách ly bản ghi lỗi, metric lag) — duyệt migration thêm cột `attempts` rồi merge, hoặc đóng PR | Relay hiện tại không giới hạn retry: một bản ghi lỗi sẽ được thử lại mãi |

## 2. Khối lượng còn lại

| Nhóm | SP |
|---|---:|
| 23 issue chưa làm (SP gốc) | 103 |
| 28 issue dở dang (ước lượng phần còn thiếu) | 75 |
| 3 việc mới ở trên | 15 |
| **Tổng** | **~193** |

Với vận tốc giả định ~70 SP/sprint (đội 4–5 người, sprint 2 tuần) cần **3 sprint làm việc + 1 sprint ổn định**, tức khoảng 8 tuần: **19/10 → 11/12/2026**.

## 3. Thứ tự và lý do

```
Sprint A: an toàn + khép kín luồng mua   ──┬──> Sprint B: anti-bot + AI lõi ──┐
                                           └──> Sprint C: vận hành + chịu tải ─┴──> Sprint D: ổn định + P2
```

1. **Sprint A trước hết**: chưa có gateway và JWT thì mọi tính năng chống gian lận (1 người 1 chỗ, anti-bot, giới hạn mua) đều vượt rào được bằng cách sửa header. E2E với stack thật cũng chưa chạy được.
2. **Sprint B** cần identity/device từ Sprint A (anti-bot dựa trên fingerprint, Turnstile gắn vào bước join).
3. **Sprint C** đo tải trên hệ đã hoàn chỉnh. Chạy load test sớm hơn sẽ đo sai, vì gateway và anti-bot nằm trên đường request.
4. **Sprint D** dành ~25 SP vùng đệm để sửa lỗi phát hiện từ load test và chaos drill, cộng các mục P2.

Các làn có thể chạy song song trong mỗi sprint: **Go backend**, **Python AI**, **Web**, **Ops/K8s**.

## 4. Chi tiết từng sprint

Cột "Hiện trạng" chỉ ghi khi issue đang dở dang; còn lại là chưa làm.

### Sprint A — An toàn và khép kín luồng mua vé · 19/10 → 30/10 · ~59 SP

**Định nghĩa hoàn thành:** E2E Playwright luồng mua vé chạy xanh trên stack compose thật (không `page.route` mock); không còn endpoint nào tin header identity do client gửi.

| Key | Làn | Việc cần làm | SP | Hiện trạng / phụ thuộc |
|---|---|---|---:|---|
| EV-NEW-1 | Go | Gateway: định tuyến, xác thực JWT, rate limit, chặn `/internal/*` | 8 | Phụ thuộc EV-112 |
| EV-112 | Go | Access token 15 phút + refresh token xoay vòng, lưu hash, thu hồi được, phát hiện tái sử dụng | 5 | Hiện chỉ có access token sống 24 giờ |
| EV-114 | Go | Gắn `RequirePermission` vào route event (duyệt/kiểm duyệt = Moderator, tạo/sửa = Organizer chủ sự kiện), lấy `organizer_id` từ token thay vì body; viết test theo ma trận quyền | 3 | Middleware đã có nhưng chưa gắn route nào |
| EV-111 | Go | Ghi `otp_verified_at` khi verify; waitingroom từ chối join nếu chưa verify (BR-Q3) | 3 | Có OTP email/Telegram, chưa có SMS (SMS để Sprint D nếu cần) |
| EV-113 | Go | API đăng ký fingerprint thiết bị, liên kết identity ↔ device vào bảng `devices` | 3 | Mới có bảng |
| EV-137 | Go | Queue token ký HMAC, chứa identity + device + event + exp; verify ở status/stream và ở ticketing | 3 | Token hiện là chuỗi hex ngẫu nhiên. Phụ thuộc EV-113 |
| EV-115 | Go | Mã hoá cột `phone_enc` (AES-GCM, khoá từ env), bộ lọc PII cho slog; bỏ log DB URL kèm mật khẩu ở identity | 3 | — |
| EV-NEW-2 | Go | API đơn hàng: lấy đơn, huỷ hold, xem tồn kho | 5 | — |
| EV-128 | Go | Áp Idempotency-Key cho các POST/PUT của event-service | 2 | Đã có ở holds, payments, issue-tickets |
| EV-NEW-3 | Go | Duyệt migration và merge (hoặc đóng) PR #55 | 2 | — |
| EV-104 | Ops | Thêm Dockerfile và service compose cho gateway, identity, event, payment, notification, antibot; mọi request web đi qua gateway | 3 | Compose mới có waitingroom, ticketing, ai-worker, web |
| EV-105 | Go | Gộp `services/identity/migrations` (golang-migrate) vào `migrations/` goose, xoá schema trùng `users` | 2 | Hai schema xung đột |
| EV-103 | Go | Dùng `otelx` ở identity, event, gateway; chứng minh một trace xuyên ≥ 3 service trong Jaeger | 2 | Thư viện xong, mới 3 service dùng |
| EV-118 | Go | Scheduler chuyển SCHEDULED → ON_SALE đúng T0 (có khoá chống chạy trùng) | 2 | Hiện phải gọi `POST /publish` bằng tay |
| EV-145 | Go | `POST /queue/heartbeat`; giữ rank 5 phút khi mất kết nối rồi mới loại | 3 | — |
| EV-146 | Go | Gọi `MarkSoldOut` khi tồn kho về 0 (từ reconciler hoặc sự kiện hold); trả `SOLD_OUT` ở status/SSE; web hiện màn hết vé | 3 | Hàm có sẵn nhưng không ai gọi. Waitlist để Sprint D |
| EV-122 + EV-181 | Web | Trang sự kiện lấy dữ liệu từ Event API (`/events/slug/{slug}`) thay `MOCK_EVENTS`; cấu hình cache-control cho CDN | 5 | ISR và đồng hồ đếm ngược đã xong |
| EV-198 | Web | Cho `e2e-nightly.yml` chạy xanh trên compose thật | 2 | Phụ thuộc EV-104, EV-NEW-1, EV-NEW-2 |

### Sprint B — Anti-bot và hoàn thiện AI lõi · 02/11 → 13/11 · ~60 SP

**Định nghĩa hoàn thành:** script bot mẫu bị chặn ≥ 95%, false positive < 1%, rule engine p99 < 5 ms; 0/50 payload injection lọt; ai-worker tự chuyển nấc suy biến khi lag tăng.

| Key | Làn | Việc cần làm | SP | Hiện trạng / phụ thuộc |
|---|---|---|---:|---|
| EV-173 | Web | Thu thập tín hiệu (nhịp gõ, chuột/chạm, fingerprint) và gửi kèm join/hold | 5 | — |
| EV-174 | Go | Service antibot: rule engine R1–R7 gọi in-path từ gateway, có benchmark p99 < 5 ms | 8 | Service mới chỉ có `/healthz` |
| EV-175 | Go | Chấm điểm rủi ro → 4 tầng: qua / thử thách / làn chậm / chặn | 5 | Phụ thuộc EV-174 |
| EV-176 | Web+Go | Turnstile ở bước join và ở tầng thử thách; verify phía server | 3 | Phụ thuộc EV-175 |
| EV-177 | Go+Web | Ghi `bot_decisions` kèm danh sách rule đã kích hoạt; UI khiếu nại/gỡ chặn cho Ops | 5 | Mới có bảng |
| EV-164 | AI | Thay giá trị hard-code trong `_signals_now()` (`services/ai-worker/app/main.py`) bằng lag thật của `ai.chat.q` và tỉ lệ ngân sách; viết test chuyển nấc | 2 | **Rủi ro BR-A1**: hiện không bao giờ tự suy biến |
| EV-165 | AI | Đếm token theo sự kiện trong Redis; cảnh báo ở 80%, khoá (FAQ_ONLY) ở 100% | 3 | Phụ thuộc EV-164 |
| EV-158 | AI | Test limiter Lua (bucket RPM/TPM, đặt chỗ token rồi hoàn phần thừa, đồng thời) | 2 | Code chạy được, chưa có test |
| EV-160 | AI | Mở rộng FAQ lên ~50 mẫu, kèm test phân loại intent | 3 | Mới 8 intent |
| EV-161 | AI | Chuyển cache ngữ nghĩa sang Redis vector search (KNN) thay quét HGETALL; test ngưỡng 0.93 và phạm vi theo sự kiện | 3 | — |
| EV-162 | AI | Test singleflight gộp câu hỏi trùng | 1 | — |
| EV-163 | AI | Kiểm tra đầu ra: mọi con số trong câu trả lời phải khớp kết quả tool, không khớp thì từ chối | 3 | — |
| EV-169 | AI | Lọc đầu ra (lộ prompt, link lạ, PII); bộ 50 payload injection chạy trong CI | 3 | Đã bọc đầu vào |
| EV-185 | Web | Nối panel chat vào API thật EV-171: `202 + job_id`, SSE thật, quota từ server | 3 | Đang giả lập streaming bằng setTimeout |
| EV-135 | Go | Endpoint check-in ISSUED → CHECKED_IN đúng một lần (update có điều kiện + idempotent); test quét 2 lần song song | 3 | Mới kiểm QR |
| EV-155 | Go | notification-svc consume `ticket.issued` và gửi email kèm QR (SMTP; SMS qua adapter) | 3 | Service mới chỉ có `/healthz` |
| EV-154 | Go | Huỷ sự kiện → phát sự kiện → payment gọi `Refund` của từng cổng → đơn REFUNDING → REFUNDED, idempotent | 5 | Mới có trạng thái trong DB |

### Sprint C — Vận hành và chịu tải · 16/11 → 27/11 · ~48 SP

**Định nghĩa hoàn thành:** k6 100k VU join trong 5s đạt p99 < 300 ms; admit_rate tự giảm ≤ 10s khi checkout chậm; chaos drill không oversell, không mất đơn; runbook đã diễn tập một lần.

| Key | Làn | Việc cần làm | SP | Hiện trạng / phụ thuộc |
|---|---|---|---:|---|
| EV-190 | Ops | Manifest K8s cho mọi service, controller, worker: probe, resource, PDB, anti-affinity/topologySpread | 5 | Mới có cho web |
| EV-191 | Ops | prometheus-adapter + HPA theo `rps` và `queue_depth` | 5 | Phụ thuộc EV-190 |
| EV-192 | Ops | CronJob pre-warm scale lên mức đỉnh lúc T0 − 30 phút, đọc lịch từ event-service | 5 | Phụ thuộc EV-191, EV-118 |
| EV-193 | Go | Load shedding theo lớp ưu tiên (checkout > status > assistant) và circuit breaker trong `httpx` client | 5 | — |
| EV-194 | Ops | Chạy `tests/load/opening-spike.js` trên cụm, lưu kết quả vào `docs/workflow/EV-194/` | 3 | Script đã có, chưa từng chạy |
| EV-195 | Ops | Dashboard Grafana (provisioning JSON) cho 9 metric nghiệp vụ, đối chiếu với alert sẵn có | 3 | Đã có 10 alert rule |
| EV-196 | Ops | Chaos drill: giết Redis primary, Gemini 429 100%, failover Postgres; viết báo cáo | 5 | Phụ thuộc EV-194 |
| EV-197 | Ops | Runbook trực sự kiện + checklist đóng băng deploy, diễn tập cùng EV-196 | 3 | — |
| EV-147 | Go+Web | Ops API (qua gateway, quyền Ops): xem/ghi đè admit_rate, tạm dừng khẩn cấp; nối nút trên war room | 3 | Controller đã đọc override từ Redis |
| EV-187 | Web | War room lấy số liệu thật từ Prometheus/Ops API, bỏ banner "Dữ liệu mẫu" | 3 | Phụ thuộc EV-147 |
| EV-186 | Web | Console Organizer gọi Event API thật; doanh số realtime qua SSE/polling từ ticketing | 3 | Đang dùng store mock |
| EV-188 | Web | Dịch nốt các màn mua vé, phòng chờ, checkout, trợ lý sang vi/en | 2 | Mới dịch phần khung trang |
| EV-108 | Go | Template service hexagonal + `make new-service NAME=...` | 3 | P1, có thể dời sang D |

### Sprint D — Ổn định và hạng mục P2 · 30/11 → 11/12 · ~26 SP + ~25 SP vùng đệm

**Định nghĩa hoàn thành:** báo cáo sau bán tự sinh; không còn bug P0/P1 mở; mọi lỗi phát hiện ở Sprint C đã sửa.

| Key | Làn | Việc cần làm | SP | Phụ thuộc |
|---|---|---|---:|---|
| EV-167 | AI | Phát hiện bất thường: gom cụm thống kê (theo IP/device/nhịp), LLM chỉ diễn giải và đề xuất rule; thay stub trong `unsupported.py` | 8 | EV-177 |
| EV-168 | AI | Báo cáo sau bán 6 phần: SQL tính số, LLM viết, lưu vào `sale_reports` | 8 | — |
| EV-178 | Go+Web | Quy trình duyệt rule do AI đề xuất (đề xuất → Ops duyệt → bật trong rule engine) | 3 | EV-167 |
| EV-170 | AI | Gold set 200 câu + script eval chạy trong CI khi đổi prompt/model | 5 | EV-160 |
| EV-123 | Go | Upload ảnh sự kiện lên MinIO, sinh biến thể kích thước | 2 | — |
| — | Tất cả | Vùng đệm: sửa lỗi từ load test/chaos; SMS cho OTP (EV-111); waitlist sau hết vé (EV-146) | ~25 | — |

**Nếu phải cắt phạm vi:** dời EV-167, 168, 178, 170, 123 và EV-108 sang sau phát hành (~29 SP). Các mục này không nằm trên luồng mua vé.

## 5. Rủi ro cần theo dõi

| Rủi ro | Ảnh hưởng | Giảm thiểu |
|---|---|---|
| Gateway là điểm nghẽn mới trên mọi request | Thêm độ trễ, có thể thành SPOF | Benchmark ngay ở Sprint A; chạy nhiều replica, không giữ trạng thái |
| Anti-bot chặn nhầm khách thật lúc mở bán | Mất uy tín | Bật chế độ chỉ ghi log (shadow) một tuần trước khi bật chặn |
| Vận tốc thực tế khác 70 SP/sprint | Trễ mốc | Đo lại cuối Sprint A rồi chỉnh lịch B–D |
| Ranh giới auth thay đổi làm vỡ các màn web đã xong | Hồi quy | Viết E2E trên stack thật ngay trong Sprint A (EV-198) |

## 6. Việc dọn dẹp tài liệu

- Cập nhật cột "Trạng thái" ở `09-ke-hoach-hoan-thien-backend.md` (giai đoạn 2, 4, 5, 6, 7 đã có tiến triển), hoặc trỏ hẳn sang tài liệu này.
- Tạo trên Jira 3 issue EV-NEW-1..3 và cập nhật Phụ lục ở `04-jira-backlog.md`.
