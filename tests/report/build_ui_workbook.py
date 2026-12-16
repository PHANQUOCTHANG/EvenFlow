"""Build tests/report/EventFlow_Testcase_UI_E2E.xlsx in the course sheet format.

Layout and styling follow the reference test-report workbook (sheet "Report", one sheet per
screen with the RESULT / EXCUTION / type blocks and the 11-column test-case table, and
"Template  Mau"). Every Testing result comes from a real run output file; a case with no
matching result is "Not run". Inputs (all optional, missing = Not run):

  tests/selenium/testcases.csv + tests/selenium/report/junit.xml      -> UI-* sheets
  tests/e2e/specs/*.spec.ts + tests/report/raw/playwright/junit.xml    -> PW-* sheets
  tests/report/raw/unit-go-<module>.json        (go test -json)        -> UNIT-GO-* sheets
  tests/report/raw/unit-web-junit.xml           (vitest junit)         -> UNIT-WEB
  tests/report/raw/unit-ai-junit.xml            (pytest junit)         -> UNIT-AI
  tests/report/raw/integration-go-<module>.json (go test -tags integration -json) -> INT-GO-*
  tests/report/raw/integration-ai-junit.xml     (pytest -m integration) -> INT-AI
  tests/jmeter/EventFlow-OnSale.jmx + tests/jmeter/results/results.jtl -> PERF-JMETER, PERF-SUMMARY
  tests/report/raw/coverage/ (+ unit-web-coverage-summary.json)        -> COVERAGE

Run from the repository root:  uvx --with openpyxl python tests/report/build_ui_workbook.py
"""
from __future__ import annotations

import csv
import json
import re
import xml.etree.ElementTree as ET
from collections import OrderedDict, defaultdict
from pathlib import Path

from openpyxl import Workbook
from openpyxl.formatting.rule import FormulaRule
from openpyxl.styles import Alignment, Border, Font, PatternFill, Side
from openpyxl.worksheet.datavalidation import DataValidation

ROOT = Path(__file__).resolve().parents[2]
RAW = ROOT / "tests" / "report" / "raw"
OUT = ROOT / "tests" / "report" / "EventFlow_Testcase_UI_E2E.xlsx"

# ---------------------------------------------------------------- styles (copied from the reference)
FONT = "Times New Roman"
HEAD_FILL = PatternFill("solid", fgColor="FFCFE2F3")
WHITE_FILL = PatternFill("solid", fgColor="FFFFFFFF")
TOT_RESULT = PatternFill("solid", fgColor="FFD9EAD3")
TOT_EXEC = PatternFill("solid", fgColor="FFFCE5CD")
TOT_TYPE = PatternFill("solid", fgColor="FFFFF2CC")
THIN = Side(style="thin", color="FF000000")
BORDER = Border(left=THIN, right=THIN, top=THIN, bottom=THIN)
F_N = Font(name=FONT, size=12)
F_B = Font(name=FONT, size=12, bold=True)
F_B_BLACK = Font(name=FONT, size=12, bold=True, color="FF000000")
F_LINK = Font(name=FONT, size=12, color="FF0000FF")
F_TITLE = Font(name=FONT, size=18, bold=True, color="FF0000FF")
F_REPORT_TITLE = Font(name=FONT, size=16, bold=True)
A_CENTER = Alignment(horizontal="center", vertical="center", wrap_text=True)
A_LEFT = Alignment(horizontal="left", vertical="center")
A_WRAP = Alignment(vertical="top", wrap_text=True)
A_WRAP_C = Alignment(horizontal="center", vertical="top", wrap_text=True)
CASE_WIDTHS = {"A": 13.25, "B": 20.13, "C": 16.88, "D": 13.0, "E": 24.25, "F": 32.13, "G": 31.0,
               "H": 33.88, "I": 18.0, "J": 15.75, "K": 17.75}
PASS_FILL = PatternFill("solid", fgColor="FFB7E1CD")
FAIL_FILL = PatternFill("solid", fgColor="FFF4CCCC")
BLOCK_FILL = PatternFill("solid", fgColor="FFFFF2CC")

EXPECT_UNIT = "Test pass (assert trong mã)"
STUB_REMARK = "Giả lập backend (stub)"
VALIDATE_RE = re.compile(
    r"invalid|reject|error|err[A-Z_]|boundary|bound|malformed|missing|bad|deny|denied|forbid|unauthori|"
    r"exceed|limit|overflow|negative|empty|expired|conflict|refus|wrong|mismatch|tamper|"
    r"không hợp lệ|khong hop le|tu choi|từ chối|loi|lỗi|bien|biên|vuot|vượt",
    re.I,
)


def cell(ws, ref, value=None, font=F_N, fill=None, align=None, border=True, fmt=None):
    c = ws[ref]
    if value is not None:
        c.value = value
    c.font = font
    if fill is not None:
        c.fill = fill
    if align is not None:
        c.alignment = align
    if border:
        c.border = BORDER
    if fmt:
        c.number_format = fmt
    return c


def classify(text: str) -> str:
    return "Validate" if VALIDATE_RE.search(text or "") else "Function"


def humanise(name: str) -> str:
    """TestHoldExpires_ReturnsGone/sub_case -> 'Hold expires - returns gone / sub case'."""
    parts = []
    for i, seg in enumerate(name.split("/")):
        if i == 0 and seg.startswith("Test"):
            seg = seg[4:]
        seg = seg.lstrip("_")
        seg = re.sub(r"(?<=[a-z0-9])(?=[A-Z])", " ", seg)
        seg = seg.replace("__", " - ").replace("_", " ").strip()
        if seg and seg[0].isupper() and len(seg) > 1 and not seg[:2].isupper():
            seg = seg[0] + seg[1:].lower() if " " in seg else seg
        parts.append(seg)
    return " / ".join(p for p in parts if p)


def shorten(text: str, n: int = 400) -> str:
    text = re.sub(r"\s+\n", "\n", (text or "").strip())
    return text if len(text) <= n else text[: n - 3] + "..."


# ---------------------------------------------------------------- case sheet (SR_001 layout)
class CaseSheet:
    def __init__(self, key, screen, rows, note=None):
        self.key, self.screen, self.rows, self.note = key, screen, rows, note


