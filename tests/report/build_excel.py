"""Build the EventFlow testing-course Excel deliverables.

Run from the repository root:

    uvx --with openpyxl python tests/report/build_excel.py

Inputs (all optional; missing inputs give empty tables or placeholder sheets):
  tests/postman/testcases.csv   + newman JUnit XML under tests/postman/**   -> EventFlow_Testcase_API.xlsx
  tests/selenium/testcases.csv  + pytest JUnit XML under tests/selenium/** -> EventFlow_Testcase_UI.xlsx
  tests/jmeter/**/*.jtl (CSV JTL)                                          -> EventFlow_Performance.xlsx
  tests/report/new_defects.csv (defects found by the new runs)             -> EventFlow_DefectLog.xlsx
"""
from __future__ import annotations

import csv
import math
import re
import sys
import xml.etree.ElementTree as ET
from collections import OrderedDict, defaultdict
from pathlib import Path

from openpyxl import Workbook
from openpyxl.styles import Alignment, Border, Font, PatternFill, Side
from openpyxl.utils import get_column_letter
from openpyxl.worksheet.datavalidation import DataValidation
from openpyxl.worksheet.hyperlink import Hyperlink

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "tests" / "report"
PROJECT = "EventFlow"

GREEN = PatternFill("solid", fgColor="D9EAD3")
YELLOW = PatternFill("solid", fgColor="FFF2CC")
ORANGE = PatternFill("solid", fgColor="FCE4D6")
THIN = Side(style="thin", color="000000")
BORDER = Border(left=THIN, right=THIN, top=THIN, bottom=THIN)
BOLD = Font(name="Times New Roman", bold=True, size=12)
NORMAL = Font(name="Times New Roman", size=12)
LINK = Font(name="Times New Roman", size=12, color="0563C1", underline="single")
TITLE = Font(name="Times New Roman", bold=True, size=16)
CENTER = Alignment(horizontal="center", vertical="center", wrap_text=True)
LEFT = Alignment(horizontal="left", vertical="center", wrap_text=True)

RESULTS = ["Passed", "Failed", "Blocked", "Not run"]
EXECS = ["Automation", "Manual", "N/A"]


# ---------------------------------------------------------------- helpers
def cell(ws, ref, value=None, font=NORMAL, fill=None, align=LEFT, border=True):
    c = ws[ref]
    if value is not None:
        c.value = value
    c.font = font
    c.alignment = align
    if fill:
        c.fill = fill
    if border:
        c.border = BORDER
    return c


def box(ws, rng, value=None, font=BOLD, fill=GREEN, align=CENTER):
    """Merge a range, border every cell, put value in the top-left."""
    ws.merge_cells(rng)
    first = rng.split(":")[0]
    for row in ws[rng]:
        for c in row:
            c.border = BORDER
            if fill:
                c.fill = fill
    cell(ws, first, value, font, fill, align)


def widths(ws, spec):
    for col, w in spec.items():
        ws.column_dimensions[col].width = w


def norm_key(s: str) -> str:
    return re.sub(r"[^a-z0-9]", "", (s or "").lower())


def pick(row: dict, *aliases, default=""):
    keys = {norm_key(k): k for k in row}
    for a in aliases:
        k = keys.get(norm_key(a))
        if k is not None and (row[k] or "").strip():
            return row[k].strip()
    return default


def read_csv(path: Path) -> list[dict]:
    if not path.exists():
        return []
    with path.open(encoding="utf-8-sig", newline="") as f:
        return [r for r in csv.DictReader(f) if any((v or "").strip() for v in r.values())]


def id_key(s: str) -> str:
    return norm_key(s)


def junit_results(folder: Path) -> dict[str, str]:
    """Map normalised testcase name -> Passed/Failed/Blocked from every JUnit XML under folder."""
    out: dict[str, str] = {}
    rank = {"Passed": 0, "Blocked": 1, "Failed": 2}
    if not folder.exists():
        return out
    for xml in folder.rglob("*.xml"):
        try:
            root = ET.parse(xml).getroot()
        except ET.ParseError:
            continue
        for tc in root.iter("testcase"):
            tags = {child.tag for child in tc}
            status = "Failed" if tags & {"failure", "error"} else "Blocked" if "skipped" in tags else "Passed"
            for name in (tc.get("name", ""), tc.get("classname", "")):
                k = id_key(name)
                if k and (k not in out or rank[status] > rank[out[k]]):
                    out[k] = status
    return out


def result_for(tc_id: str, results: dict[str, str]) -> str:
    """A testcase passes only if every JUnit entry whose name contains its ID passed."""
    k = id_key(tc_id)
    if not k:
        return "Not run"
    hits = [v for name, v in results.items() if re.search(rf"(^|[^0-9]){re.escape(k)}($|[^0-9])", name)]
    if not hits:
        return "Not run"
    return "Failed" if "Failed" in hits else "Blocked" if "Blocked" in hits else "Passed"


def safe_sheet(name: str) -> str:
    return re.sub(r"\s+", " ", re.sub(r"[\[\]:*?/\\']", " ", name)).strip()[:31].strip()


