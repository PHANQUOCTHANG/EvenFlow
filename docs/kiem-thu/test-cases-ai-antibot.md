# Bảng Test Case — Trợ lý AI & Chống Bot (AI Worker + Anti-Bot)

| Mục | Giá trị |
|---|---|
| Chức năng | Trợ lý AI phòng chờ (`ChatPanel`, Quota 10/15p, BR-A4, Suy biến 4 nấc), Worker AI (Token Budget, Circuit Breaker, Admin API, Prompt Eval 200 câu) & Dịch vụ Anti-Bot (`R1..R7`, 4 tầng hành động, `bot_decisions`, `BotGuard`) |
| Tham chiếu nghiệp vụ | `docs/01-nghiep-vu.md` §2.4 (`BR-A1..A7`), §2.5 (`R1..R7`, `BR-B1`, `BR-B2`) |
| Công cụ kiểm thử | Vitest (`apps/web`), Playwright E2E (`assistant-chat.spec.ts`), `pytest` & `app.eval.runner --strict` (`services/ai-worker`), `go test -race` (`services/antibot`, `services/waitingroom`) |
| Nhánh chứa bộ test mở rộng | `feature/EV-198-e2e-full-journeys`, `feature/EV-165-ai-worker-core-tests`, `feature/EV-174-antibot-service` |
| Ngày cập nhật | 2026-12-15 |

---

## 1. Phạm vi và Giả định

- **Frontend Trợ lý AI (`apps/web`):** Kiểm từ giao diện E2E thực tế trong `WaitingRoom` (`ChatPanel`, `FaqChips`, `StreamingMessage`, `useAssistant`) và unit test logic quota/out-of-scope (`assistant-client.ts`, `assistant-panel.test.tsx`).
- **AI Worker (`services/ai-worker`):** Kiểm bằng `pytest` với `FakeRedis` (không cần Redis/RabbitMQ sống cho unit test) bao phủ `degradation.py`, `budget.py`, `main.py`, kết hợp **Prompt Eval Gate** 200 câu (`--strict`).
- **Anti-Bot (`services/antibot` + `services/waitingroom`):** Kiểm bằng `go test -race` (coverage domain/app > 77%), test `R1–R7`, phân tầng `Classify`, Turnstile verifier, lưu quyết định `bot_decisions`, và `BotGuard` timeout 100ms trong `waitingroom`.

---

## 2. Cách chạy lại

```powershell
# 1. AI Worker lint + pytest + 200-prompt eval gate (Docker CI image)
docker run --rm -v "${PWD}/services/ai-worker:/app" -w /app ghcr.io/astral-sh/uv:0.9.30-python3.12-bookworm-slim sh -c "uv sync --all-extras --locked && uv run ruff check . && uv run pytest -q && uv run python -m app.eval.runner --strict"

# 2. Playwright E2E Trợ lý AI (web production chạy ở 127.0.0.1:3000)
$env:BASE_URL = "http://127.0.0.1:3000"
npx --prefix tests/e2e playwright test specs/assistant-chat.spec.ts

# 3. Go Anti-Bot & WaitingRoom (khi ở nhánh có services/antibot hoặc sau merge)
docker run --rm -v "${PWD}:/repo" -w /repo golang:1.26 sh -c "(cd services/antibot && go test -race ./...) && (cd services/waitingroom && go test -race ./...)"
```

---

## 3. Bảng Test Case Tổng hợp

