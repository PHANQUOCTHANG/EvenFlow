# EV-200 — Plan review

## Round 1 (clean-context reviewer, spec + plan + code) — verdict REVISE
| # | Sev | Finding | Resolution in plan v2 |
|---|---|---|---|
| 1 | blocker | Plan locked payments then orders in FailedTx; SuccessTx locks orders then payments → deadlock risk | v2 §4: lock order `orders → payments` in both; concurrency test SUCCESS ∥ FAILED with -race |
| 2 | major | Missing order: Postgres FailedTx never returns ErrOrderNotFound (FK fails, tx aborted, fallback swallowed → 500) | v2 §4: `ErrNoRows` on order lock → `ErrOrderNotFound` (inbox path); test |
| 3 | major | Upsert `ON CONFLICT DO UPDATE SET status='FAILED'` also overwrites SUCCEEDED; fallback UPDATE is dead code on an aborted tx | v2 §4: `ON CONFLICT ... DO UPDATE ... WHERE payments.status <> 'SUCCEEDED'`; remove fallback |
| 4 | major | Make check order explicit; PAID + wrong amount must be 200 no-op; ISSUED returns ErrOrderNotHeld → 500 today | v2 §2: explicit order; ISSUED treated like PAID (200 already processed) — spec AC-4b; tests |
| 5 | minor | Webhook handler lacks 422 for ErrAmountMismatch; ErrOrderNotHeld → 500 | v2 §2: 422; ErrOrderNotHeld → 409 |
| 6 | minor | 401 for missing/invalid principal affects handler/app tests and mocks | v2 §5: list of tests to update; owner fixture; non-owner on PAYMENT_PENDING test |
| 7 | minor | Redirect `amount` must not break URL assertions in web/e2e; inbox payload keeps amount | v2 §3: grep exact-URL assertions; inbox already stores amount_cents |

Verified true by reviewer: VNPay/MoMo/Stripe parse amount; reconcile passes order.TotalCents; replay keeps failed items; gateway route is Authenticated; only handler.go calls InitiatePayment.Execute; no archlint risk.

## Round 2 — verdict APPROVE
All 7 round-1 findings resolved. Remaining minor items, handled while coding:
1. Upsert `... WHERE payments.status <> 'SUCCEEDED' RETURNING id` returns no row when blocked → treat `pgx.ErrNoRows` as `AlreadyDone` (test).
2. Replay counts a FAILED item that came back `AlreadyDone` as Succeeded (counter only) — known debt, not in scope.
3. Inbox items for CANCELLED orders keep retrying as Failed (existing behaviour) — known debt.
4. Tests: AC-8 wrong stored amount stays unprocessed; memory-repo parity for FailedTx order-missing → ErrOrderNotFound; SuccessTx when a FAILED row for the same txn exists → succeeds.
5. Currency is hard-coded "VND" in process_webhook.go:151 — no currency check possible; recorded as known gap.