def write_case_sheet(wb, cs: CaseSheet):
    ws = wb.create_sheet(cs.key)
    n = len(cs.rows)
    end = max(1108, 15 + n + 50)
    for col, w in CASE_WIDTHS.items():
        ws.column_dimensions[col].width = w
    ws["A1"].value = "F"
    ws["A1"].font = F_N
    ws["A1"].alignment = Alignment(horizontal="center")
    ws["A2"].value = f"{cs.key}/{cs.screen}"
    ws["A2"].font = F_TITLE
    ws["A2"].alignment = A_LEFT
    if cs.note:
        ws["F2"].value = cs.note
        ws["F2"].font = Font(name=FONT, size=11, italic=True, color="FF666666")
    for r in range(4, 12):
        ws.row_dimensions[r].height = 24.75
    ws.row_dimensions[13].height = 26.25
    ws.row_dimensions[14].height = 27.0
    rng = lambda col: f"{col}15:{col}{end}"  # noqa: E731
    # RESULT block
    ws.merge_cells("A4:A7")
    cell(ws, "A4", "RESULT", F_B_BLACK, HEAD_FILL, A_LEFT)
    for r, (label, formula) in enumerate([
        ("PASSED", f'=COUNTIF({rng("I")},"PASSED")'),
        ("FAILED", f'=COUNTIF({rng("I")},"FAILED")'),
        ("BLOCKED", f'=COUNTIF({rng("I")},"BLOCKED")'),
        ("NOT RUN", "=C11-SUM(C4:D6)"),
    ], start=4):
        cell(ws, f"A{r}", None, F_B_BLACK, HEAD_FILL, A_LEFT)
        cell(ws, f"B{r}", label, F_B_BLACK, HEAD_FILL, A_LEFT)
        ws.merge_cells(f"C{r}:D{r}")
        cell(ws, f"C{r}", formula, F_N, None, Alignment(horizontal="center"))
        cell(ws, f"D{r}")
    # EXCUTION block
    ws.merge_cells("A8:A10")
    cell(ws, "A8", "EXCUTION", F_B_BLACK, HEAD_FILL, A_LEFT)
    for r, (label, key) in enumerate([("AUTOMATION", "Automation"), ("MANUAL", "Manual"), ("N/A", "N/A")], start=8):
        cell(ws, f"A{r}", None, F_B_BLACK, HEAD_FILL, A_LEFT)
        cell(ws, f"B{r}", label, F_B_BLACK, HEAD_FILL, A_LEFT)
        ws.merge_cells(f"C{r}:D{r}")
        cell(ws, f"C{r}", f'=COUNTIF({rng("J")},"{key}")', F_N, None, Alignment(horizontal="center"))
        cell(ws, f"D{r}")
    ws.merge_cells("A11:B11")
    cell(ws, "A11", "Number of Testcase", F_B, HEAD_FILL, A_LEFT)
    cell(ws, "B11", None, F_B, HEAD_FILL)
    ws.merge_cells("C11:D11")
    cell(ws, "C11", f"=COUNTA($H15:$H{end})", F_N, None, Alignment(horizontal="center"))
    cell(ws, "D11")
    # type block
    for r, label in enumerate(["UI", "FUNCTION", "VALIDATE"], start=8):
        cell(ws, f"F{r}", label, F_B, HEAD_FILL)
        cell(ws, f"G{r}", f'=COUNTIF({rng("D")},"{label}")', F_N, None, Alignment(horizontal="center"))
    cell(ws, "F11", "TOTAL", F_B, HEAD_FILL)
    cell(ws, "G11", "=SUM(G8:G10)", F_N, None, Alignment(horizontal="center"))
    # table header
    heads = ["No.", "Main Category", "Sub Category", "Type", "Pre-Conditions", "Test Descriptions", "Steps",
             "Expected Result"]
    for i, h in enumerate(heads):
        col = "ABCDEFGH"[i]
        ws.merge_cells(f"{col}13:{col}14")
        cell(ws, f"{col}13", h, F_B, HEAD_FILL, A_CENTER)
        cell(ws, f"{col}14", None, F_B, HEAD_FILL, A_CENTER)
    ws.merge_cells("I13:J13")
    cell(ws, "I13", "Testing result", F_B, HEAD_FILL, A_CENTER)
    cell(ws, "J13", None, F_B, HEAD_FILL, A_CENTER)
    cell(ws, "I14", "Chrome", F_B, HEAD_FILL, A_CENTER)
    cell(ws, "J14", "Excution", F_B, HEAD_FILL, A_CENTER)
    ws.merge_cells("K13:K14")
    cell(ws, "K13", "Remarks", F_B, HEAD_FILL, A_CENTER)
    cell(ws, "K14", None, F_B, HEAD_FILL, A_CENTER)
    # rows (direct cell writes; fast enough for thousands of rows)
    keys = ["no", "main", "sub", "type", "pre", "desc", "steps", "expected", "result", "exec", "remarks"]
    for i, row in enumerate(cs.rows):
        r = 15 + i
        for j, k in enumerate(keys):
            c = ws.cell(row=r, column=j + 1, value=row.get(k) or None)
            c.font = F_N
            c.border = BORDER
            c.alignment = A_WRAP_C if j in (0, 8, 9) else A_WRAP
    # validations + conditional formatting as in the reference
    for sqref, values in ((rng("D"), "Function,UI,Validate"), (rng("I"), "Passed,Failed,Blocked,Not run"),
                          (rng("J"), "Automation,Manual,N/A")):
        dv = DataValidation(type="list", formula1=f'"{values}"', allow_blank=True)
        dv.add(sqref)
        ws.add_data_validation(dv)
    ws.conditional_formatting.add(rng("I"), FormulaRule(formula=['UPPER(TRIM(I15))="PASSED"'], fill=PASS_FILL))
    ws.conditional_formatting.add(rng("I"), FormulaRule(formula=['UPPER(TRIM(I15))="FAILED"'], fill=FAIL_FILL))
    ws.conditional_formatting.add(rng("I"), FormulaRule(formula=['UPPER(TRIM(I15))="BLOCKED"'], fill=BLOCK_FILL))
    ws.freeze_panes = "A15"
    if n:
        ws.auto_filter.ref = f"A14:K{14 + n}"
    return ws