# ---------------------------------------------------------------- test case workbooks
def group_cases(rows: list[dict], code_prefix: str):
    """Return OrderedDict code -> {name, title, owner, cases}."""
    groups: "OrderedDict[str, dict]" = OrderedDict()
    for r in rows:
        method = pick(r, "method", "http_method")
        path = pick(r, "path", "endpoint", "url")
        title = pick(r, "api", "api_name", "apiname", "screen", "page", "feature", "group", "module", "sheet")
        if not title:
            title = f"{method} {path}".strip() or "General"
        code = pick(r, "api_id", "apiid", "group_id", "screen_id", "sheet_id")
        key = code or title
        if key not in groups:
            groups[key] = {"code": code, "title": title, "method": method, "path": path,
                           "owner": pick(r, "owner", "tester", "author"), "cases": []}
        groups[key]["cases"].append(r)
    out: "OrderedDict[str, dict]" = OrderedDict()
    for i, (_, g) in enumerate(groups.items(), 1):
        g["code"] = g["code"] or f"{code_prefix}{i:03d}"
        label = f"{g['method']} {g['path']}".strip() if g["method"] or g["path"] else g["title"]
        g["label"] = f"[{g['code']}] {label}"
        short = f"{g['method']} {g['title']}" if g["title"] != label else label
        g["sheet"] = safe_sheet(f"{g['code']} {short}")
        out[g["code"]] = g
    # de-duplicate sheet names
    seen: set[str] = set()
    for g in out.values():
        base, n = g["sheet"], 2
        while g["sheet"].lower() in seen:
            g["sheet"] = safe_sheet(base[:28] + f" {n}")
            n += 1
        seen.add(g["sheet"].lower())
    return out


TC_HEAD = ["ID", "Item", "Testcase Name", "Precondition Test Case", "Test data",
           "params", "body", "Status code", "Body", "Expected Database", "Result", "Excution", "Note"]
TC_WIDTHS = dict(zip("ABCDEFGHIJKLM", [12, 18, 36, 28, 24, 22, 30, 16, 30, 24, 12, 13, 28]))


def write_tc_sheet(ws, g, results, kind):
    widths(ws, TC_WIDTHS)
    ws.sheet_properties.outlinePr.summaryBelow = False
    # header block rows 2-4
    for r, (label, value) in enumerate([("Project Name", PROJECT),
                                         ("API Name" if kind == "API" else "Screen", g["title"]),
                                         ("Owner", g["owner"] or None)], start=2):
        cell(ws, f"A{r}", label, BOLD, GREEN)
        box(ws, f"B{r}:H{r}", value, NORMAL, None, LEFT)
    # result block rows 6-8
    box(ws, "A6:D6", "RESULT")
    box(ws, "E6:G6", "EXCUTION")
    box(ws, "H6:H7", "Total")
    for col, lab in zip("ABCDEFG", ["PASSED", "FAILED", "BLOKED", "NOT RUN", "AUTO", "MANUAL", "N/A"]):
        cell(ws, f"{col}7", lab, BOLD, GREEN, CENTER)
    first, last = 13, 13 + max(len(g["cases"]) + 1, 1) + 50  # room for rows added by hand
    res_rng, exe_rng = f"$K${first}:$K${last}", f"$L${first}:$L${last}"
    for col, val in zip("ABCDEFG", RESULTS + EXECS):
        rng = res_rng if val in RESULTS else exe_rng
        cell(ws, f"{col}8", f'=COUNTIF({rng},"{val}")', NORMAL, None, CENTER)
    cell(ws, "H8", "=SUM(A8:D8)", BOLD, None, CENTER)
    # table header rows 10-11
    for col, lab in zip("ABCDE", TC_HEAD[:5]):
        box(ws, f"{col}10:{col}11", lab)
    box(ws, "F10:G10", "Request")
    box(ws, "H10:I10", "Expected Response")
    for col, lab in zip("FGHI", TC_HEAD[5:9]):
        cell(ws, f"{col}11", lab, BOLD, GREEN, CENTER)
    for col, lab in zip("JKLM", TC_HEAD[9:]):
        box(ws, f"{col}10:{col}11", lab)
    ws.freeze_panes = "C12"
    dv_res = DataValidation(type="list", formula1='"' + ",".join(RESULTS) + '"', allow_blank=True)
    dv_exe = DataValidation(type="list", formula1='"' + ",".join(EXECS) + '"', allow_blank=True)
    ws.add_data_validation(dv_res)
    ws.add_data_validation(dv_exe)
    dv_res.add(f"K12:K{last}")
    dv_exe.add(f"L12:L{last}")

    sections: "OrderedDict[str, list]" = OrderedDict()
    for r in g["cases"]:
        sections.setdefault(pick(r, "section", "category", "type", "group_section", default="Testcases"), []).append(r)
    row = 12
    for sec, cases in sections.items():
        for col in "ABCDEFGHIJKLM":
            cell(ws, f"{col}{row}", sec if col == "A" else None, BOLD, YELLOW)
        row += 1
        prev_item = None
        for r in cases:
            tc_id = pick(r, "id", "tc_id", "testcase_id", "test_case_id", "case_id")
            item = pick(r, "item", "check", "field", "area")
            status = pick(r, "expected_status", "status_code", "expected_status_code", "status")
            vals = [tc_id, item, pick(r, "testcase_name", "name", "title", "test_case", "scenario", "description"),
                    pick(r, "precondition", "precondition_test_case", "preconditions", "pre_condition"),
                    pick(r, "test_data", "data", "testdata"),
                    pick(r, "params", "request_params", "query", "url_params", "steps"),
                    pick(r, "body", "request_body", "payload"),
                    status,
                    pick(r, "expected_body", "expected_response", "expected_result", "expected"),
                    pick(r, "expected_database", "expected_db", "db"),
                    result_for(tc_id, results),
                    pick(r, "execution", "excution", "exec", default="Automation"),
                    pick(r, "note", "notes", "remark", "remarks")]
            for col, v in zip("ABCDEFGHIJKLM", vals):
                c = cell(ws, f"{col}{row}", v, NORMAL, None, CENTER if col in "AKL" else LEFT)
                if col == "B" and item and item == prev_item:
                    c.font = Font(name="Times New Roman", size=12, color="808080")
            prev_item = item
            ws.row_dimensions[row].outlineLevel = 1
            row += 1
    for r in range(row, min(row + 5, last + 1)):  # a few empty bordered rows for manual additions
        for col in "ABCDEFGHIJKLM":
            cell(ws, f"{col}{r}")
    return {"total": f"='{ws.title}'!H8", **{v: f"='{ws.title}'!{c}8" for c, v in zip("ABCDEFG", RESULTS + EXECS)}}


