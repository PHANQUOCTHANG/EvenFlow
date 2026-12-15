---
name: eventflow-quality-gates
description: >-
  Hướng dẫn chạy và xử lý các cổng kiểm soát chất lượng (quality gates) của EventFlow
  trước khi commit, mở PR hoặc release: gates.sh (C4.1-C4.5 cho Web), test chống oversell
  (EVF-39), integration test (testcontainers), K8s/Prometheus validation và AI prompt eval.
---

# EventFlow Quality Gates

Dùng skill này trước khi hoàn thành PR hoặc khi cần kiểm chứng thay đổi trên từng phân hệ.

## 1. Web Gate (`apps/web` — C4.1 đến C4.5)

Đường chạy chính thức (không cần `make`, `go`, hay `golangci-lint`):

```bash
bash .github/scripts/gates.sh
```

Script này kiểm tra 5 lớp liên tiếp (không có cờ bỏ qua):
- **C4.1:** `npm run lint`, `npm run typecheck`, `npm run test:coverage` (≥ 70% lines/funcs/stmts, ≥ 60% branches), `npm run build`.
- **C4.2:** Chặn mọi dòng `.skip(`, `.only(`, `.todo(`, `.fixme(`, `.skipIf(`, `.runIf(` mới thêm trong `apps/web/**/*.test|spec.*` và `tests/e2e/**/*.test|spec.*` (kể cả file untracked).
- **C4.3:** Xác nhận `/api/healthz` và `/api/readyz` không bị prerender tĩnh trong `.next/prerender-manifest.json`.
- **C4.4:** Nếu cluster local (`docker-desktop` hoặc `kind-*`) đang chạy, dry-run server với `deploy/k8s/overlays/local`.
- **C4.5:** Soi trực tiếp bundle `.next/server/` (`readyz/route.js`, `healthz/route.js`, `instrumentation.js`) để đảm bảo cờ `__eventflowWebReadiness__`, nhánh `503` `not-ready` và handler `SIGTERM`/`SIGINT` không bị optimizer xoá, đồng thời `healthz` không bao giờ chứa `503`.

## 2. Go & Oversell Gate (`EVF-39`)

- **Unit test toàn bộ 9 module Go:**
  ```bash
  make test
  ```
- **Integration test (cần Docker / testcontainers):**
  ```bash
  make test-integration
  ```
- **Oversell Gate bắt buộc trước khi merge vào `main` (chạy thật trên Postgres + Redis):**
  ```bash
  make test-oversell         # 10.000 goroutine tranh 100 vé x 200 lần
  make test-oversell-expiry  # sweeper trả kho song song khi mua x 20 lần
  ```
  Nếu test fail → **DỪNG NGAY**, tuyệt đối không merge hay nới lỏng test.

## 3. AI Worker Gate (`services/ai-worker`)

```bash
cd services/ai-worker
uv run ruff check .
uv run pytest -q
uv run python -m app.eval.runner --strict   # Bắt buộc đạt eval 200 câu (EVF-93)
```

## 4. Deploy, K8s & Observability Gate

Khi sửa `deploy/k8s/`, `deploy/compose/`, hoặc `deploy/observability/`:

```bash
bash deploy/k8s/validate.sh
docker compose -f deploy/compose/docker-compose.yml config -q
```

Kiểm tra Prometheus alert rules (`alerts.yml` + `alerts_test.yml`) bằng `promtool`:

```bash
docker run --rm --entrypoint promtool -v "$PWD/deploy/observability:/o:ro" -w /o prom/prometheus:v3.5.0 check rules alerts.yml
docker run --rm --entrypoint promtool -v "$PWD/deploy/observability:/o:ro" -w /o prom/prometheus:v3.5.0 test rules alerts_test.yml
```

## 5. Smoke & End-to-End Demo (cần Docker)

```bash
make up && make migrate && make seed
make smoke   # Luồng mua vé cơ bản
make demo    # Toàn bộ luồng 37 bước qua gateway (:8080)
```
