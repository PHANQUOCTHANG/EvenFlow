# Phân loại các test FAIL thật trên develop (6cec945)

Máy chạy: Windows 11 Pro 10.0.26300, Docker Desktop 4.49.0 (Engine 28.5.1), go1.27.0, Node 22.21.0, Python 3.13.14.
Mỗi test được chạy lại riêng lẻ 2–3 lần (một suite một lúc, `go test -p 1`, vitest 1 fork, testcontainers với `TESTCONTAINERS_RYUK_DISABLED=true`).
Không sửa mã sản phẩm hay test trong bước này.

| # | Test | Phân loại | Defect |
|---|------|-----------|--------|
| 1 | apps/web ForgotPasswordForm.test.tsx (2 test) | TEST DEFECT | DEF-UT-001 |
| 2 | libs/go redisx TestScriptSet_Run_EvalShaFallbackAndMissingScript | TEST DEFECT | DEF-UT-002 |
| 3 | ai-worker unit: 3 test Delivery thiếu `attempt` | TEST DEFECT | DEF-UT-003 |
| 4 | ticketing TestNoOversell_UnderExtremeConcurrency | ENVIRONMENT | không ghi defect |
| 5 | ai-worker integration test_ReportNang_KhongLamChatTreQua5Giay | ENVIRONMENT | không ghi defect |

Chi tiết các TEST DEFECT nằm trong `tests/report/new_defects.csv` (bằng chứng: `01-*`, `02-*`, `03-*`).

## Các trường hợp ENVIRONMENT

Cả hai test dưới đây **vẫn FAIL khi chạy riêng trên máy này** (đã chạy lại 3 lần, stack compose gần như không tải),
nhưng **PASS trên CI Linux với đúng commit 6cec945** (workflow `integration.yml`, run 49601158289).
Bất biến nghiệp vụ chính của mỗi test vẫn đạt trên máy này; phần FAIL là ngưỡng thời gian phụ thuộc độ trễ mạng/timer của
Docker Desktop trên Windows. Vì vậy không ghi là defect sản phẩm.

### 4. services/ticketing `TestNoOversell_UnderExtremeConcurrency` (integration, testcontainers Postgres + Redis)

- Lệnh: `cd services/ticketing && TESTCONTAINERS_RYUK_DISABLED=true go test -p 1 -count=1 -tags integration -run '^TestNoOversell_UnderExtremeConcurrency$' -v ./test/concurrency/`
- Chạy riêng trên máy này: FAIL 3/3 (`04-ticketing-oversell-run1..3.log`), 617–1322 lỗi `kiem tra admit: i/o timeout`,
  FAIL ở bất biến 4 (`oversell_test.go:102: N request that bai vi loi he thong thay vi bao het ve`).
- Bất biến 1–3 đạt ở mọi lần: bán đúng 100 vé, tồn kho Postgres về 0, Redis không lệch Postgres => **không oversell**.
- Nguyên nhân: 10.000 goroutine đồng thời dùng client Redis `ReadTimeout/WriteTimeout = 200ms` (giống `cmd/server/main.go`).
  Trên Docker Desktop Windows, kết nối tới container đi qua lớp chuyển cổng WSL2/vpnkit nên độ trễ dưới tải vượt 200ms.
- Bằng chứng PASS: `04-ticketing-oversell-ci-linux-6cec945.log` — 20/20 lần `--- PASS: TestNoOversell_UnderExtremeConcurrency`
  (CI chạy `-count=20`) trên ubuntu runner, commit 6cec945.
- Test đã có từ 5252dda (EV-134); không có thay đổi ở develop làm nó hỏng.

### 5. services/ai-worker `test_ReportNang_KhongLamChatTreQua5Giay[async|thread]` (integration, testcontainers RabbitMQ)

- Lệnh: `cd services/ai-worker && TESTCONTAINERS_RYUK_DISABLED=true .venv/Scripts/python.exe -m pytest -p no:cacheprovider -m integration -q "tests/integration/test_consumers_integration.py::test_ReportNang_KhongLamChatTreQua5Giay"`
- Chạy riêng trên máy này: FAIL 3/3 cho cả `[async]` và `[thread]` (`05-ai-worker-report-isolation-run1..3.log`), luôn ở
  dòng 215 `assert await _count(connection, "ai.report.q") >= 7` -> `assert 6 >= 7`.
- Tiêu chí chấp nhận thật của test (dòng 213 `max(chat_lags) < 5.0`, report nặng không làm chat trễ quá 5 s) **đạt** ở mọi lần.
- Dòng 215 chỉ là kiểm tra phụ "report vẫn còn nghẽn trong hàng": 10 job report x 4 s, pool 1. Nếu cửa sổ publish 150 tin chat
  kéo dài quá ~8 s thì job report thứ 3 xong và còn 6 thay vì 7. Trên Windows, `asyncio.sleep(0.02)` x150 mất 4,6–4,9 s thay vì 3 s
  (`05-windows-asyncio-sleep-granularity.log`, độ phân giải timer ~15,6 ms), cộng mỗi `_publish` mở/đóng một channel qua cổng
  chuyển tiếp Docker Desktop => cửa sổ dài hơn và hàng chỉ còn 6.
- Bằng chứng PASS: `05-ai-worker-report-ci-linux-6cec945.log` — cả `[async]` và `[thread]` PASSED trên ubuntu runner, commit 6cec945.
- Ghi chú: ngưỡng `>= 7` phụ thuộc thời gian thực, nên có thể cân nhắc nới (vd. `>= 5`) nếu muốn bộ test chạy được trên Windows;
  đây là đề xuất, không phải defect sản phẩm.

## Ghi chú về bằng chứng phụ

- `02-go-redisx-real-redis-probe.go.txt` là chương trình thử chạy ngoài repo (scratchpad, `go run .`) gọi `redisx.ScriptSet` với Redis
  thật của stack compose sau `SCRIPT FLUSH` (các service vẫn chạy bình thường vì go-redis tự fallback sang EVAL).
- `03-ai-worker-intent-probe.py` chạy từ `services/ai-worker`: `.venv/Scripts/python.exe ../../tests/report/raw/triage/03-ai-worker-intent-probe.py`.