def write_template(ws):
    widths(ws, TC_WIDTHS)
    for r, lab in enumerate(["Project Name", "API Name", "Owner"], 1):
        cell(ws, f"A{r}", lab, BOLD, GREEN)
        box(ws, f"B{r}:F{r}", None, NORMAL, None, LEFT)
    labels = ["PASSED", "FAILED", "PENDING", "NOT RUN", "AUTOMATION", "MANUAL", "Number of Testcase"]
    keys = ["Passed", "Failed", "Blocked", "Not run", "Automation", "Manual"]
    for i, lab in enumerate(labels):
        r = 5 + i
        box(ws, f"A{r}:B{r}", lab, BOLD, GREEN, LEFT)
        rng = "$K$16:$K$200" if i < 4 else "$L$16:$L$200"
        f = f'=COUNTIF({rng},"{keys[i]}")' if i < 6 else "=SUM(C5:C8)"
        cell(ws, f"C{r}", f, NORMAL, None, CENTER)
    for col, lab in zip("ABCDE", TC_HEAD[:5]):
        box(ws, f"{col}13:{col}14", lab)
    box(ws, "F13:G13", "Request")
    box(ws, "H13:I13", "Expected Response")
    for col, lab in zip("FGHI", TC_HEAD[5:9]):
        cell(ws, f"{col}14", lab, BOLD, GREEN, CENTER)
    for col, lab in zip("JKLM", TC_HEAD[9:]):
        box(ws, f"{col}13:{col}14", lab)
    for col in "ABCDEFGHIJKLM":
        cell(ws, f"{col}15", "Validate" if col == "A" else None, BOLD, YELLOW)
        for r in range(16, 26):
            cell(ws, f"{col}{r}")


def build_testcase_book(csv_path: Path, result_dir: Path, out: Path, kind: str):
    rows = read_csv(csv_path)
    results = junit_results(result_dir)
    groups = group_cases(rows, "API" if kind == "API" else "UI")
    wb = Workbook()
    ws = wb.active
    ws.title = "Test Report"
    widths(ws, dict(zip("ABCDEFGHIJKLMN", [7, 40, 26, 11, 10, 10, 10, 10, 12, 10, 8, 13, 11, 24])))
    cell(ws, "A1", "TEST REPORT", TITLE, border=False)
    cell(ws, "A2", f"{PROJECT} — {'API (Postman/Newman)' if kind == 'API' else 'UI (Selenium/pytest)'}"
         f" — nguồn: {csv_path.relative_to(ROOT).as_posix()}", NORMAL, border=False)
    for col, lab in zip("ABCD", ["No.", "Sheet name", "API name" if kind == "API" else "Screen", "Total Testcase"]):
        box(ws, f"{col}3:{col}4", lab)
    box(ws, "E3:H3", "Result")
    box(ws, "I3:K3", "Excution")
    for col, lab in zip("EFGHIJK", RESULTS + EXECS):
        cell(ws, f"{col}4", lab, BOLD, GREEN, CENTER)
    for col, lab in zip("LMN", ["Status Testing", "Progress", "Remarks"]):
        box(ws, f"{col}3:{col}4", lab)
    ws.freeze_panes = "A5"
    row = 5
    for i, g in enumerate(groups.values(), 1):
        sh = wb.create_sheet(g["sheet"])
        refs = write_tc_sheet(sh, g, results, kind)
        cell(ws, f"A{row}", i, NORMAL, None, CENTER)
        c = cell(ws, f"B{row}", g["label"], LINK)
        c.hyperlink = Hyperlink(ref=c.coordinate, location=f"'{sh.title}'!A1", display=g["label"])
        cell(ws, f"C{row}", g["title"])
        cell(ws, f"D{row}", refs["total"], NORMAL, None, CENTER)
        for col, key in zip("EFGHIJK", RESULTS + EXECS):
            cell(ws, f"{col}{row}", refs[key], NORMAL, None, CENTER)
        cell(ws, f"L{row}", f'=IF(D{row}=0,"",IF(H{row}=D{row},"Pending",IF(H{row}=0,"Test Done","In Progress")))')
        c = cell(ws, f"M{row}", f"=IF(D{row}=0,0,E{row}/D{row})", NORMAL, None, CENTER)
        c.number_format = "0%"
        cell(ws, f"N{row}")
        row += 1
    if not groups:
        box(ws, f"A{row}:N{row}", f"Chưa có test case: {csv_path.relative_to(ROOT).as_posix()} chưa tồn tại "
            "hoặc rỗng. Chạy lại build_excel.py sau khi có file.", NORMAL, None, LEFT)
        row += 1
    total = row
    first = 5
    cell(ws, f"A{total}")
    cell(ws, f"B{total}")
    cell(ws, f"C{total}", "Total", BOLD)
    for col in "DEFGHIJK":
        fill = YELLOW if col in "EFGH" else ORANGE if col in "IJK" else None
        cell(ws, f"{col}{total}", f"=SUM({col}{first}:{col}{total - 1})" if groups else 0, BOLD, fill, CENTER)
    cell(ws, f"L{total}")
    c = cell(ws, f"M{total}", f"=IF(D{total}=0,0,E{total}/D{total})", BOLD, None, CENTER)
    c.number_format = "0%"
    cell(ws, f"N{total}")
    for r in range(4, total + 1):
        ws.row_dimensions[r].height = 30
    write_template(wb.create_sheet("Template"))
    wb.save(out)
    matched = sum(1 for g in groups.values() for r in g["cases"]
                  if result_for(pick(r, "id", "tc_id", "testcase_id", "test_case_id", "case_id"), results) != "Not run")
    print(f"{out.name}: {len(groups)} sheet(s), {len(rows)} testcase(s), {matched} with a JUnit result")


