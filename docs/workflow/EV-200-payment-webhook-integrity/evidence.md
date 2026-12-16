# EV-200 — Evidence

Commit under test: `75fa7fe` (gate-report.json). Date 2026-12-16. Local Docker Compose stack, payment image rebuilt from this branch.

## Runtime per AC (verify/explore.py → verify/out/sessions-after-fix.json)
| AC | Probe | Before fix (develop) | After fix |
|---|---|---|---|
| AC-1 | X14 webhook SUCCESS amount=1 on 50.000.000 order | 200, order PAID, tickets issued | **422**, X15 `issued_tickets: []` |
| AC-2 | X19 / V03 SUCCESS with the correct amount | 200 | 200, order ISSUED, exactly 1 `order.paid` outbox event (verify/out/db-state.txt) |
| AC-4 | V03 SUCCESS → V04 late FAILED → V05 payment | V04 200 `already_processed=false`, payment FAILED | V04 200 **`already_processed=true`**, V05 payment **SUCCEEDED** |
| AC-4b / DEF-EXP-003 | V06 SUCCESS resend after FAILED | **500** | 200 `already_processed=true` |
| AC-5 | X16 FAILED while payment pending | 200 | 200, payment FAILED (then X19 correct SUCCESS → PAID) |
| AC-6 | X12 buyer B creates payment for buyer A's order | **200** | **404** "Không tìm thấy đơn hàng" |
| AC-7 | handler/idem tests (gateway always sets identity) | — | 401 without identity, also on Idempotency-Key replay (review CH-1) |
| AC-8 | replay/reconcile unit + integration tests | — | pass (traceability.yaml) |
Rollback run (develop image): verify/out/sessions-rollback-develop.json reproduces X12 200, X14 200, X19 500, V06 500.

## Mutation test (verify/mutation.txt) — 5/5 mutants killed
M1 drop amount check (memory), M2 drop owner check, M3 drop FAILED-after-PAID guard, M4 drop identity-before-idempotency, M5 drop amount check (Postgres, integration).

## Rollback check
Payment rebuilt from develop (`6cec945`, payment code identical to origin/develop) → old defective behaviour returns (table above), proving the tests and probes detect a revert. The stack was left on the develop image so the demo environment stays unchanged until merge.

## Known gaps / ops notes
- payment_inbox rows stored before deploy without amount will be retried as Failed (review F3); clean up manually or let them go stale.
- Ops/moderator cannot initiate a payment for another user (review F5, intended).
- Sandbox amount is unsigned (F6) — sandbox must not be enabled in production.
- No currency check (currency hard-coded VND).
- Selenium UI-030 on feature/testing-report must forward `amount` from the redirect URL (TCR, tcr.md).