# ---------------------------------------------------------------- Report sheet
def write_report(wb, sheets):
    ws = wb.create_sheet("Report", 0)
    for col, w in {"A": 7.5, "B": 22.0, "C": 34.0, "D": 14.25, "O": 16.75, "P": 17.0, "Q": 30.0}.items():
        ws.column_dimensions[col].width = w
    for col in "EFGHIJKLMN":
        ws.column_dimensions[col].width = 11.5
    ws["A1"].value = "TEST REPORT"
    ws["A1"].font = F_REPORT_TITLE
    ws["A1"].alignment = A_LEFT
    ws["A2"].value = "EventFlow — UI/E2E (Selenium, Playwright), Unit, Integration, Performance (JMeter)"
    ws["A2"].font = Font(name=FONT, size=11, italic=True)
    for m in ["A3:A5", "B3:B5", "C3:C5", "D3:D5", "E3:H3", "E4:H4", "I3:K4", "L3:N4", "O3:O5", "P3:P5", "Q3:Q5"]:
        ws.merge_cells(m)
    for r in range(3, 6):
        for col in "ABCDEFGHIJKLMNOPQ":
            cell(ws, f"{col}{r}", None, F_B, HEAD_FILL, A_CENTER)
    for ref, v in {"A3": "No.", "B3": "Sheet name", "C3": "Screen", "D3": "Total Testcase", "E3": "Testing Result",
                   "E4": "Chrome", "I3": "Excution", "L3": "Type", "O3": "Status Testing", "P3": "Progress",
                   "Q3": "Remarks", "E5": "Passed", "F5": "Failed", "G5": "Blocked", "H5": "Not run",
                   "I5": "Automation", "J5": "Manual", "K5": "N/A", "L5": "UI", "M5": "Function",
                   "N5": "Validate"}.items():
        ws[ref].value = v
    ws.row_dimensions[4].height = 21.75
    ws.row_dimensions[5].height = 25.5
    first = 6
    for i, cs in enumerate(sheets):
        r = first + i
        ws.row_dimensions[r].height = 29.25
        q = "'" + cs.key.replace("'", "''") + "'"
        vals = {"A": i + 1, "B": cs.key, "C": cs.screen, "D": f"={q}!C11", "E": f"={q}!C4", "F": f"={q}!C5",
                "G": f"={q}!C6", "H": f"={q}!C7", "I": f"={q}!C8", "J": f"={q}!C9", "K": f"={q}!C10",
                "L": f"={q}!G8", "M": f"={q}!G9", "N": f"={q}!G10",
                "O": f'=IF(D{r}=0,"To do",IF(E{r}+F{r}+G{r}=0,"To do",IF(H{r}=0,"Test Done","Testing")))',
                "P": f"=IFERROR(E{r}/D{r},0)", "Q": cs.note or None}
        for col, v in vals.items():
            align = A_CENTER if col not in "BCQ" else Alignment(vertical="center", wrap_text=True)
            c = cell(ws, f"{col}{r}", v, F_LINK if col == "B" else F_N, None, align,
                     fmt="0.00%" if col == "P" else None)
            if col == "B":
                c.hyperlink = f"#{q}!A1"
    last = first + len(sheets) - 1
    t = last + 1
    cell(ws, f"A{t}", None, F_B, WHITE_FILL)
    cell(ws, f"B{t}", None, F_B, WHITE_FILL)
    cell(ws, f"C{t}", "Total", F_B, WHITE_FILL, A_CENTER)
    cell(ws, f"D{t}", f"=SUM(D{first}:D{last})", F_B, WHITE_FILL, A_CENTER)
    for col, fill in zip("EFGHIJKLMN", [TOT_RESULT] * 4 + [TOT_EXEC] * 3 + [TOT_TYPE] * 3):
        cell(ws, f"{col}{t}", f"=SUM({col}{first}:{col}{last})", F_B, fill, A_CENTER)
    cell(ws, f"O{t}", None, F_B, WHITE_FILL)
    cell(ws, f"P{t}", f"=IFERROR(E{t}/D{t},0)", F_B, WHITE_FILL, A_CENTER, fmt="0.00%")
    cell(ws, f"Q{t}", None, F_B, WHITE_FILL)
    for col in "IJKLMN":
        c = ws[f"{col}{t + 1}"]
        c.value = f"=IFERROR({col}{t}/D{t},0)"
        c.number_format = "0.00%"
        c.font = F_N
        c.alignment = Alignment(horizontal="center")
    dv = DataValidation(type="list", formula1='"To do,Writing TC,Review TC,Ready For Test,Testing,Test Done"',
                        allow_blank=True)
    dv.add(f"O{first}:O{last}")
    ws.add_data_validation(dv)
    ws.freeze_panes = "E1"


def write_template(wb):
    ws = wb.create_sheet("Template  Mẫu")
    for col, w in {"A": 13.25, "B": 20.13, "C": 16.88, "D": 24.25, "E": 32.13, "F": 31.0, "G": 33.88,
                   "H": 18.0, "I": 15.75, "J": 17.75}.items():
        ws.column_dimensions[col].width = w
    ws["A2"].value = "ID/Screen name"
    ws["A2"].font = F_TITLE
    for r, (label, f) in enumerate([("PASSED", '=COUNTIF(H14:H1000,"PASSED")'),
                                    ("FAILED", '=COUNTIF(H14:H1000,"FAILED")'),
                                    ("PENDING", '=COUNTIF(H14:H1000,"PENDING")'),
                                    ("NOT RUN", "=C10-SUM(C4:D6)"),
                                    ("AUTOMATION", '=COUNTIF(I14:I1000,"Automation")'),
                                    ("MANUAL", '=COUNTIF(I14:I1000,"MANUAL")'),
                                    ("Number of Testcase", "=COUNTA($G14:$G1000)")], start=4):
        ws.merge_cells(f"A{r}:B{r}")
        ws.merge_cells(f"C{r}:D{r}")
        cell(ws, f"A{r}", label, F_B_BLACK, HEAD_FILL, A_LEFT)
        cell(ws, f"B{r}", None, F_B_BLACK, HEAD_FILL)
        cell(ws, f"C{r}", f, F_N, None, Alignment(horizontal="center"))
        cell(ws, f"D{r}")
    for i, h in enumerate(["No.", "Main Category", "Sub Category", "Pre-Conditions", "Test Descriptions", "Steps",
                           "Expected Result"]):
        col = "ABCDEFG"[i]
        ws.merge_cells(f"{col}12:{col}13")
        cell(ws, f"{col}12", h, F_B, HEAD_FILL, A_CENTER)
        cell(ws, f"{col}13", None, F_B, HEAD_FILL, A_CENTER)
    ws.merge_cells("H12:I12")
    cell(ws, "H12", "Testing result", F_B, HEAD_FILL, A_CENTER)
    cell(ws, "I12", None, F_B, HEAD_FILL, A_CENTER)
    cell(ws, "H13", "Chrome", F_B, HEAD_FILL, A_CENTER)
    cell(ws, "I13", "Excution", F_B, HEAD_FILL, A_CENTER)
    ws.merge_cells("J12:J13")
    cell(ws, "J12", "Remarks", F_B, HEAD_FILL, A_CENTER)
    cell(ws, "J13", None, F_B, HEAD_FILL, A_CENTER)
    for r in range(14, 24):
        for col in "ABCDEFGHIJ":
            cell(ws, f"{col}{r}", None, F_N, None, A_WRAP)