# ---------------------------------------------------------------- performance
def percentile(sorted_vals, p):
    if not sorted_vals:
        return 0
    k = max(0, math.ceil(p / 100 * len(sorted_vals)) - 1)
    return sorted_vals[k]


def build_performance(out: Path):
    jtls = sorted((ROOT / "tests" / "jmeter").rglob("*.jtl")) if (ROOT / "tests" / "jmeter").exists() else []
    wb = Workbook()
    ws = wb.active
    ws.title = "Summary"
    cell(ws, "A1", "PERFORMANCE TEST REPORT — JMeter", TITLE, border=False)
    if not jtls:
        widths(ws, {"A": 110})
        lines = [
            "Chưa có file kết quả JMeter (*.jtl) trong tests/jmeter/.",
            "Cách tạo:",
            "  1. Khởi động hệ thống (docker compose) và seed dữ liệu theo tests/jmeter/README.md.",
            "  2. jmeter -n -t tests/jmeter/<plan>.jmx -l tests/jmeter/results/results.jtl -e -o tests/jmeter/results/html",
            "     (JTL phải ở dạng CSV — mặc định của JMeter — có các cột timeStamp, elapsed, label, success).",
            "  3. Chạy lại: uvx --with openpyxl python tests/report/build_excel.py",
            "Sheet Summary sẽ có theo từng label: Samples, Avg, Min, Max, P90, P95, P99 (ms), Error %, Throughput/s.",
        ]
        for i, t in enumerate(lines, 3):
            cell(ws, f"A{i}", t, BOLD if i == 3 else NORMAL, border=False)
        wb.save(out)
        print(f"{out.name}: placeholder (no .jtl found)")
        return
    data: dict[str, list] = defaultdict(list)
    for jtl in jtls:
        with jtl.open(encoding="utf-8-sig", newline="") as f:
            for r in csv.DictReader(f):
                try:
                    data[r["label"]].append((int(r["timeStamp"]), int(r["elapsed"]),
                                             str(r.get("success", "true")).lower() == "true"))
                except (KeyError, ValueError):
                    continue
    head = ["Label", "Samples", "Average (ms)", "Min (ms)", "Max (ms)", "P90 (ms)", "P95 (ms)", "P99 (ms)",
            "Errors", "Error %", "Throughput (req/s)"]
    widths(ws, dict(zip("ABCDEFGHIJK", [44, 11, 13, 11, 11, 11, 11, 11, 10, 10, 18])))
    cell(ws, "A2", "Nguồn: " + ", ".join(p.relative_to(ROOT).as_posix() for p in jtls), NORMAL, border=False)
    for col, lab in zip("ABCDEFGHIJK", head):
        cell(ws, f"{col}4", lab, BOLD, GREEN, CENTER)
    ws.freeze_panes = "B5"

    def stats(samples):
        el = sorted(s[1] for s in samples)
        errs = sum(1 for s in samples if not s[2])
        span = (max(s[0] + s[1] for s in samples) - min(s[0] for s in samples)) / 1000 or 1
        return [len(el), round(sum(el) / len(el), 1), el[0], el[-1], percentile(el, 90), percentile(el, 95),
                percentile(el, 99), errs, errs / len(el), round(len(el) / span, 2)]

    row = 5
    for label in sorted(data):
        vals = [label] + stats(data[label])
        for col, v in zip("ABCDEFGHIJK", vals):
            c = cell(ws, f"{col}{row}", v, NORMAL, None, LEFT if col == "A" else CENTER)
            if col == "J":
                c.number_format = "0.00%"
        row += 1
    allv = ["TOTAL"] + stats([s for v in data.values() for s in v])
    for col, v in zip("ABCDEFGHIJK", allv):
        c = cell(ws, f"{col}{row}", v, BOLD, YELLOW, LEFT if col == "A" else CENTER)
        if col == "J":
            c.number_format = "0.00%"
    wb.save(out)
    print(f"{out.name}: {len(data)} label(s) from {len(jtls)} jtl file(s)")


# ---------------------------------------------------------------- defect log
DEF_HEAD = ["Bug ID", "Tiêu đề", "Module/Chức năng", "Môi trường", "Các bước tái hiện", "Kết quả mong đợi",
            "Kết quả thực tế", "Mức độ nghiêm trọng", "Độ ưu tiên", "Trạng thái", "Người phát hiện",
            "Người xử lý", "Ngày phát hiện", "Ngày đóng", "Bằng chứng (PR/commit/screenshot)", "Ghi chú"]
SEVERITIES = ["Critical", "High", "Medium", "Low"]
STATUSES = ["New", "Open", "Fixed", "Closed", "Rejected"]
DL = "docs/kiem-thu/defect-log.md"
BB = "docs/workflow/business-bugs/fix-report.md"
OW = "docs/workflow/ops-warroom"
GW = "docs/workflow/gateway-trusted-proxy"
DEV = "TranDinhVo"


def D(bid, title, module, env, steps, expected, actual, sev, prio, detector, fixer, found, closed, evidence, note):
    return [bid, title, module, env, steps, expected, actual, sev, prio, "Closed", detector, fixer, found, closed,
            evidence, note]


