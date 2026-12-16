# tests/report — Excel deliverables

`build_excel.py` builds the course workbooks from the test sources and run results.

| Output | Built from |
|---|---|
| `EventFlow_Testcase_API.xlsx` | `tests/postman/testcases.csv` + every newman JUnit XML under `tests/postman/` |
| `EventFlow_Testcase_UI.xlsx` | `tests/selenium/testcases.csv` + every pytest JUnit XML under `tests/selenium/` |
| `EventFlow_Performance.xlsx` | every CSV `.jtl` under `tests/jmeter/` (placeholder sheet if none) |
| `EventFlow_DefectLog.xlsx` | documented defects in the script + optional `tests/report/new_defects.csv` |

## Rebuild

From the repository root, after running the tests:

```
uvx --with openpyxl python tests/report/build_excel.py
```

Typical order:

1. Postman: `newman run ... --reporters cli,junit --reporter-junit-export tests/postman/results/newman.xml`
2. Selenium: `pytest ... --junitxml=tests/selenium/report/junit.xml`
3. JMeter: `jmeter -n -t tests/jmeter/<plan>.jmx -l tests/jmeter/results/results.jtl`
4. Run the command above. Commit the regenerated `.xlsx` files.

## How results are filled in

- Each CSV row becomes one row of an API/screen sheet. Rows are grouped into sheets by the `api_id` /
  `api` / `screen` / `group` column (or `method` + `path`); sections (yellow rows such as "Validate")
  come from a `section` / `category` column. Column names are matched loosely (case, spaces, `_` ignored).
- **Result**: a test case is `Passed` when every JUnit `<testcase>` whose `name` or `classname` contains
  its ID passed, `Failed` if any failed/errored, `Blocked` if skipped, `Not run` if none matches. So the
  test case ID (e.g. `API-QJ-001`, `TC_UI_001`) must appear in the Postman request name or pytest test name.
- **Excution** defaults to `Automation`; a CSV `execution` column overrides it. **Owner** stays blank
  unless the CSV has an `owner` column.
- The summary block (row 8) and the "Test Report" sheet use `COUNTIF`/`SUM` formulas over the Result
  and Excution columns, so editing a result by hand in Excel updates the totals. Progress = Passed / Total.
  Each API sheet keeps ~50 spare rows inside the counted range for cases added by hand.

## Defect log

Pre-filled only with real defects that are documented in the repository and fixed on `develop`, each
citing its source (file + finding ID, PR/commit):

- `DEF-001`–`DEF-009`: `docs/kiem-thu/defect-log.md`.
- `DEF-010`–`DEF-012`: `docs/workflow/business-bugs/fix-report.md` (PR #30, #31).
- `DEF-013`–`DEF-023`: `docs/workflow/ops-warroom/findings-*.json` (PR #99).
- `DEF-024`–`DEF-027`: `docs/workflow/gateway-trusted-proxy/findings-*.json` (PR #100).

Unmerged or unfixed items (ai-anthropic PR #101, antibot breaker branch, deferred findings) are listed on
the "Excluded" sheet, not in the log.

New defects from the Postman/Selenium/JMeter runs: copy the header of `new_defects.example.csv` to
`new_defects.csv`, add one row per defect (column names = the Vietnamese headers of the log; `Bug ID`
and `Trạng thái` may be left empty — they default to the next `DEF-nnn` and `New`), then rebuild.

## UI/E2E, unit, integration and JMeter workbook (course sheet format)

`build_ui_workbook.py` builds `EventFlow_Testcase_UI_E2E.xlsx` in the layout of the course reference
sheet: a "Report" sheet (per-sheet formulas over each sheet's `C4:C11` / `G8:G10`, Total row,
Status Testing, Progress), one test-case sheet per screen/module (RESULT / EXCUTION / type blocks with
`COUNTIF`, table header on rows 13–14, data from row 15) and "Template  Mẫu". The API workbook stays
in the `mau_API` format from `build_excel.py`.

| Sheet | Source of cases | Source of results |
|---|---|---|
| `UI-WAIT`, `UI-HOLD`, `UI-ASSIST`, `UI-E2E`, `UI-OPS` | `tests/selenium/testcases.csv` | `tests/selenium/report/junit.xml` |
| `PW-<spec>` | `tests/e2e/specs/*.spec.ts` | `tests/report/raw/playwright-junit.xml` |
| `UNIT-WEB` | vitest run | `raw/unit-web-junit.xml` (+ `raw/unit-web-coverage-summary.json`) |
| `UNIT-GO-<module>` | `go test -json` | `raw/unit-go-<module>.json` |
| `UNIT-AI` | pytest | `raw/unit-ai-junit.xml` |
| `INT-GO-<module>`, `INT-AI` | tests in `//go:build integration` files / `-m integration` | `raw/integration-*.json/xml` |
| `PERF-JMETER`, `PERF-SUMMARY` | samplers + assertions of `tests/jmeter/EventFlow-OnSale.jmx` | `tests/jmeter/results/results.jtl` |

A case with no matching result is `Not run`; JUnit `skipped` / go `skip` is `Blocked`. Selenium tests
marked `@pytest.mark.stubbed` get the remark "Giả lập backend (stub)".

Produce the raw outputs one suite at a time (keeps memory low), then rebuild:

```
# Go unit (each module: libs/go, services/{gateway,identity,event,waitingroom,ticketing,payment,notification,antibot})
cd services/gateway && go test -p 1 -count=1 -json ./... > ../../tests/report/raw/unit-go-gateway.json
# Go integration (Docker running, testcontainers)
cd services/ticketing && go test -p 1 -count=1 -tags integration -json ./... > ../../tests/report/raw/integration-go-ticketing.json
# web
cd apps/web && npx vitest run --pool=forks --poolOptions.forks.maxForks=2 --reporter=junit --outputFile=../../tests/report/raw/unit-web-junit.xml
# ai-worker
cd services/ai-worker && uv run pytest -q --junitxml=../../tests/report/raw/unit-ai-junit.xml
cd services/ai-worker && uv run pytest -q -m integration --junitxml=../../tests/report/raw/integration-ai-junit.xml

uvx --with openpyxl python tests/report/build_ui_workbook.py
```

Notes: on Docker Desktop for Windows set `TESTCONTAINERS_RYUK_DISABLED=true` for the integration runs
(the Ryuk reaper never reports "Started" there, so every container start times out), and remove the
leftover containers afterwards (`docker ps -aq --filter label=org.testcontainers=true | xargs docker rm -f`).
Playwright (`tests/e2e`) needs ports 3000 and 8080 for its own Next build and stub API, so it cannot run
while the docker compose stack is up; its sheets stay `Not run` until `raw/playwright-junit.xml` exists
(`cd tests/e2e && npx playwright test --workers=1 --reporter=junit > ../report/raw/playwright-junit.xml`).