# ---------------------------------------------------------------- result readers
def junit_cases(path: Path):
    """Yield (classname, name, status, message, time) from a JUnit XML (pytest / vitest / playwright)."""
    if not path.exists():
        return []
    out = []
    for tc in ET.parse(path).getroot().iter("testcase"):
        status, msg = "Passed", ""
        for tag, st in (("failure", "Failed"), ("error", "Failed"), ("skipped", "Blocked")):
            el = tc.find(tag)
            if el is not None:
                status = st
                msg = (el.get("message") or "") + "\n" + (el.text or "")
                break
        out.append((tc.get("classname") or "", tc.get("name") or "", status, msg.strip(), tc.get("time") or ""))
    return out


def go_results(path: Path):
    """Parse `go test -json`. Returns (tests, pkg_failures).

    tests: OrderedDict[(pkg, test)] -> {status, elapsed, output}; only leaf tests (subtests replace parents).
    pkg_failures: {pkg: output} for packages that failed without any failing test (build/setup errors).
    """
    tests: "OrderedDict[tuple, dict]" = OrderedDict()
    pkg_out = defaultdict(list)
    pkg_status = {}
    if not path.exists():
        return None, None
    for line in path.read_text(encoding="utf-8", errors="replace").splitlines():
        if not line.startswith("{"):
            continue
        try:
            ev = json.loads(line)
        except json.JSONDecodeError:
            continue
        act = ev.get("Action")
        pkg = ev.get("Package") or ev.get("ImportPath") or ""
        t = ev.get("Test")
        if act in ("build-output",):
            pkg_out[pkg.split(" ")[0]].append(ev.get("Output", ""))
            continue
        if act == "build-fail":
            pkg_status[pkg.split(" ")[0]] = "fail"
            continue
        if t:
            d = tests.setdefault((pkg, t), {"status": None, "elapsed": None, "output": []})
            if act == "output":
                if len(d["output"]) < 60:
                    d["output"].append(ev.get("Output", ""))
            elif act in ("pass", "fail", "skip"):
                d["status"] = act
                d["elapsed"] = ev.get("Elapsed")
        else:
            if act == "output":
                if len(pkg_out[pkg]) < 80:
                    pkg_out[pkg].append(ev.get("Output", ""))
            elif act in ("pass", "fail", "skip"):
                pkg_status[pkg] = act
    names = defaultdict(set)
    for pkg, t in tests:
        names[pkg].add(t)
    leaf = OrderedDict()
    for (pkg, t), d in tests.items():
        if any(o.startswith(t + "/") for o in names[pkg]):
            continue
        leaf[(pkg, t)] = d
    failing_pkgs = {pkg for (pkg, _t), d in leaf.items() if d["status"] == "fail"}
    pkg_fail = {p: "".join(pkg_out.get(p, [])) for p, s in pkg_status.items() if s == "fail" and p not in failing_pkgs}
    return leaf, pkg_fail


def go_status(st):
    return {"pass": "Passed", "fail": "Failed", "skip": "Blocked"}.get(st, "Not run")


def failure_text(lines):
    keep = [ln.rstrip() for ln in lines if ln.strip() and not ln.startswith(("=== RUN", "=== PAUSE", "=== CONT",
                                                                              "--- PASS", "--- FAIL", "--- SKIP"))]
    return shorten("\n".join(keep), 350)


DOCKER_START_RE = re.compile(r"docker|testcontainers|pull access|Cannot connect to the Docker|"
                             r"failed to start container|rootless Docker not found", re.I)


# ---------------------------------------------------------------- 1) UI (Selenium) sheets
UI_SCREENS = OrderedDict([
    ("Phòng chờ ảo", ("UI-WAIT", "Phòng chờ ảo")),
    ("Chọn vé & Giữ chỗ", ("UI-HOLD", "Chọn vé & Giữ chỗ 10 phút")),
    ("Trợ lý ảo", ("UI-ASSIST", "Trợ lý ảo")),
    ("E2E mua vé", ("UI-E2E", "E2E mua vé")),
    ("War room vận hành", ("UI-OPS", "Ops war room")),
])
UI_TYPE_UI = {"UI-003", "UI-012", "UI-020", "UI-024"}


def ui_sheets():
    csv_path = ROOT / "tests" / "selenium" / "testcases.csv"
    junit = ROOT / "tests" / "selenium" / "report" / "junit.xml"
    results = {}
    for cls, name, st, msg, tm in junit_cases(junit):
        m = re.search(r"UI_(\d{3})", name)
        if m:
            results[f"UI-{m.group(1)}"] = (st, msg, tm)
    stubbed = set()
    for py in (ROOT / "tests" / "selenium" / "tests").glob("test_*.py"):
        src = py.read_text(encoding="utf-8")
        for m in re.finditer(r"((?:@pytest\.mark\.\w+\s*\n)+)def test_UI_(\d{3})", src):
            if "stubbed" in m.group(1):
                stubbed.add(f"UI-{m.group(2)}")
    groups = OrderedDict((k, []) for k in UI_SCREENS)
    for r in csv.DictReader(open(csv_path, encoding="utf-8-sig")):
        tid = r["ID"].strip()
        tech = r.get("Technique", "")
        if tid in UI_TYPE_UI:
            typ = "UI"
        elif re.search(r"BVA|không hợp lệ|Decision", tech):
            typ = "Validate"
        else:
            typ = "Function"
        st, msg, tm = results.get(tid, ("Not run", "", ""))
        remarks = []
        if tid in stubbed:
            remarks.append(STUB_REMARK)
        remarks.append(f"Kỹ thuật: {tech}")
        if r.get("Test data"):
            remarks.append(f"Dữ liệu: {r['Test data']}")
        if st == "Failed" and msg:
            remarks.append("Lỗi: " + shorten(msg, 250))
        steps = re.sub(r"\s+(?=\d+\.\s)", "\n", r["Steps"].strip())
        groups.setdefault(r["Screen"].strip(), []).append({
            "no": tid, "main": r["Screen"].strip(), "sub": r["Testcase name"].strip(), "type": typ,
            "pre": r["Precondition"].strip(), "desc": r["Testcase name"].strip(), "steps": steps,
            "expected": r["Expected result"].strip(), "result": st, "exec": "Automation",
            "remarks": "\n".join(remarks)})
    note = None if junit.exists() else "Chưa có tests/selenium/report/junit.xml → Not run"
    out = []
    for screen, rows in groups.items():
        key, title = UI_SCREENS.get(screen, (f"UI-{screen[:20]}", screen))
        out.append(CaseSheet(key, title, rows, note))
    return out


# ---------------------------------------------------------------- Playwright sheets
PW_REASON = ("Not run: cấu hình Playwright cần cổng :3000 (Next build với NEXT_PUBLIC_API_BASE giả lập) và :8080 "
             "(fixtures/stub-api.mjs); hai cổng đang do stack docker thật chiếm nên không chạy được ở chế độ "
             "backend giả lập.")