# Only real, documented defects; every row cites its source in "Bằng chứng" and "Ghi chú".
DEFECTS = [
    D("DEF-001", "Nhánh 503 của /api/readyz bị optimizer xóa khỏi bản build production", "apps/web — Readiness",
      "next build production (.next/server)", "1. next build\n2. Kiểm tra bundle .next/server/** của /api/readyz",
      "Có nhánh trả 503 khi pod đang drain", "Terser loại bỏ nhánh 503 (biến let bị nhân bản giữa 2 bundle)",
      "Critical", "P0", "Kiểm tra build artifact (gates.sh C4.5)", DEV, "", "",
      "Gate C4.5 .github/scripts/gates.sh (commit bdbbea8)", f"Nguồn: {DL} DEF-001"),
    D("DEF-002", "process.once('SIGTERM') làm SIGTERM thứ hai giết pod với exit 143", "apps/web — instrumentation.ts",
      "Container Linux chạy --init", "1. docker run --init web\n2. docker kill -s SIGTERM (t=0)\n3. SIGTERM lần 2 (t=2s)",
      "Tiếp tục drain 5s, thoát ExitCode 0", "Tiến trình thoát exit 143 ngay ở SIGTERM thứ hai",
      "High", "P1", "Kiểm thử container Linux", DEV, "", "", "apps/web/src/instrumentation.ts (process.on)",
      f"Nguồn: {DL} DEF-002"),
    D("DEF-003", "Lệch khóa sessionStorage token phòng chờ giữa WaitingRoom và Checkout", "apps/web — queue-token.ts",
      "Build production + Playwright Chromium", "1. Vào phòng chờ đến ADMITTED\n2. Chuyển sang trang giữ vé",
      "Gửi header X-Queue-Token, giữ vé được", "CheckoutView đọc null, không gửi X-Queue-Token, khách bị chặn",
      "Critical", "P0", "Playwright E2E EV-198 (B1)", DEV, "", "2026-10-13",
      "Commit 6548522, PR #50; TC-BF-04", f"Nguồn: {DL} DEF-003"),
    D("DEF-004", "Client gọi /v1/** theo URL tương đối vào origin web thay vì gateway", "apps/web — API clients",
      "Build production + Playwright Chromium", "1. Giữ vé / thanh toán trên bản build production",
      "Request đi tới NEXT_PUBLIC_API_BASE (gateway)", "Request /v1/** đi vào Next.js server, trả 404",
      "Critical", "P0", "Playwright E2E EV-198 (B2)", DEV, "", "2026-10-13",
      "Commit 5ec1133, PR #50; TC-BF-13, TC-BF-14", f"Nguồn: {DL} DEF-004"),
    D("DEF-005", "Trang thanh toán không đọc tierId/quantity trên URL nên sai tiền", "apps/web — checkout-view.tsx",
      "Build production + Playwright Chromium", "1. Giữ 2 vé All-Access\n2. Sang /checkout/{id}/payment",
      "\"All-Access Executive Pass\", 2 vé, 5.000.000 đ", "Hiển thị hạng vé đầu tiên × 1",
      "High", "P1", "Playwright E2E EV-198 (B3)", DEV, "", "2026-10-13",
      "Commit 64885db, PR #50; TC-BF-05", f"Nguồn: {DL} DEF-005"),
    D("DEF-006", "vitest.config.ts tính cả file .test.* vào coverage", "apps/web — cấu hình test", "npm run test:coverage",
      "1. npm run test:coverage", "Coverage chỉ tính mã nguồn sản phẩm", "Coverage bị thổi phồng do gồm file test",
      "Medium", "P2", "Code review & coverage audit", DEV, "", "2026-10-05", "Commit a8fb8c9",
      f"Nguồn: {DL} DEF-006"),
    D("DEF-007", "Kiểm tra max_per_identity chỉ đếm đơn PAID, bỏ sót HELD/PAYMENT_PENDING", "services/ticketing — BR-O4",
      "Backend", "1. Giữ nhiều đơn song song (HELD) vượt hạn mức", "Bị chặn 422 /problems/per-identity-limit",
      "Lách được giới hạn vé/người", "High", "P1", "Review nghiệp vụ EV-130", "QuocThang", "", "2026-10-14",
      "Commit f947bad (EV-130); TC-PC-04", f"Nguồn: {DL} DEF-007"),
    D("DEF-008", "Windows phân giải localhost ra ::1 gây ECONNREFUSED khi chạy E2E", "Môi trường Windows / Playwright",
      "Windows 11", "1. BASE_URL=http://localhost:3000\n2. Chạy i18n.spec.ts", "Test kết nối được server",
      "4 test lỗi ECONNREFUSED ::1:3000", "Low", "P3", "Playwright E2E", DEV, "", "",
      "Dùng BASE_URL=http://127.0.0.1:3000", f"Nguồn: {DL} DEF-008 (lỗi môi trường)"),
    D("DEF-009", "Cache .next/types cũ khi đổi nhánh làm hỏng tsc --noEmit", "Môi trường dev / build cache", "Dev local",
      "1. Đổi nhánh Git\n2. Chạy .github/scripts/gates.sh", "Typecheck pass", "tsc lỗi do route type cũ",
      "Low", "P3", "gates.sh C4.1", DEV, "", "", "Xóa apps/web/.next trước khi chạy gates.sh",
      f"Nguồn: {DL} DEF-009 (lỗi môi trường)"),
    D("DEF-010", "Data race trong CreateHold: mọi request dùng chung một math/rand.Rand", "services/ticketing — giữ vé",
      "go test -race (golang:1.25)", "1. Nhiều khách giữ ghế đồng thời\n2. go test -race",
      "Không có data race", "11 × WARNING: DATA RACE", "High", "P1",
      "Test domain/app (backend-debt integration-report §3)", DEV, "2026-10-08", "2026-10-08",
      "Commit f74348b, PR #30; TestCreateHold_NhieuKhachGiuGheDongThoi_KhongDuocDataRace", f"Nguồn: {BB} §1"),
    D("DEF-011", "BR-Q5: rate override của Ops không được giữ, AIMD ghi đè ở tick kế tiếp",
      "services/waitingroom — admit controller", "go test", "1. Ops đặt rate 0/s để dừng khẩn cấp\n2. Chờ 3 tick",
      "Không thả thêm ai cho tới khi Ops bỏ override", "3 tick sau vẫn thả 60 người", "High", "P1",
      "Test domain/app (backend-debt integration-report §3)", DEV, "2026-10-08", "2026-10-08",
      "Commit bbc9979, PR #30; TestSetRateOverride_ZeroPausesAdmissionOnNextTicks", f"Nguồn: {BB} §2"),
    D("DEF-012", "BR-O3: web báo 'hold cũ sẽ bị huỷ' nhưng backend trả lại hold cũ nguyên vẹn",
      "apps/web — ticket-tier-card / BR-O3", "Web + ticketing", "1. Đang có hold ở một hạng vé\n2. Chọn hạng vé khác",
      "Thông báo đúng hành vi hệ thống", "Cảnh báo huỷ hold cũ, nhưng nhận lại hold cũ và không đổi hạng được",
      "Medium", "P2", "Rà soát BR-O3 (business-bugs)", DEV, "2026-10-08", "2026-10-08",
      "Commits d0a6bdc, 18e033e, f4b5faf, PR #31", f"Nguồn: {BB} §4"),
    D("DEF-013", "rate_per_sec nhận literal không phải số nguyên (1e2, 100.0, -0); -0 bị trả lại",
      "services/waitingroom — Ops override API", "API PUT override", "1. PUT override với rate_per_sec=1e2 / -0",
      "400, chỉ nhận số nguyên thuần", "Được chấp nhận; -0 được echo lại", "Medium", "P3",
      "Review (challenger) ops-warroom X-1", DEV, "2026-11-20", "2026-11-20", "Commits 7e19ef3, 84d623b, PR #99",
      f"Nguồn: {OW}/findings-challenge.json X-1 (review: minor)"),
    D("DEF-014", "Auditor panic sau khi đã áp override: không có log lỗi audit", "services/waitingroom — Ops override",
      "Unit test", "1. Auditor panic sau bước ghi Redis", "Coi là audit thất bại, ghi ERROR có actor/action/reason",
      "Override vẫn áp nhưng không có dòng ERROR audit", "Medium", "P2", "Review (challenger) ops-warroom X-2", DEV,
      "2026-11-20", "2026-11-20", "Commit f83a9d5, PR #99", f"Nguồn: {OW}/findings-challenge.json X-2 (review: minor)"),
    D("DEF-015", "Phản hồi PUT override không dựng từ giá trị đã lưu (DELETE đồng thời / đọc lại lỗi)",
      "services/waitingroom — Ops override", "Unit test", "1. PUT override đồng thời với DELETE",
      "Phản hồi phản ánh trạng thái đã lưu", "Trả active:true với rate vừa gửi", "Medium", "P3",
      "Review ops-warroom X-3, R2-3", DEV, "2026-11-20", "2026-11-21", "Commits 84167b1, 94c3ae7, PR #99",
      f"Nguồn: {OW}/findings-challenge.json X-3; findings-round2.json R2-3 (review: minor)"),
    D("DEF-016", "Lý do override bắt buộc có thể rỗng về mặt hiển thị (zero-width, NUL, bidi)",
      "services/waitingroom — Ops override reason (+ apps/web)", "API + web",
      "1. PUT override với reason gồm 3 ký tự zero-width (hoặc chứa \\u0000)",
      "400, lý do phải có nội dung hiển thị; không lưu ký tự điều khiển",
      "Qua được kiểm tra 3..200; reason chứa NUL làm insert audit_logs lỗi trong khi override vẫn áp", "Medium", "P2",
      "Review ops-warroom X-4, R-1, X2-1, R2-1", DEV, "2026-11-20", "2026-11-21",
      "Commits 6a38b28, 4dbf994, 2bd1537, PR #99",
      f"Nguồn: {OW}/findings-challenge.json X-4; findings-review.json R-1; findings-challenge2.json X2-1; "
      "findings-round2.json R2-1 (review: minor)"),
    D("DEF-017", "PUT đồng thời: dòng audit của operator A ghi rate/action của operator B",
      "services/waitingroom — audit Ops override", "Unit test đồng thời", "1. Operator A PUT 500\n2. Operator B PUT cùng lúc",
      "Audit của A ghi đúng lệnh A gửi", "Audit của A ghi rate/action của B (ghi sai người)", "Medium", "P2",
      "Review (challenger) ops-warroom X2-2", DEV, "2026-11-21", "2026-11-21", "Commit 4dbf994, PR #99",
      f"Nguồn: {OW}/findings-challenge2.json X2-2 (review: minor)"),
    D("DEF-018", "decodeStrict cho phép khóa JSON trùng (last-wins) và không phân biệt hoa thường",
      "services/waitingroom — Ops override API", "API", "1. PUT body có khóa rate_per_sec lặp lại hoặc RATE_PER_SEC",
      "400", "Được chấp nhận", "Low", "P3", "Review (challenger) ops-warroom X2-4", DEV, "2026-11-21", "2026-11-21",
      "Commit 94c3ae7, PR #99", f"Nguồn: {OW}/findings-challenge2.json X2-4 (review: nit)"),
    D("DEF-019", "generated_at bị cắt về giây, cộng cache 2s làm tuổi nguồn trên war room vượt ngưỡng",
      "services/ticketing — Ops stats", "API", "1. Gọi API ops stats liên tục", "generated_at có độ chính xác dưới giây",
      "Bị cắt về nguyên giây", "Low", "P3", "Review ops-warroom R-3", DEV, "2026-11-20", "2026-11-20",
      "Commit adf7a96, PR #99", f"Nguồn: {OW}/findings-review.json R-3 (review: minor)"),
    D("DEF-020", "Web coi kết quả ghi là 'đã ghi audit' khi thiếu/không rõ trường audit (fail-open)",
      "apps/web — ops-service.ts", "Web", "1. Backend trả 200 thiếu trường audit", "Báo audit không xác định/lỗi",
      "Hiển thị là đã ghi audit; body lỗi ném TypeError thô", "Medium", "P2", "Review ops-warroom R-4, X-6", DEV,
      "2026-11-20", "2026-11-20", "Commit b7d8264, PR #99",
      f"Nguồn: {OW}/findings-review.json R-4; findings-challenge.json X-6 (review: minor)"),
    D("DEF-021", "401 thường trên war room/sales không đưa người dùng tới đăng nhập", "apps/web — war room, sales",
      "Web", "1. Phiên hết hạn\n2. Thao tác ghi / đọc trên war room", "Hiện lời nhắc đăng nhập",
      "Ghi báo 'Không có quyền'; đọc chỉ báo 'unavailable'", "Low", "P3", "Review ops-warroom X-7, R-5", DEV,
      "2026-11-20", "2026-11-20", "Commits b7d8264, 490d176, PR #99",
      f"Nguồn: {OW}/findings-challenge.json X-7; findings-review.json R-5 (review: minor)"),
    D("DEF-022", "Kiểm tra chủ sở hữu so sánh UUID phân biệt hoa thường", "services/ticketing — sales ownership",
      "API", "1. Gọi API sales với X-Identity-Id viết hoa của chính organizer", "Được phép (cùng UUID)",
      "Bị từ chối", "Low", "P3", "Review (challenger) ops-warroom X-8", DEV, "2026-11-20", "2026-11-20",
      "Commit c95b718, PR #99", f"Nguồn: {OW}/findings-challenge.json X-8 (review: minor)"),
    D("DEF-023", "ai-worker kiểm tra danh tính Ops lỏng hơn các service Go (trim khoảng trắng, nhận id bất kỳ)",
      "services/ai-worker — Ops identity", "API", "1. Gửi header role có khoảng trắng / identity id không hợp lệ",
      "Từ chối như authx.PrincipalFromHeaders", "Được chấp nhận", "Low", "P3",
      "Review (challenger) ops-warroom X-9", DEV, "2026-11-20", "2026-11-20", "Commit 5894d6a, PR #99",
      f"Nguồn: {OW}/findings-challenge.json X-9 (review: minor)"),
    D("DEF-024", "TRUSTED_PROXY_CIDRS chỉ chặn /0: 0.0.0.0/1,128.0.0.0/1 vẫn tin toàn bộ Internet",
      "services/gateway — trusted proxy", "Cấu hình gateway",
      "1. TRUSTED_PROXY_CIDRS=0.0.0.0/1,128.0.0.0/1\n2. Khởi động gateway",
      "Từ chối prefix quá rộng (sàn IPv4 /8, IPv6 /7), dừng khởi động", "Nạp được, mọi X-Forwarded-For được tin",
      "Medium", "P2", "Review ops gateway-trusted-proxy C-1, R-1", DEV, "2026-11-21", "2026-11-21",
      "Commit 20fd483, PR #100", f"Nguồn: {GW}/findings-challenge.json C-1; findings-review.json R-1 (review: minor)"),
    D("DEF-025", "X-Real-IP, True-Client-IP, X-Original-Forwarded-For do client gửi vẫn tới upstream",
      "services/gateway — proxy", "API qua gateway", "1. Gửi request kèm X-Real-IP giả", "Header bị loại trước khi chuyển tiếp",
      "Header tới upstream nguyên vẹn", "Medium", "P2", "Review (challenger) gateway-trusted-proxy C-3", DEV,
      "2026-11-21", "2026-11-21", "Commit c45c4f9, PR #100",
      f"Nguồn: {GW}/findings-challenge.json C-3 (review: minor)"),
    D("DEF-026", "parseAddr chấp nhận dạng XFF sai đặc tả (IPv4 trong ngoặc vuông, port không kiểm tra)",
      "services/gateway — clientip", "Unit test", "1. Gửi X-Forwarded-For: [1.2.3.4] hoặc 1.2.3.4:abc",
      "Phần tử bị coi là malformed", "Được chấp nhận", "Low", "P3", "Review gateway-trusted-proxy R-2, C-5", DEV,
      "2026-11-21", "2026-11-21", "Commit 20fd483, PR #100",
      f"Nguồn: {GW}/findings-review.json R-2; findings-challenge.json C-5"),
    D("DEF-027", "Dòng mới ở cuối TRUSTED_PROXY_CIDRS làm gateway thoát khi khởi động", "services/gateway — config",
      "Cấu hình gateway (ConfigMap/Secret)", "1. TRUSTED_PROXY_CIDRS có ký tự \\n ở cuối\n2. Khởi động gateway",
      "Bỏ CR/LF, khởi động bình thường", "Gateway thoát lúc khởi động", "Low", "P3",
      "Review (challenger) gateway-trusted-proxy C-7", DEV, "2026-11-21", "2026-11-21", "Commit 20fd483, PR #100",
      f"Nguồn: {GW}/findings-challenge.json C-7 (review: nit)"),
]
# Dates for DEF-001..009 are left blank where defect-log.md does not state them.