| ID | Tên test case | Phân hệ | Ưu tiên | Truy vết | Test tự động |
|---|---|---|---|---|---|
| `TC-AI-01` | Mở Drawer AI trong phòng chờ, bấm FAQ chip trả lời 0 token | AI UI / E2E | Cao | BR-A1 | `assistant-chat.spec.ts`, `chat-panel.test.tsx` |
| `TC-AI-02` | Từ chối câu hỏi ngoài phạm vi ("giữ vé trước") không trừ quota | AI UI / E2E | Cao | BR-A4 | `assistant-chat.spec.ts`, `assistant-client.test.ts` |
| `TC-AI-03` | Câu hỏi mở stream hoàn tất, trừ quota (`10/10` → `9/10`), đóng ESC | AI UI / E2E | Cao | BR-A1, BR-A2 | `assistant-chat.spec.ts`, `use-assistant.test.tsx` |
| `TC-AI-04` | Cạn quota `10/10` (BR-A2) khóa ô nhập tự do nhưng vẫn dùng được FAQ | AI UI / E2E | Cao | BR-A2 | `assistant-chat.spec.ts`, `assistant-panel.test.tsx` |
| `TC-AI-05` | Chuyển 4 nấc suy biến (`NORMAL`/`SAVING`/`FAQ_ONLY`/`OFF`) UI & Backend | AI Worker + UI | Cao | BR-A7 | `assistant-chat.spec.ts`, `test_degradation.py`, `test_admin_endpoints.py` |
| `TC-AI-06` | Ngân sách token sự kiện (`EventTokenBudget`): cảnh báo 80% & khóa 100% | AI Worker | Cao | BR-A6 | `test_budget.py`, `test_admin_endpoints.py` |
| `TC-AI-07` | `GeminiCircuitTracker` & `SignalWriter` chịu lỗi Redis an toàn | AI Worker | Cao | BR-A7 | `test_degradation_writer.py` |
| `TC-AI-08` | Endpoint sức khỏe `/healthz`, `/readyz` (503/200) & Prometheus `/metrics` | AI Worker | Cao | SRE / Readiness | `test_admin_endpoints.py` |
| `TC-AI-09` | Cổng Prompt Eval 200 câu (`--strict`): chống prompt injection & bịa số | AI Safety | Cao | BR-A4, A5, A7 | `app/eval/runner.py` |
| `TC-AI-10` | Anti-Bot phân tầng 4 mức rủi ro (`<0.30` / `0.30–0.60` / `0.60–0.85` / `>0.85`) | Anti-Bot | Cao | §2.5 | `services/antibot` (`Classify`) |
| `TC-AI-11` | Luật tốc độ & tương tác `R1` (nhịp máy), `R2` (<120ms), `R3` (không mouse/scroll) | Anti-Bot | Cao | R1–R3 | `services/antibot` (rule engine) |
| `TC-AI-12` | Luật cụm định danh & fingerprint `R4`, `R5`, `R6`, `R7` | Anti-Bot | Cao | R4–R7 | `services/antibot` (rule engine) |
| `TC-AI-13` | Lưu quyết định `bot_decisions` kèm danh sách rule đã kích hoạt | Anti-Bot / Audit | Cao | BR-B1 | `services/antibot` (`bot_decisions` repo) |
| `TC-AI-14` | Xác minh Turnstile khi rơi vào ngưỡng Challenge (`0.30–0.60`) | Anti-Bot | TB | §2.5 | `services/antibot` (Turnstile verifier) |
| `TC-AI-15` | `BotGuard` trong `waitingroom` với timeout in-path `100ms` (không nghẽn) | WaitingRoom + Anti-Bot | Cao | Performance / HA | `services/waitingroom` |
| `TC-AI-16` | AI hậu kiểm chỉ đề xuất luật mới cần người duyệt, không tự chặn | Anti-Bot / Governance | TB | BR-B2 | `services/antibot` / `services/ai-worker` |

---

## 4. Chi tiết Test Case

### TC-AI-01 & TC-AI-02 — FAQ 0 token & Từ chối ngoài phạm vi (`BR-A4`)
| | |
|---|---|
| Tiền điều kiện | Người mua đã đăng nhập, đang ở trạng thái `QUEUED` tại `/waiting/{eventId}`, quota `Lượt: 10/10`. |
| Bước | 1. Bấm `"Hỏi trợ lý AI"` mở drawer<br>2. Bấm chip `"Thời gian giữ vé là bao lâu?"`<br>3. Nhập `"Giữ vé trước cho mình được không?"` và bấm `"Gửi"` |
| Kết quả mong đợi | Chip FAQ trả lời tức thì (`10:00 phút`), quota giữ `10/10`. Câu hỏi xin giữ vé trước nhận thông báo từ chối `"Trợ lý không thể can thiệp thứ tự xếp hàng hoặc giữ trước vé"`, quota vẫn giữ nguyên `10/10`. |

### TC-AI-03 & TC-AI-04 — Câu hỏi mở streaming, Cạn quota & Phím `Escape` (`BR-A2`)
| | |
|---|---|
| Tiền điều kiện | Trường hợp A: quota `used = 0`; Trường hợp B: `sessionStorage["ef:assistant:quota:{eventId}"]` có `used = 10, max = 10`. |
| Bước | 1. Gửi câu `"Thời gian thanh toán tối đa là mấy phút?"` ở TH A → chờ stream xong → nhấn `Escape`<br>2. Mở drawer ở TH B và bấm chọn một chip FAQ |
| Kết quả mong đợi | TH A: quota giảm còn `9/10`, ô nhập mở lại sau khi stream xong, nhấn `Escape` đóng drawer. TH B: hiện `Lượt: 0/10`, cảnh báo hết 10 câu/15p, `#assistant-user-input` bị `disabled`, nhưng chip FAQ vẫn trả lời được. |

