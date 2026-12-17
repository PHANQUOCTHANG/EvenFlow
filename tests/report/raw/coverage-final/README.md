# Final coverage (develop 325e28e, same product code as e4375dd, 2026-12-17)

- `SUMMARY.txt`: per module, the unit+integration run status and the unit-only total; then domain+app per service
  (`.github/scripts/check-domain-coverage.sh services/<svc> 0`).
- Unit only: `go test -p 1 -count=1 -covermode=atomic -json ./...` (GOMAXPROCS=2); gateway has no integration tests, so its unit+integration file is the unit profile.
- Unit + integration: `go test -tags=integration -p 1 -count=1 -covermode=atomic -coverpkg=./... ./...` with
  testcontainers (Postgres/Redis/RabbitMQ). Ticketing includes `TestNoOversell`, which fails on Windows (CI-only, see ../RERUN-2026-12-17.md); its profile is still written.
- `<module>.packages.txt`: per-package breakdown produced by `pkgcov.py`, which merges the blocks repeated by each test
  binary (taking the max hit count) before summing — `go tool cover -func` on the raw multi-binary profile would count
  them several times.
- "Mã sản phẩm" in the workbook = all packages except `cmd/*` (process wiring, `main`) and test-support code
  (`libs/go/testx`, `services/ticketing/test/*`).
- The raw `.cover` profiles (~7 MB) are not committed; rerun the commands above to regenerate them.
