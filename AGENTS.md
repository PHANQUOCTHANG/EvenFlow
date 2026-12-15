# EventFlow — Project Rules for AI Agents

EventFlow là monorepo đa ngôn ngữ (**Go 1.26** + **Next.js 15 / React 18** + **Python 3.12+ FastAPI**) xây dựng nền tảng bán vé chịu tải đột biến với Phòng chờ ảo, chống oversell tuyệt đối và AI hỗ trợ vận hành.

## 1. Quy tắc kiến trúc bắt buộc (Enforced by CI)

### Go Services (`services/*`, `libs/go/`)
- **Hexagonal-lite** (bắt buộc qua `tools/cmd/archlint` — chạy `make lint-arch`):
  - Chiều phụ thuộc duy nhất: `adapter → app → domain` và `adapter → port → domain`.
  - `internal/domain/` **TUYỆT ĐỐI KHÔNG** import thư viện hạ tầng (`database/sql`, `pgx`, `net/http`, `redis`, `amqp`, v.v.).
  - `internal/app/` chỉ giao tiếp với bên ngoài qua interface trong `internal/port/`.
  - Chỉ `internal/adapter/` được phép biết công nghệ cụ thể (HTTP, Postgres, Redis Lua, RabbitMQ, SMTP...).
- Tạo service mới phải dùng generator: `make new-service name=<ten> port=<port>`.
- Mọi API ghi bắt buộc hỗ trợ `Idempotency-Key` (`libs/go/idem`) và trả lỗi chuẩn RFC 7807 (`libs/go/httpx`).
- Service nóng (`ticketing`, `payment`) dùng `pgx` qua **PgBouncer**; `identity` và `event` dùng `lib/pq` nên nối thẳng Postgres (xem ghi chú trong `deploy/compose/docker-compose.yml`).
- Không tin header `X-Identity-Id` từ client ngoài `gateway`; mọi request từ ngoài phải đi qua `services/gateway` (`:8080`).

### Frontend (`apps/web/`)
- Next.js 15 App Router (`output: "standalone"`).
- Trang sự kiện công khai (`(marketing)/events/[slug]`) giữ ISR/CDN, không query DB trực tiếp khi cache hit.
- **Không tự tính đồng hồ đếm ngược hay poll bừa:** luôn dùng `expires_at` (BR-O2) và `poll_after_ms` (BR-Q4) từ server; dùng `jitter` 0–5s tại T0 khi join queue.
- Route `/api/healthz` và `/api/readyz` bắt buộc `dynamic = "force-dynamic"`, không được prerender tĩnh; giữ nguyên marker `__eventflowWebReadiness__` trên `globalThis` trong `src/lib/readiness.ts` và `src/instrumentation.ts`.

### AI Worker (`services/ai-worker/`)
- **Không bao giờ** gọi Gemini đồng bộ trong request của người dùng (BR-A1): API trả `202 Accepted` + `job_id`.
- Mọi call Gemini phải đi qua global token-bucket limiter (`app/scripts/limiter.lua` — RPM + TPM) và tôn trọng 4 nấc suy biến (`NORMAL`, `SAVING`, `FAQ_ONLY`, `OFF`).
- Prompt tách riêng và đánh version trong `app/prompts/*.md`. Sửa prompt phải chạy `uv run python -m app.eval.runner --strict` (200 câu gold-set).
- **Nguyên tắc:** LLM diễn giải, hệ thống tính toán — mọi số liệu (vị trí, ETA, tồn kho, doanh thu) phải lấy qua tool-call hoặc SQL thật (BR-A5).

## 2. Bất biến hệ thống & Bảo mật (Không được vi phạm)

1. **Zero Oversell (BR-O1):** Tổng `HELD + PAID + ISSUED` không bao giờ vượt `quota`. Mọi thay đổi ở `ticketing` / `waitingroom` không được làm fail `make test-oversell` (`EVF-39`: 10.000 goroutine × 200 lần).
2. **Idempotency khi trả kho (BR-O7):** Release hold phải kiểm tra `WHERE released_at IS NULL` và xoá Redis hash trước khi cộng lại kho (`release.lua`).
3. **Leader Fencing (BR-Q5.1):** Mọi thao tác ghi của `waitingroom-controller` (`admit.lua`, `shuffle.lua`, `set_rate.lua`) phải kiểm tra `leader_epoch` nguyên tử trong Redis.
4. **Không log PII dạng thường (BR / EVF-15):** Không ghi email, SĐT, token thô vào log; dùng `libs/go/pii` hoặc `logx` redaction.
5. **Trung thực với test:** Test viết từ nghiệp vụ; nếu test fail thì báo bug và sửa code, **không** thêm `.skip` / `.only` / `.todo` / `.fixme` hay nới lỏng assertion để cho xanh.

## 3. Quy ước Git, Commit & Chất lượng

- **Nhánh:** Tạo từ `develop`: `feature/EV-<n>-mo-ta` (hoặc `feat/EVF-<n>-mo-ta`), `fix/EV-<n>-mo-ta`. Không commit thẳng vào `main` hay `develop`.
- **Commit (Conventional Commits, bắt buộc tiếng Anh):** `<type>(<scope>): <english description> (EV-<n>)` — ví dụ: `feat(ticketing): add redis hold gate (EV-130)`. Không viết commit message bằng tiếng Việt.
- **Coverage tối thiểu:**
  - Go `internal/domain/` + `internal/app/`: **≥ 70%** (kiểm bởi `.github/scripts/check-domain-coverage.sh`).
  - Web (`apps/web`): **≥ 70%** lines/functions/statements, **≥ 60%** branches.
- **Trước khi mở PR:**
  - Chạy `make lint` (gồm `archlint`, `golangci-lint`, `eslint`, `ruff`), `make test`.
  - Với thay đổi ở `apps/web` hoặc `deploy/k8s`: chạy `bash .github/scripts/gates.sh`.
  - Với thay đổi ở `deploy/rabbitmq/definitions.json`: phải khớp 1-1 với `libs/go/mq/topology.go`.