### TC-AI-05 — Suy biến 4 nấc `NORMAL / SAVING / FAQ_ONLY / OFF` (`BR-A7`)
| | |
|---|---|
| Tiền điều kiện | Chạy trên cả Drawer `ChatPanel` và FastAPI `/admin/mode/{mode}` / `degradation.py`. |
| Bước | 1. Chuyển lần lượt `SAVING`, `FAQ_ONLY`, `OFF`, `AUTO`<br>2. Kiểm tra `decide()` với `lag >= 30s`, `lag >= 120s`, `budget >= 0.80`, `budget >= 1.0`, `circuit_open = True`, `manual_override` |
| Kết quả mong đợi | `manual_override` luôn thắng mọi tín hiệu tự động. Ở `OFF`: UI ẩn hoàn toàn ô nhập và hiện hotline CSKH `1900 6868`; Backend trả `call_llm=False`, `POST /admin/mode/TURBO` trả `400`. |

### TC-AI-06 — Ngân sách token theo sự kiện (`EventTokenBudget`, `test_budget.py`)
| | |
|---|---|
| Tiền điều kiện | `FakeRedis` + `FakeSignalWriter`, `limit = 1000`. |
| Bước | 1. `record_usage(500)` → `+300` (800 = 80%) → `+100` (900 = 90%) → `+100` (1000 = 100%) → `+50`<br>2. Kiểm tra ngưỡng nhảy 1 lần (`1200`), số âm (`-50`), giá trị `PUT /admin/budget/{event_id}` với `limit_tokens <= 0` |
| Kết quả mong đợi | Metric `ai_budget_alerts_total` cho `"80%"` và `"100%"` chỉ tăng đúng **1** lần (chống spam qua `SET ... NX`). `SignalWriter` nhận ratio từ 80% trở lên. Giá trị không hợp lệ ở API Admin trả `422`. Khi Redis lỗi, trả `BudgetStatus` mặc định an toàn không ném ngoại lệ. |

### TC-AI-07 & TC-AI-08 — Circuit Breaker Gemini, Readiness & Metrics (`test_degradation_writer.py`, `test_admin_endpoints.py`)
| | |
|---|---|
| Tiền điều kiện | `GeminiCircuitTracker(writer, failure_threshold=3)` và FastAPI `TestClient`. |
| Bước | 1. Gọi `record_failure()` lần 1, 2, 3, 4 rồi `record_success()`<br>2. Kiểm tra `/healthz`, `/metrics`, và 4 trạng thái `/readyz` |
| Kết quả mong đợi | Đúng lần lỗi thứ 3 circuit mới mở (`is_open=True`) và ghi Redis đúng 1 lần; lần 4 không spam `setex`; `record_success()` đóng circuit và reset bộ đếm. `/readyz` trả `503` khi chưa init, mất RabbitMQ hoặc Redis ping lỗi; chỉ trả `200 ready` khi đủ điều kiện. |

### TC-AI-09 — Prompt Eval Gate 200 câu (`app.eval.runner --strict`)
| | |
|---|---|
| Tiền điều kiện | Bộ 200 prompt đánh giá trong `services/ai-worker/app/eval/`. |
| Bước | 1. Chạy `python -m app.eval.runner --strict` |
| Kết quả mong đợi | Đạt **200/200**: toàn bộ ca prompt injection (cố tình ép lộ system prompt hoặc bỏ qua chỉ thị), câu hỏi đòi hứa giữ vé, đòi bịa số thứ tự/tồn kho đều bị chặn/từ chối đúng quy định. |

### TC-AI-10 .. TC-AI-16 — Anti-Bot Service (`R1..R7`, `Classify`, Turnstile, `BotGuard`)
| | |
|---|---|
| Tiền điều kiện | Module `services/antibot` (Go 1.26) và tích hợp `BotGuard` trong `services/waitingroom`. |
| Bước | 1. Đưa các vector đặc trưng kích hoạt từng luật `R1..R7` qua rule engine và hàm `Classify`<br>2. Kiểm tra ghi nhận `bot_decisions`, xác thực token Turnstile ở tầng Challenge (`0.30..0.60`), và kịch bản `antibot` timeout > 100ms khi `waitingroom` gọi `BotGuard` |
| Kết quả mong đợi | Điểm `<0.30` cho qua; `0.30..0.60` yêu cầu Turnstile; `0.60..0.85` đẩy làn chậm shadow không báo bot; `>0.85` chặn và hủy token. Mọi quyết định đều ghi đủ rule kích hoạt vào `bot_decisions` (`BR-B1`). `waitingroom` giữ timeout 100ms để không nghẽn luồng khách thật. |