PW_JUNIT = RAW / "playwright" / "junit.xml"
PW_NOTE = ("Kết quả từ tests/report/raw/playwright/junit.xml (Playwright 1.49.1, Chrome headless, workers=1, "
           "web production build :3000); backend giả lập (page.route + stub API :8080)")
# Failed tests triaged in tests/report/new_defects.csv: substring of the test title -> (short reason, defect id)
PW_TRIAGE = [
    ("organizer workspace (/events, /events/new, /sales)",
     "axe color-contrast (serious) trên .text-fg-inverse ở /organizer/events (class không có trong token)", "DEF-UI-003"),
    ("validates invalid identifier client-side",
     "axe color-contrast (serious) trên .text-red-500 (thông báo lỗi 12.5px)", "DEF-UI-004"),
    ("bi chuyen ve /unauthorized 403",
     "h1 \"403 - Quyền truy cập bị từ chối\" hidden: thẻ max-w-md = 16px (--spacing-md)", "DEF-UI-005"),
    ("no horizontal scroll at",
     "dừng ở /unauthorized: h1 hidden do thẻ max-w-md = 16px (--spacing-md)", "DEF-UI-005"),
]


def pw_remark(title, st, msg):
    if st != "Failed":
        return ""
    for key, reason, did in PW_TRIAGE:
        if key in title:
            return f"Lỗi: {reason} → {did}"
    first = next((ln.strip() for ln in msg.splitlines() if "Error" in ln), msg.strip().splitlines()[0] if msg else "")
    return "Lỗi: " + shorten(re.sub(r"\x1b\[[0-9;]*m", "", first), 250)


def pw_row(spec_name, n, sub, title, st, remarks):
    return {"no": f"PW-{spec_name[:-8].upper()[:14]}-{n:02d}", "main": spec_name, "sub": sub,
            "type": "UI" if spec_name.startswith(("a11y", "ui-ux", "i18n")) else classify(title),
            "pre": "Web Next build production ở BASE_URL; backend giả lập (page.route + stub-api :8080)",
            "desc": title, "steps": "Theo kịch bản Playwright trong " + spec_name,
            "expected": "Các expect() trong test đều đạt", "result": st, "exec": "Automation", "remarks": remarks}


def pw_sheets():
    specs = sorted((ROOT / "tests" / "e2e" / "specs").glob("*.spec.ts"))
    cases = junit_cases(PW_JUNIT)
    out = []
    if cases:
        by_spec = OrderedDict((sp.name, []) for sp in specs)
        for cls, name, st, msg, _tm in cases:
            spec_name = Path(cls).name if cls else "unknown.spec.ts"
            parts = name.split(" › ")
            title, sub = parts[-1], " › ".join(parts[:-1])
            rows = by_spec.setdefault(spec_name, [])
            rows.append(pw_row(spec_name, len(rows) + 1, sub, title, st, pw_remark(title, st, msg)))
        for spec_name, rows in by_spec.items():
            if rows:
                out.append(CaseSheet(f"PW-{spec_name[:-8]}"[:31], f"Playwright E2E — {spec_name}", rows, PW_NOTE))
        return out
    for spec in specs:
        src = spec.read_text(encoding="utf-8")
        rows, describe = [], ""
        for m in re.finditer(r"test(\.describe)?(?:\.serial|\.only)?\(\s*([\"'`])(.+?)\2\s*,", src):
            title = m.group(3)
            if m.group(1):
                describe = title
                continue
            rows.append(pw_row(spec.name, len(rows) + 1, describe, title, "Not run",
                               "Chưa chạy (xem ghi chú đầu sheet)"))
        out.append(CaseSheet(f"PW-{spec.name[:-8]}"[:31], f"Playwright E2E — {spec.name}", rows, PW_REASON))
    return out


# ---------------------------------------------------------------- 2/3) unit + integration sheets
GO_MODULES = [("libs/go", "libs-go", "LIBS"), ("services/gateway", "gateway", "GW"),
              ("services/identity", "identity", "IDN"), ("services/event", "event", "EVT"),
              ("services/waitingroom", "waitingroom", "WR"), ("services/ticketing", "ticketing", "TKT"),
              ("services/payment", "payment", "PAY"), ("services/notification", "notification", "NTF"),
              ("services/antibot", "antibot", "BOT")]


def module_path(mod_dir: str) -> str:
    gm = ROOT / mod_dir / "go.mod"
    for line in gm.read_text(encoding="utf-8").splitlines():
        if line.startswith("module "):
            return line.split()[1]
    return ""


def integration_test_names(mod_dir: str):
    """{package dir (relative, '/' sep): {TestName,...}} declared in //go:build integration files."""
    names = defaultdict(set)
    base = ROOT / mod_dir
    for f in base.rglob("*_test.go"):
        src = f.read_text(encoding="utf-8", errors="replace")
        if not re.search(r"^//go:build .*\bintegration\b", src, re.M):
            continue
        rel = f.parent.relative_to(base).as_posix()
        names[rel].update(re.findall(r"^func (Test\w+)\(", src, re.M))
    return names


def go_sheet(kind: str, mod_dir: str, short: str, code: str):
    path = RAW / f"{kind}-go-{short}.json"
    tests, pkg_fail = go_results(path)
    if tests is None:
        return None
    mod = module_path(mod_dir)
    only = integration_test_names(mod_dir) if kind == "integration" else None
    rows = []
    prefix = "INT" if kind == "integration" else "UT"
    for (pkg, t), d in tests.items():
        rel = pkg[len(mod):].lstrip("/") if pkg.startswith(mod) else pkg
        if only is not None and t.split("/")[0] not in only.get(rel or ".", set()) | only.get(rel, set()):
            continue
        st = go_status(d["status"])
        rem = []
        if d["elapsed"] is not None:
            rem.append(f"{d['elapsed']}s")
        if st in ("Failed", "Blocked"):
            txt = failure_text(d["output"])
            if kind == "integration" and st == "Failed" and DOCKER_START_RE.search(txt) and \
                    re.search(r"(start|create|pull|connect).{0,40}(container|docker|image)", txt, re.I):
                st = "Blocked"
                rem.append("Không khởi động được container (testcontainers)")
            if txt:
                rem.append(txt)
        rows.append({"no": f"{prefix}-{code}-{len(rows) + 1:04d}", "main": rel or "(root)", "sub": t,
                     "type": classify(t), "pre": "go test -p 1" + (" -tags integration (Docker + testcontainers)"
                                                                     if kind == "integration" else ""),
                     "desc": humanise(t), "steps": f"go test -run '^{t.split('/')[0]}$' ./{rel or '.'}",
                     "expected": EXPECT_UNIT, "result": st, "exec": "Automation", "remarks": "\n".join(rem)})
    for pkg, out in (pkg_fail or {}).items():
        rel = pkg[len(mod):].lstrip("/") if pkg.startswith(mod) else pkg
        if only is not None and rel not in only:
            continue
        st = "Failed"
        txt = failure_text(out.splitlines(keepends=True))
        rem = "Package lỗi trước khi chạy test (build/TestMain): " + txt
        if kind == "integration" and DOCKER_START_RE.search(txt):
            st = "Blocked"
        rows.append({"no": f"{prefix}-{code}-{len(rows) + 1:04d}", "main": rel or "(root)", "sub": "(package)",
                     "type": "Function", "pre": "go test -p 1", "desc": "Package khởi động/biên dịch",
                     "steps": f"go test ./{rel or '.'}", "expected": EXPECT_UNIT, "result": st,
                     "exec": "Automation", "remarks": rem})
    if not rows:
        return None
    label = "Unit test" if kind == "unit" else "Integration test"
    key = f"{'UNIT' if kind == 'unit' else 'INT'}-GO-{short}"[:31]
    return CaseSheet(key, f"{label} Go — {mod_dir}", rows, f"Nguồn: tests/report/raw/{path.name}")


