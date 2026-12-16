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
