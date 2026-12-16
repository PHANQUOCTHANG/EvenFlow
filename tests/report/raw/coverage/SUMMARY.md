# Unit-test code coverage (measured 2026-12-16, commit cfaae11)

Unit tests only (no `-tags integration`, ai-worker with the default `-m 'not integration'`).
Target for the course report: 90 %. Go was run with `GOMAXPROCS=2`, `-p 1`.

| Module | Statements covered / total (%) | domain+app % | Command |
|---|---|---|---|
| web (apps/web, Vitest) | lines 12119/12651 (95.79 %); functions 92.65 %; branches 91.89 % | n/a | taken from `../unit-web-coverage-summary.json` (earlier run) |
| libs/go | 1241/1563 (79.4 %) | n/a (library, no internal/domain or internal/app) | `go test -p 1 -covermode=atomic -coverprofile=libs-go.cover ./...` |
| services/gateway | 444/488 (91.0 %) | n/a (no internal/domain or internal/app) | same, `gateway.cover` |
| services/identity | 604/1228 (49.2 %) | 77.3 % | same, `identity.cover` |
| services/event | 1441/2627 (54.9 %) | 82.1 % | same, `event.cover` |
| services/waitingroom | 719/1207 (59.6 %) | 98.1 % | same, `waitingroom.cover` |
| services/ticketing | 976/2176 (44.9 %) | 88.7 % | same, `ticketing.cover` |
| services/payment | 1615/2759 (58.5 %) | 76.7 % | same, `payment.cover` |
| services/notification | 570/853 (66.8 %) | 84.6 % | same, `notification.cover` |
| services/antibot | 144/472 (30.5 %) | 78.7 % | same, `antibot.cover` |
| Go total (9 modules) | 7754/13373 (58.0 %) | 2215/2663 (83.2 %) | sum of the profiles above |
| services/ai-worker (pytest-cov) | 2176/2464 (88.3 %) | app/domain 28/28 (100 %) | `uv run --with pytest-cov pytest -q --cov=app --cov-report=term --cov-report=xml:ai-worker-coverage.xml` |

- Total % = `go tool cover -func=<module>.cover | tail -1` (files `<module>.func.txt`); test output in `<module>.test.txt`.
- domain+app % = `.github/scripts/check-domain-coverage.sh services/<svc> 0` (the CI gate: only packages matching
  `/internal/(domain|app)`); output in `domain-app.txt`. The same numbers are reproduced from the full profiles in
  `packages.txt` (per-package breakdown).
- The Go totals are low mainly because `cmd/server`, `cmd/worker` and the `adapter/postgres`, `adapter/redis`,
  `adapter/mq` packages have no unit tests: they are exercised by the integration suite (`-tags integration`,
  testcontainers), whose coverage is not included here.
- Known failing tests are still failing in this run; coverage is computed from the same run (go writes the profile
  for a failing package too):
  - DEF-UT-002: `libs/go/redisx` `TestScriptSet_Run_EvalShaFallbackAndMissingScript` (libs-go exit=1).
  - DEF-UT-003: ai-worker, 3 failed / 322 passed (`test_anomaly_consumer_parse_validation_errors`,
    `test_moderation_handler_malformed_body_is_permanent_error`, `test_report_handler_invalid_json_payload_is_permanent_error`).
- Reaches 90 %: web (lines, functions, branches), gateway (total), waitingroom (domain+app), ai-worker app/domain.
  Below 90 %: libs/go, every other Go service (total and domain+app; ticketing domain+app 88.7 % is closest), ai-worker total 88.3 %.