def py_junit_sheet(kind: str):
    path = RAW / f"{kind}-ai-junit.xml"
    cases = junit_cases(path)
    if not cases:
        return None
    rows = []
    prefix = "INT-AI" if kind == "integration" else "UT-AI"
    for cls, name, st, msg, tm in cases:
        mod = cls.split(".")
        file_part = "/".join(p for p in mod if not (p and p[0].isupper())) + ".py"
        klass = next((p for p in mod if p and p[0].isupper()), "")
        rem = [f"{tm}s"] if tm else []
        if st == "Failed" and kind == "integration" and DOCKER_START_RE.search(msg) and \
                re.search(r"(start|create|pull|connect).{0,40}(container|docker|image)", msg, re.I):
            st = "Blocked"
            rem.append("Không khởi động được container (testcontainers)")
        if st != "Passed" and msg:
            rem.append(shorten(msg, 300))
        sub = (klass + "::" if klass else "") + name
        rows.append({"no": f"{prefix}-{len(rows) + 1:04d}", "main": file_part, "sub": sub,
                     "type": classify(name), "pre": "uv run pytest" + (" -m integration (Docker)"
                                                                      if kind == "integration" else ""),
                     "desc": humanise(re.sub(r"^test_?", "", name)), "steps": f"pytest {file_part} -k \"{name}\"",
                     "expected": EXPECT_UNIT, "result": st, "exec": "Automation", "remarks": "\n".join(rem)})
    label = "Unit test" if kind == "unit" else "Integration test"
    return CaseSheet("UNIT-AI" if kind == "unit" else "INT-AI", f"{label} Python — services/ai-worker", rows,
                     f"Nguồn: tests/report/raw/{path.name}")


def web_unit_sheet():
    path = RAW / "unit-web-junit.xml"
    cases = junit_cases(path)
    if not cases:
        return None
    rows = []
    cov = RAW / "unit-web-coverage-summary.json"
    note = f"Nguồn: tests/report/raw/{path.name}"
    if cov.exists():
        tot = json.loads(cov.read_text(encoding="utf-8")).get("total", {})
        note += " | Coverage: " + ", ".join(f"{k} {tot[k]['pct']}%" for k in ("lines", "statements", "functions",
                                                                              "branches") if k in tot)
    for cls, name, st, msg, tm in cases:
        parts = [p.strip() for p in name.split(" > ")]
        title = parts[-1]
        rem = [f"{tm}s"] if tm else []
        if st != "Passed" and msg:
            rem.append(shorten(msg, 300))
        rows.append({"no": f"UT-WEB-{len(rows) + 1:04d}", "main": cls.replace("\\", "/"),
                     "sub": " > ".join(parts[:-1]) or title, "type": classify(name),
                     "pre": "vitest (jsdom), apps/web", "desc": title,
                     "steps": f"npx vitest run {cls.replace(chr(92), '/')} -t \"{title}\"", "expected": EXPECT_UNIT,
                     "result": st, "exec": "Automation", "remarks": "\n".join(rem)})
    return CaseSheet("UNIT-WEB", "Unit/Component test — apps/web (Vitest)", rows, note)


# ---------------------------------------------------------------- 4) JMeter
SAMPLER_TAGS = {"HTTPSamplerProxy", "JSR223Sampler"}
GROUP_TAGS = {"ThreadGroup", "SetupThreadGroup", "PostThreadGroup"}


def jmx_samplers(jmx: Path):
    root = ET.parse(jmx).getroot()
    out = []

    def walk(tree, group):
        kids = list(tree)
        for i in range(0, len(kids) - 1, 2):
            el, sub = kids[i], kids[i + 1]
            if el.get("enabled") == "false":
                continue
            g = group
            if el.tag in GROUP_TAGS:
                g = {"name": el.get("testname"), "threads": prop(el, "ThreadGroup.num_threads"),
                     "ramp": prop(el, "ThreadGroup.ramp_time")}
            if el.tag in SAMPLER_TAGS:
                asserts = [(a.tag, a.get("testname"), a) for a in sub if a.tag.endswith("Assertion")
                           and a.get("enabled") != "false"]
                out.append({"group": g, "name": el.get("testname"), "tag": el.tag,
                            "method": prop(el, "HTTPSampler.method"), "path": prop(el, "HTTPSampler.path"),
                            "asserts": asserts, "comment": prop(el, "TestPlan.comments")})
            walk(sub, g)

    walk(root.find("hashTree"), None)
    return out


def prop(el, name):
    for p in el.iter():
        if p.get("name") == name and p.tag.endswith("Prop"):
            return (p.text or "").strip()
    return ""


def pct(values, q):
    if not values:
        return 0
    v = sorted(values)
    k = max(0, min(len(v) - 1, int(round(q / 100 * len(v) + 0.5)) - 1))
    return v[k]


def read_jtl(path: Path):
    stats = OrderedDict()
    if not path.exists():
        return None
    with open(path, encoding="utf-8", errors="replace", newline="") as fh:
        rd = csv.DictReader(fh)
        for r in rd:
            lab = r.get("label", "")
            s = stats.setdefault(lab, {"el": [], "ok": 0, "n": 0, "t0": None, "t1": None, "msgs": defaultdict(int)})
            try:
                el, ts = int(r.get("elapsed") or 0), int(r.get("timeStamp") or 0)
            except ValueError:
                continue
            s["el"].append(el)
            s["n"] += 1
            if (r.get("success") or "").lower() == "true":
                s["ok"] += 1
            else:
                m = (r.get("failureMessage") or r.get("responseMessage") or r.get("responseCode") or "")[:80]
                s["msgs"][m] += 1
            s["t0"] = ts if s["t0"] is None else min(s["t0"], ts)
            s["t1"] = ts + el if s["t1"] is None else max(s["t1"], ts + el)
    return stats