EXCLUDED = [
    ("ai-anthropic: moderation fail-open, lộ API key", "PR #101 (draft) chưa merge vào develop — không đưa vào log"),
    ("antibot: các lỗi circuit breaker", "Nằm trên nhánh chưa merge — không đưa vào log"),
    ("ops-warroom X-5 (encoded dot-segment ở gateway)", "Không có commit sửa trong develop (pre-existing, no bypass)"),
    ("gateway C-2/R-3 (bucket IPv6 /128), C-4 (pod-CIDR trust)", "Deferred, chưa sửa — xem deferred.md"),
]


def build_defects(out: Path):
    rows = [list(r) for r in DEFECTS]
    extra = read_csv(OUT / "new_defects.csv")
    n = len(rows)
    for r in extra:
        n += 1
        vals = [pick(r, h) for h in DEF_HEAD]
        if not vals[0]:
            vals[0] = f"DEF-{n:03d}"
        if not vals[9]:
            vals[9] = "New"
        rows.append(vals)
    wb = Workbook()
    ws = wb.active
    ws.title = "Defect Log"
    widths(ws, dict(zip("ABCDEFGHIJKLMNOP", [10, 40, 26, 20, 36, 30, 32, 13, 10, 11, 26, 14, 13, 13, 32, 42])))
    cell(ws, "A1", f"DEFECT LOG — {PROJECT}", TITLE, border=False)
    cell(ws, "A2", "Chỉ ghi lỗi thật đã được tài liệu hoá; mỗi dòng ghi nguồn (file + ID hoặc PR/commit). "
         "Lỗi mới từ Postman/Selenium/JMeter: thêm vào tests/report/new_defects.csv rồi chạy lại build_excel.py.",
         NORMAL, border=False)
    for i, h in enumerate(DEF_HEAD, 1):
        cell(ws, f"{get_column_letter(i)}4", h, BOLD, GREEN, CENTER)
    ws.freeze_panes = "C5"
    for r, vals in enumerate(rows, 5):
        for i, v in enumerate(vals, 1):
            cell(ws, f"{get_column_letter(i)}{r}", v or None, NORMAL, None,
                 CENTER if i in (1, 8, 9, 10, 13, 14) else LEFT)
    last = 5 + len(rows) + 200
    for r in range(5 + len(rows), 5 + len(rows) + 10):
        for i in range(1, 17):
            cell(ws, f"{get_column_letter(i)}{r}")
    for col, opts in (("H", SEVERITIES), ("J", STATUSES)):
        dv = DataValidation(type="list", formula1='"' + ",".join(opts) + '"', allow_blank=True)
        ws.add_data_validation(dv)
        dv.add(f"{col}5:{col}{last}")
    ws.auto_filter.ref = f"A4:P{4 + len(rows)}"

    sm = wb.create_sheet("Summary", 0)
    widths(sm, {"A": 34, "B": 12, "C": 4, "D": 34, "E": 12})
    cell(sm, "A1", "DEFECT SUMMARY", TITLE, border=False)
    rng = lambda c: f"'Defect Log'!${c}$5:${c}${last}"  # noqa: E731
    r = 3
    for title, col, values in (("Mức độ nghiêm trọng", "H", SEVERITIES), ("Trạng thái", "J", STATUSES)):
        cell(sm, f"A{r}", title, BOLD, GREEN, CENTER)
        cell(sm, f"B{r}", "Số lượng", BOLD, GREEN, CENTER)
        start = r + 1
        for v in values:
            r += 1
            cell(sm, f"A{r}", v)
            cell(sm, f"B{r}", f'=COUNTIF({rng(col)},"{v}")', NORMAL, None, CENTER)
        r += 1
        cell(sm, f"A{r}", "Tổng", BOLD, YELLOW)
        cell(sm, f"B{r}", f"=SUM(B{start}:B{r - 1})", BOLD, YELLOW, CENTER)
        r += 2
    cell(sm, "D3", "Module/Chức năng (nhóm)", BOLD, GREEN, CENTER)
    cell(sm, "E3", "Số lượng", BOLD, GREEN, CENTER)
    modules = sorted({(v[2] or "").split(" — ")[0] for v in rows if v[2]})
    rr = 3
    for m in modules:
        rr += 1
        cell(sm, f"D{rr}", m)
        cell(sm, f"E{rr}", f'=COUNTIF({rng("C")},"{m}")+COUNTIF({rng("C")},"{m} — *")', NORMAL, None, CENTER)
    rr += 1
    cell(sm, f"D{rr}", "Tổng số lỗi", BOLD, YELLOW)
    cell(sm, f"E{rr}", f'=COUNTA({rng("A")})', BOLD, YELLOW, CENTER)

    ex = wb.create_sheet("Excluded")
    widths(ex, {"A": 55, "B": 70})
    cell(ex, "A1", "Không đưa vào log (chưa merge / chưa sửa)", BOLD, GREEN, CENTER)
    cell(ex, "B1", "Lý do", BOLD, GREEN, CENTER)
    for i, (a, b) in enumerate(EXCLUDED, 2):
        cell(ex, f"A{i}", a)
        cell(ex, f"B{i}", b)
    wb.save(out)
    print(f"{out.name}: {len(DEFECTS)} documented defect(s) + {len(extra)} from new_defects.csv")


def main() -> int:
    OUT.mkdir(parents=True, exist_ok=True)
    build_testcase_book(ROOT / "tests/postman/testcases.csv", ROOT / "tests/postman",
                        OUT / "EventFlow_Testcase_API.xlsx", "API")
    build_testcase_book(ROOT / "tests/selenium/testcases.csv", ROOT / "tests/selenium",
                        OUT / "EventFlow_Testcase_UI.xlsx", "UI")
    build_performance(OUT / "EventFlow_Performance.xlsx")
    build_defects(OUT / "EventFlow_DefectLog.xlsx")
    return 0


if __name__ == "__main__":
    sys.exit(main())
