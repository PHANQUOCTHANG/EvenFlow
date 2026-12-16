# EV-200 — Test change requests

The approved spec changes two contracts, so existing tests that relied on the old contract were updated.
No assertion was removed or weakened; only the missing input was added.

| File | Test(s) | Change | Reason (spec) |
|---|---|---|---|
| app/initiate_payment_test.go | all InitiatePayment tests | order fixtures and inputs get `IdentityID: "usr-1"` (caller is the owner) | AC-6: only the owner may initiate |
| adapter/http/handler_test.go | InitiatePayment handler tests, idempotency test | requests get gateway identity headers via `withBuyer(req)` | AC-7: missing identity → 401 |
| app/process_webhook_test.go | TestProcessWebhook_ExactlyOnce_Concurrent100 | webhook params add `"amount": "250000"` (= order total) | AC-1/AC-3: amount must match |
| adapter/http/handler_test.go | TestHandler_Webhook_ExactlyOnce_HTTP100Concurrent | webhook body adds `"amount":"200000"` (= order total) | AC-1/AC-3 |

Outside this repo branch: Selenium UI-030 (`tests/selenium/pages/result_page.py` on feature/testing-report) must forward
`amount` from the sandbox redirect URL (now present) to the webhook — TCR to apply on that branch after merge.