def summarise(s):
    n = s["n"]
    dur = max(1, (s["t1"] or 0) - (s["t0"] or 0)) / 1000
    return {"n": n, "avg": round(sum(s["el"]) / n, 1) if n else 0, "p90": pct(s["el"], 90), "p95": pct(s["el"], 95),
            "p99": pct(s["el"], 99), "err": round(100 * (n - s["ok"]) / n, 2) if n else 0,
            "tput": round(n / dur, 2), "min": min(s["el"]) if n else 0, "max": max(s["el"]) if n else 0}


def jmeter_sheet():
    jmx = ROOT / "tests" / "jmeter" / "EventFlow-OnSale.jmx"
    jtl = ROOT / "tests" / "jmeter" / "results" / "results.jtl"
    stats = read_jtl(jtl)
    rows = []
    for smp in jmx_samplers(jmx):
        g = smp["group"] or {"name": "", "threads": "", "ramp": ""}
        asserts = smp["asserts"]
        expected = "\n".join(f"- {name}" for _tag, name, _a in asserts) or "- Sampler thành công (success=true)"
        steps = (f"1. {smp['method']} {smp['path']}" if smp["tag"] == "HTTPSamplerProxy"
                 else "1. JSR223 sampler (Groovy) kiểm tra bất biến/biến đếm")
        steps += f"\n2. Thread group: {g['name']} (threads={g['threads']}, ramp={g['ramp']}s)"
        typ = "Validate" if any("SLO" in n or "never" in n or "invariant" in n.lower() for _t, n, _a in asserts) \
            or "invariant" in smp["name"] else "Function"
        st, rem = "Not run", ("Chưa có tests/jmeter/results/results.jtl" if stats is None else
                              "Không có mẫu nào với nhãn này trong results.jtl")
        if stats is not None and smp["name"] in stats:
            sm = summarise(stats[smp["name"]])
            st = "Passed" if sm["err"] == 0 else "Failed"
            rem = (f"samples={sm['n']}, success={100 - sm['err']:.2f}%, error={sm['err']}%, avg={sm['avg']}ms, "
                   f"p95={sm['p95']}ms, p99={sm['p99']}ms, throughput={sm['tput']}/s")
            top = sorted(stats[smp["name"]]["msgs"].items(), key=lambda kv: -kv[1])[:2]
            if top:
                rem += "\nLỗi chính: " + "; ".join(f"{m} ×{c}" for m, c in top)
        rows.append({"no": f"PERF-{len(rows) + 1:03d}", "main": g["name"], "sub": smp["name"], "type": typ,
                     "pre": "Stack docker chạy, đã seed (make seed-load); JWT_SECRET khớp gateway; "
                            "jmeter -n -t tests/jmeter/EventFlow-OnSale.jmx",
                     "desc": f"Sampler '{smp['name']}' dưới tải của nhóm '{g['name']}'", "steps": steps,
                     "expected": expected, "result": st, "exec": "Automation", "remarks": rem})
    cs = CaseSheet("PERF-JMETER", "Performance — JMeter EventFlow-OnSale.jmx", rows,
                   "Nguồn: tests/jmeter/results/results.jtl" if stats is not None else
                   "Chưa có results.jtl → Not run")
    return cs, stats


def write_perf_summary(wb, stats):
    ws = wb.create_sheet("PERF-SUMMARY")
    ws["A1"].value = "PERFORMANCE SUMMARY (JMeter results.jtl)"
    ws["A1"].font = F_REPORT_TITLE
    heads = ["Label", "Samples", "Avg (ms)", "Min (ms)", "Max (ms)", "p90 (ms)", "p95 (ms)", "p99 (ms)",
             "Error %", "Throughput (/s)"]
    for i, h in enumerate(heads):
        c = ws.cell(row=3, column=i + 1, value=h)
        c.font, c.fill, c.alignment, c.border = F_B, HEAD_FILL, A_CENTER, BORDER
    ws.column_dimensions["A"].width = 52
    for col in "BCDEFGHIJ":
        ws.column_dimensions[col].width = 13
    if not stats:
        ws["A4"].value = "Chưa có tests/jmeter/results/results.jtl — chưa chạy JMeter."
        ws["A4"].font = F_N
        return
    r = 4
    allel, alln, allok, t0, t1 = [], 0, 0, None, None
    for lab, s in stats.items():
        sm = summarise(s)
        vals = [lab, sm["n"], sm["avg"], sm["min"], sm["max"], sm["p90"], sm["p95"], sm["p99"], sm["err"] / 100,
                sm["tput"]]
        for i, v in enumerate(vals):
            c = ws.cell(row=r, column=i + 1, value=v)
            c.font, c.border = F_N, BORDER
            if i == 8:
                c.number_format = "0.00%"
        allel += s["el"]
        alln += s["n"]
        allok += s["ok"]
        t0 = s["t0"] if t0 is None else min(t0, s["t0"])
        t1 = s["t1"] if t1 is None else max(t1, s["t1"])
        r += 1
    tot = summarise({"el": allel, "n": alln, "ok": allok, "t0": t0, "t1": t1})
    vals = ["TOTAL", tot["n"], tot["avg"], tot["min"], tot["max"], tot["p90"], tot["p95"], tot["p99"],
            tot["err"] / 100, tot["tput"]]
    for i, v in enumerate(vals):
        c = ws.cell(row=r, column=i + 1, value=v)
        c.font, c.border, c.fill = F_B, BORDER, TOT_RESULT
        if i == 8:
            c.number_format = "0.00%"


# ---------------------------------------------------------------- coverage
COV = RAW / "coverage-final"
COV_TARGET = 90.0


def _pkg_totals(path):
    """(covered, total, covered excl. cmd/ + test helpers, total excl.) from a pkgcov.py breakdown."""
    a = b = ac = bc = 0
    for line in path.read_text(encoding="utf-8").splitlines():
        m = re.match(r"(\S+)\s+(\d+)/\s*(\d+)\s+[0-9.]+%", line)
        if not m or m.group(1) == "TOTAL":
            continue
        pkg, cov, tot = m.group(1), int(m.group(2)), int(m.group(3))
        a, b = a + cov, b + tot
        if "/cmd/" not in "/" + pkg + "/" and "/test/" not in "/" + pkg + "/" and not pkg.endswith("testx"):
            ac, bc = ac + cov, bc + tot
    return a, b, ac, bc


