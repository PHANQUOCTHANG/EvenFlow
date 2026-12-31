# [EV-185] — Bằng chứng thực thi (Evidence)

## 1. Lint, Typecheck & Build (`bash .github/scripts/gates.sh` — lần chạy cuối, exit 0)

> Ghi chú lịch sử: lần chạy `gates.sh` đầu tiên phát hiện 1 lỗi ở `src/real-api.contract.test.ts` do comment ở `assistant-client.ts:480` chứa chuỗi literal `X-Identity-Id` (`offenders(/x-identity-/i)`). Đã sửa comment, xác minh `real-api.contract.test.ts` PASS (9/9) và chạy lại toàn bộ `gates.sh` thành công với exit code `0`.

```text
[gates] buoc 1/4 lint: (cd apps/web && npm run lint)
> @eventflow/web@0.1.0 lint
> next lint
... (chỉ có warning cũ ở src/components/auth/*; 0 error, 0 warning trên file thêm/sửa)
[gates]   OK buoc 1/4 lint
[gates] buoc 2/4 typecheck: (cd apps/web && npm run typecheck)
> @eventflow/web@0.1.0 typecheck
> tsc --noEmit
[gates]   OK buoc 2/4 typecheck
```

## 2. Unit Tests & Coverage (C4.1 bước 3/4)

```text
 Test Files  224 passed (224)
      Tests  2845 passed (2845)
   Start at  12:20:28
   Duration  119.84s (transform 7.66s, setup 256.23s, collect 40.91s, tests 108.12s, environment 712.27s, prepare 61.22s)

 % Coverage report from v8
-------------------|---------|----------|---------|---------|-------------------
File               | % Stmts | % Branch | % Funcs | % Lines | Uncovered Line #s
-------------------|---------|----------|---------|---------|-------------------
All files          |    96.1 |    91.16 |   92.76 |    96.1 |
  chat-panel.tsx   |   99.09 |    95.74 |   83.33 |   99.09 | 52-53
  waiting-room.tsx |   94.25 |    93.38 |   63.63 |   94.25 | ...25,490-492,496
  use-assistant.ts |    87.5 |    83.07 |   83.33 |    87.5 | ...38-239,335-363
  ...ant-client.ts |   91.01 |    77.52 |   80.76 |   91.01 | ...98-803,811-814
```

## 3. Build & Gates C4.2–C4.5

```text
[gates]   OK buoc 4/4 build
[gates] check C4.2: .skip/.only/it.todo moi them trong :(glob)apps/web/**/*.test.* :(glob)apps/web/**/*.spec.* :(glob)tests/e2e/**/*.test.* :(glob)tests/e2e/**/*.spec.* so voi BASE_REF
[gates]   BASE_REF=8b869bb2981a41a3393180b31e2a14e5cb95f6ec
[gates]   OK: khong co dong them nao chua .skip/.only/it.todo
[gates] check C4.3: /api/healthz /api/readyz khong duoc bi prerender tinh
[gates]   OK: /api/healthz, /api/readyz khong nam trong prerender manifest
[gates] check C4.4: validate manifest trong deploy/k8s/
[gates] BO QUA validate k8s: khong co cluster (kubectl cluster-info that bai).
[gates] KHONG kiem duoc apiVersion, ten field, selector, hay duong dan probe.
[gates] Chay lai sau khi bat Kubernetes cua Docker Desktop.
[gates] check C4.5: co readiness + nhanh 503 phai con trong apps/web/.next/server/
[gates]   OK: co readiness co trong ca hai bundle, nhanh 503 con nguyen, healthz khong co 503
[gates] TAT CA GATE DAT.
```

## 4. Kiểm tra Hygiene E2E & rà soát mock cũ

- Lệnh kiểm `tests/e2e/specs/assistant-chat.spec.ts` tìm `waitForTimeout`, `.skip`, `.only`, `.todo`, `.fixme`, `new Promise(...setTimeout...)`, `sessionStorage`, `ef:assistant:quota`: **0 kết quả (exit 0)**.
- Lệnh kiểm `apps/web/src/lib/assistant-client.ts`, `apps/web/src/hooks/use-assistant.ts`, `apps/web/src/components/assistant/chat-panel.tsx`, `tests/e2e/specs/assistant-chat.spec.ts` tìm `sessionStorage`, `localStorage`, `job_${Date.now`, `setTimeout(.*25)`: **chỉ còn 1 dòng chú thích** trong `assistant-client.ts`, không còn code thực thi giả lập nào.
- `tests/e2e/node_modules`: **không cài sẵn trên máy dev** (`False`), nên chưa chạy Playwright E2E trực tiếp cục bộ (sẽ được CI `e2e-web.yml` chạy khi mở PR).
