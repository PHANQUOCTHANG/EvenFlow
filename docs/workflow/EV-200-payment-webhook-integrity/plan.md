# EV-200 — Plan (v2, after plan review round 1)

Spec: `spec.md` (approved 2026-12-16). Tier High. No DB migration. All changes inside `services/payment`
(hexagonal-lite: domain ← app ← adapter); no new dependency (libs/go/authx is already required).

## 1. Domain (`internal/domain`)
- Add pure function `VerifyPaidAmount(paidCents, orderTotalCents int64) error` returning `ErrAmountMismatch`
  (wrapped with both numbers) when they differ. A missing amount arrives as 0, so it is rejected unless
  the order total is also 0 (AC-3). Unit-tested in the domain package.

## 2. Success path (DEF-EXP-001, AC-1/2/3/8)
- `adapter/postgres/repository.go` `ProcessPaymentSuccessTx`, explicit check order:
  (a) payment row already SUCCEEDED → 200 no-op (existing); (b) lock order `FOR UPDATE`; (c) order PAID **or
  ISSUED** → 200 no-op `AlreadyDone` (ISSUED is new, spec AC-4b); (d) order not HELD/PAYMENT_PENDING →
  `ErrOrderNotHeld`; (e) `domain.VerifyPaidAmount(params.AmountCents, totalCents)` → `ErrAmountMismatch`
  (deferred rollback, nothing written, no outbox); (f) UPDATE PAID. So a mismatched webhook arriving after a
  legitimate PAID is a no-op 200, never 422. Tests: PAID + wrong amount → 200 already_processed; ISSUED → 200.
- `memory_repository.go`: same check at the same point so app-level tests see identical behaviour.
- `app/process_webhook.go`: no logic change; `ErrAmountMismatch` propagates. Log at WARN (not ERROR) for
  this error with order_id, provider_txn_id, both amounts.
- `adapter/http/handler.go` `handleWebhook`: map `ErrAmountMismatch` → 422 and `ErrOrderNotHeld` → 409
  problem+json (both 500 today). Risk noted: providers retry on non-2xx; repeated rejections are logged WARN.
- Reconcile (`reconcile_orders.go`) already passes `order.TotalCents` → unaffected. Replay inbox: a stored
  wrong amount now returns the error → counted as `Failed`, item stays unprocessed (AC-8). No code change.

## 3. Sandbox gateway (AC-3)
- `adapter/gateway/sandbox.go` `VerifyCallback`: read `amount` (fallback `amount_cents`) with
  `strconv.ParseInt`; absent → 0; present but not a non-negative integer → `Valid:false` ("so tien khong hop le").
- `InitiatePayment`: add `amount=<AmountCents>` to the redirect URL query so a browser-driven client can
  forward it (Selenium UI-030 needs a TCR on the testing branch to forward `amount`). Grep apps/web and
  tests/e2e for exact redirect-URL assertions before changing. Inbox payload already stores `amount_cents`.
- Other gateways (VNPay, MoMo, Stripe) already parse the amount from signed payloads → unchanged.

## 4. Failed path (DEF-EXP-002, AC-4/5)
- `ProcessPaymentFailedTx` (Postgres), lock order **orders → payments** (same as SuccessTx, avoids deadlock):
  (a) `SELECT status FROM orders WHERE id=$1 FOR UPDATE`; `pgx.ErrNoRows` → return `ErrOrderNotFound` so the
  use case stores the webhook in `payment_inbox` (today the FK insert fails and the request ends in 500);
  (b) order PAID/ISSUED → return `AlreadyDone` (200, nothing written);
  (c) `SELECT status FROM payments WHERE provider=$1 AND provider_txn_id=$2 FOR UPDATE`; SUCCEEDED → `AlreadyDone`;
  (d) upsert `... ON CONFLICT (provider, provider_txn_id) DO UPDATE SET status='FAILED', raw_payload=... WHERE
  payments.status <> 'SUCCEEDED'`; remove the dead fallback `UPDATE ... WHERE order_id` (it ran on an
  aborted transaction). Concurrency test: SUCCESS and FAILED for the same txn in parallel (`-race`, integration)
  → no deadlock, final state SUCCEEDED/PAID.
- Memory repository mirrors the same rule.
- Effect on DEF-EXP-003: SUCCESS→FAILED→SUCCESS now ends in the PAID short-circuit (200, already processed),
  so the 500 disappears without a dedicated change; verified by the exploratory rerun (AC-9).

## 5. Ownership on initiate (DEF-EXP-004, AC-6/7)
- `app.InitiatePaymentInput` gains `IdentityID string`.
- `InitiatePaymentUseCase.Execute`: right after `GetOrder` (before the PAYMENT_PENDING idempotent branch),
  if `in.IdentityID == "" || order.IdentityID != in.IdentityID` return `domain.ErrOrderNotFound` (→ 404,
  does not reveal that the order exists). Empty identity can only happen when called without the handler.
- `handler.initiatePayment`: `p, ok := authx.PrincipalFromHeaders(r.Header)`; `!ok` → 401 problem+json
  before decoding the body; pass `p.ID` as `IdentityID`.
- Only caller is handler.go (reviewer verified). Tests to update for the new 401/ownership: handler_test.go
  (send valid X-Identity-Id UUID + X-Identity-Role), initiate_payment_test.go (owner fixture). Mocks
  `tests/demo/eventflow.http`, `tests/e2e/fixtures/api-mock.ts` talk to the gateway/stub → unaffected; demo.sh,
  k6, Postman, JMeter go through the gateway which sets the headers.

## 6. Order of work / checkpoints
1. Domain helper + its tests green. 2. Success-path check (memory, Postgres, handler 422). 3. Sandbox amount.
4. Failed-path guard. 5. Ownership. Commit after each step; fast gate (`go vet`, `golangci-lint`, unit tests of
payment, archlint) after each. Full gate: unit + integration (payment), `make lint-arch`, gofmt, coverage
of domain+app ≥ 70%, compare against `baseline.json`.

## 7. Rollback
Pure code change, no migration: `git revert` of the merge restores previous behaviour. Rollback check in step 7:
revert on a scratch branch, rebuild payment, rerun exploratory probes → old behaviour returns (proves the
tests detect the regression).

## 8. Risks
- A real gateway that omits amount would now be rejected → all three real adapters parse amount (checked).
- Free (0-cost) orders: 0 == 0 passes.
- Selenium UI-030 will fail until its TCR lands (forward `amount`) → tracked, not hidden.

## 9. Additions from plan review round 2 (APPROVE)
- §4(d): blocked upsert returns `pgx.ErrNoRows` → map to `AlreadyDone`.
- Memory repository FailedTx must also return `ErrOrderNotFound` for a missing order (parity with Postgres).
- Known gaps, out of scope: replay counters for AlreadyDone FAILED items; endless retry of inbox items for CANCELLED orders; no currency check (currency hard-coded VND).