def coverage_rows():
    """(module, layer, pct or None, source file) from tests/report/raw/coverage-final (develop e4375dd)."""
    rows = []
    web = RAW / "unit-web-coverage-summary.json"
    if web.exists():
        tot = json.loads(web.read_text(encoding="utf-8"))["total"]
        for key, layer in (("lines", "Unit — dòng"), ("functions", "Unit — hàm"), ("branches", "Unit — nhánh")):
            rows.append(("apps/web (Vitest)", layer, float(tot[key]["pct"]), "tests/report/raw/unit-web-coverage-summary.json"))
    summary = (COV / "SUMMARY.txt").read_text(encoding="utf-8") if (COV / "SUMMARY.txt").exists() else ""
    domain = {m.group(1): float(m.group(2)) for m in re.finditer(r"\[(\w+)\] coverage domain/app: ([0-9.]+)%", summary)}
    unit = {}
    cur = None
    for line in summary.splitlines():
        m = re.match(r"(\S+) exit=", line)
        if m:
            cur = m.group(1)
        m = re.search(r"unit exit=\d+ total=([0-9.]+)%", line)
        if m and cur:
            unit[cur] = float(m.group(1))
    for mod_dir, short, _ in GO_MODULES:
        key = "libs-go" if short in ("libs-go", "libs_go", "libsgo") or mod_dir.endswith("libs/go") else short
        src = f"tests/report/raw/coverage-final/{key}.packages.txt"
        rows.append((mod_dir, "Unit — toàn mô-đun", unit.get(key), "tests/report/raw/coverage-final/SUMMARY.txt"))
        if key in domain:
            rows.append((mod_dir, "Unit — internal/domain + internal/app", domain[key], "tests/report/raw/coverage-final/SUMMARY.txt"))
        pk = COV / f"{key}.packages.txt"
        if pk.exists():
            a, b, ac, bc = _pkg_totals(pk)
            rows.append((mod_dir, "Unit + integration — toàn mô-đun", 100 * a / b, src))
            rows.append((mod_dir, "Unit + integration — mã sản phẩm (trừ cmd/, mã hỗ trợ test)", 100 * ac / bc, src))
    xml = COV / "ai-worker-coverage.xml"
    if xml.exists():
        root = ET.parse(xml).getroot()
        src = "tests/report/raw/coverage-final/ai-worker-coverage.xml"
        rows.append(("services/ai-worker (pytest-cov)", "Unit — toàn bộ dòng", round(float(root.get("line-rate")) * 100, 2), src))
        for pkg in root.iter("package"):
            if pkg.get("name") == "domain":
                rows.append(("services/ai-worker (pytest-cov)", "app/domain", round(float(pkg.get("line-rate")) * 100, 2), src))
    return rows


def write_coverage(wb):
    ws = wb.create_sheet("COVERAGE")
    ws["A1"].value = "CODE COVERAGE — UNIT VÀ UNIT + INTEGRATION (mục tiêu 90%)"
    ws["A1"].font = F_REPORT_TITLE
    heads = ["Module", "Layer", "Coverage %", "Target", "Kết quả", "Source file"]
    for i, h in enumerate(heads):
        c = ws.cell(row=3, column=i + 1, value=h)
        c.font, c.fill, c.alignment, c.border = F_B, HEAD_FILL, A_CENTER, BORDER
    for col, w in zip("ABCDEF", (34, 32, 13, 10, 12, 52)):
        ws.column_dimensions[col].width = w
    rows = coverage_rows()
    if not rows:
        ws["A4"].value = "Chưa có tests/report/raw/coverage/ — chưa đo độ bao phủ."
        ws["A4"].font = F_N
        return
    for r, (mod, layer, pct, src) in enumerate(rows, start=4):
        ok = pct is not None and pct >= COV_TARGET
        vals = [mod, layer, None if pct is None else round(pct / 100, 4), COV_TARGET / 100,
                "Not run" if pct is None else ("Đạt" if ok else "Chưa đạt"), src]
        for i, v in enumerate(vals):
            c = ws.cell(row=r, column=i + 1, value=v)
            c.font, c.border = F_N, BORDER
            c.alignment = A_CENTER if i in (2, 3, 4) else A_LEFT
            if i in (2, 3):
                c.number_format = "0.00%"
        ws.cell(row=r, column=5).fill = PASS_FILL if ok else (BLOCK_FILL if pct is None else FAIL_FILL)
    note = len(rows) + 5
    ws.cell(row=note, column=1, value=(
        "Đo trên develop e4375dd (17/12/2026), GOMAXPROCS=2, -p 1. Unit: go test -covermode=atomic ./...; domain+app: "
        ".github/scripts/check-domain-coverage.sh. Unit + integration: go test -tags=integration -coverpkg=./... (testcontainers), "
        "khối lệnh gộp trùng giữa các binary test (pkgcov.py); ticketing bỏ qua TestNoOversell (chạy trên CI Linux). "
        "Mã sản phẩm = trừ cmd/ (hàm main ghép nối) và mã hỗ trợ test (libs/go/testx, ticketing/test). Chi tiết: tests/report/raw/coverage-final/")).font = F_N


# ---------------------------------------------------------------- main
def main():
    sheets = ui_sheets() + pw_sheets()
    web = web_unit_sheet()
    if web:
        sheets.append(web)
    for mod_dir, short, code in GO_MODULES:
        cs = go_sheet("unit", mod_dir, short, code)
        if cs:
            sheets.append(cs)
    ai = py_junit_sheet("unit")
    if ai:
        sheets.append(ai)
    for mod_dir, short, code in GO_MODULES:
        cs = go_sheet("integration", mod_dir, short, code)
        if cs:
            sheets.append(cs)
    ai_int = py_junit_sheet("integration")
    if ai_int:
        sheets.append(ai_int)
    perf, stats = jmeter_sheet()
    sheets.append(perf)

    wb = Workbook()
    wb.remove(wb.active)
    for cs in sheets:
        write_case_sheet(wb, cs)
    write_perf_summary(wb, stats)
    write_coverage(wb)
    write_report(wb, sheets)
    write_template(wb)
    wb.save(OUT)
    for cs in sheets:
        cnt = defaultdict(int)
        for row in cs.rows:
            cnt[row["result"]] += 1
        print(f"{cs.key:<24} total={len(cs.rows):<5} " + " ".join(f"{k}={v}" for k, v in sorted(cnt.items())))
    print("wrote", OUT.relative_to(ROOT))


if __name__ == "__main__":
    main()
