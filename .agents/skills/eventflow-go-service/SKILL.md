---
name: eventflow-go-service
description: >-
  Quy trình chuẩn để tạo mới, chỉnh sửa và kiểm thử các Go microservice trong EventFlow
  (services/*, libs/go/*) theo kiến trúc hexagonal-lite, quy tắc archlint, coverage >= 70%
  và tái sử dụng libs/go. Dùng khi thêm endpoint, use case, worker, hoặc tạo service Go mới.
---

# Phát triển Go Service trong EventFlow

## 1. Tạo service mới (nếu chưa có)

Luôn dùng generator thay vì tạo tay để đúng layout `hexagonal-lite` và qua được `archlint`:

```bash
make new-service name=<ten-service> port=<port>
```

Sau khi tạo:
- Kiểm tra `go.work` đã liệt kê `./services/<ten-service>`.
- Dùng `libs/go/httpx` cho router, RFC 7807 error, `/healthz`, `/readyz`, request-id, access-log, load-shedding.
- Dùng `libs/go/otelx` cho OpenTelemetry trace + Prometheus metric + `slog` gắn `trace_id`.

## 2. Quy tắc phân tầng (Hexagonal-lite)

Mọi code nghiệp vụ phải đặt đúng tầng:

```text
internal/
├── config/          # Load env & validate fail-fast lúc khởi động
├── domain/          # THUẦN TUÝ: entity, value object, state machine, domain errors
├── port/            # Interface (repository, gate, publisher, clock...)
├── app/             # Use cases: chỉ gọi port/, không biết HTTP/SQL/Redis/AMQP
├── adapter/         # Hiện thực port/: http, postgres, redis (Lua), rabbitmq, smtp...
└── worker/          # Background workers: sweeper, outbox relay, reconciler, opener
```

**Bắt buộc:**
- `domain/` không import `database/sql`, `pgx`, `net/http`, `redis`, `amqp`, hay bất kỳ thư viện hạ tầng nào.
- Không đặt SQL hoặc HTTP DTO trong `app/`.
- Dùng `libs/go/pii` để mã hoá cột PII và redacting logger (không log PII thô).
- Dùng `libs/go/idem` cho mọi API ghi cần `Idempotency-Key`.

## 3. Kiểm tra kiến trúc, Lint & Coverage

Chạy theo thứ tự tại thư mục module (hoặc từ root):

1. **Kiểm tra chiều phụ thuộc (`archlint`):**
   ```bash
   cd tools && go run ./cmd/archlint -root ..
   ```
2. **Lint & Format (`golangci-lint v2`):**
   ```bash
   cd services/<ten-service> && go vet ./... && golangci-lint run ./...
   ```
3. **Unit test & Race detector:**
   ```bash
   cd services/<ten-service> && go test ./... -race -count=1
   ```
4. **Biên dịch test tái hiện bug (nếu sửa `ticketing` hoặc `waitingroom`):**
   ```bash
   cd services/<ten-service> && go vet -tags bugrepro ./internal/...
   ```
5. **Coverage gate `domain/` + `app/` ≥ 70%:**
   ```bash
   bash .github/scripts/check-domain-coverage.sh services/<ten-service> 70
   ```

## 4. Thay đổi RabbitMQ Topology hoặc Migration

- **RabbitMQ:** Nguồn chuẩn là `libs/go/mq/topology.go`. Nếu đổi exchange/queue/binding/arguments, phải cập nhật đồng bộ `deploy/rabbitmq/definitions.json` và chạy unit test `libs/go/mq`.
- **PostgreSQL:** Migration đặt ở `migrations/NNNN_mo_ta.sql` (forward-only `goose`). Chạy thử qua `make migrate`.
