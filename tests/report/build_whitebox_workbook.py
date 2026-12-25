"""Build EventFlow_Testcase_WhiteBox_RTM_Security.xlsx.

Sheets: Report, RTM, WB-CreateHold, WB-PollInterval, LOOP, ST-EventLifecycle, SEC.
Trang thai Pass/Fail lay tu log go test that (raw/whitebox) va probe that (raw/security).
Run: uvx --with openpyxl python tests/report/build_whitebox_workbook.py
"""
from pathlib import Path

from openpyxl import Workbook
from openpyxl.styles import Alignment, Border, Font, PatternFill, Side

import report_data as d

OUT = Path(__file__).parent / "EventFlow_Testcase_WhiteBox_RTM_Security.xlsx"  # gom ca UC va EXP
F = Font(name="Times New Roman", size=12)
FB = Font(name="Times New Roman", size=12, bold=True)
FT = Font(name="Times New Roman", size=16, bold=True)
HEAD = PatternFill("solid", fgColor="BDD7EE")
GREEN = PatternFill("solid", fgColor="D9EAD3")
RED = PatternFill("solid", fgColor="F4CCCC")
GREY = PatternFill("solid", fgColor="EDEDED")
S = Side(style="thin")
BOX = Border(left=S, right=S, top=S, bottom=S)
WRAP = Alignment(wrap_text=True, vertical="top")
CENTER = Alignment(wrap_text=True, vertical="center", horizontal="center")


def sheet(wb, name, title, note, head, rows, widths, status_col=None):
    ws = wb.create_sheet(name)
    ws["A1"] = title
    ws["A1"].font = FT
    ws["A2"] = note
    ws["A2"].font = F
    for j, h in enumerate(head, 1):
        c = ws.cell(row=4, column=j, value=h)
        c.font, c.fill, c.border, c.alignment = FB, HEAD, BOX, CENTER
    for i, r in enumerate(rows, 5):
        for j, v in enumerate(r, 1):
            c = ws.cell(row=i, column=j, value=v)
            c.font, c.border, c.alignment = F, BOX, WRAP
        if status_col is not None:
            c = ws.cell(row=i, column=status_col)
            c.fill = GREEN if str(c.value).startswith("Pass") else RED
    for j, w in enumerate(widths):
        ws.column_dimensions[chr(65 + j)].width = w
    ws.freeze_panes = "A5"
    return ws


def main():
    res = d.load_results()
    st = lambda key: "Pass" if res.get(key) == "PASS" else ("Fail" if res.get(key) == "FAIL" else "Not Run")

    wb = Workbook()
    wb.remove(wb.active)

    # WB-CreateHold
    ch_rows = []
    for pid, path, data, exp, goal in d.BASIS_CREATEHOLD:
        key = next((k for k in res if k.startswith(f"TestCreateHold_BasisPaths/{pid}_")), "")
        ch_rows.append((f"WB-CH-{pid}", path, data, exp, goal, st(key)))
    c = d.CFG_CREATEHOLD
    sheet(wb, "WB-CreateHold", "KIỂM THỬ HỘP TRẮNG - CreateHold.execute (ticketing)",
          f"CFG: N = {c['N']}, E = {c['E']}, D = {c['D']} → V(G) = E - N + 2 = {c['E']-c['N']+2} = D + 1 = {c['D']+1} = R. "
          "Test: services/ticketing/internal/app/create_hold_basis_path_test.go. Độ phủ câu lệnh hàm execute: 100%.",
          ["Mã", "Đường đi (nút CFG)", "Dữ liệu vào", "Kết quả mong đợi", "Mục tiêu", "Trạng thái"], ch_rows,
          [12, 48, 36, 38, 30, 11], status_col=6)

    po_rows = []
    for pid, path, data, exp, goal in d.BASIS_POLL:
        key = next((k for k in res if k.startswith(f"TestPollInterval_BasisPaths/{pid}_")), "")
        po_rows.append((f"WB-PI-{pid}", path, data, exp, goal, st(key)))
    c = d.CFG_POLL
    sheet(wb, "WB-PollInterval", "KIỂM THỬ HỘP TRẮNG - PollInterval (waitingroom)",
          f"CFG: N = {c['N']}, E = {c['E']}, D = {c['D']} → V(G) = E - N + 2 = {c['E']-c['N']+2} = D + 1 = {c['D']+1} = R. "
          "Test: services/waitingroom/internal/domain/position_basis_path_test.go. Độ phủ câu lệnh: 100%.",
          ["Mã", "Đường đi (nút CFG)", "Dữ liệu vào", "Kết quả mong đợi", "Mục tiêu", "Trạng thái"], po_rows,
          [12, 30, 32, 22, 26, 11], status_col=6)

    lp_rows = []
    loop_keys = sorted(k for k in res if k.startswith("TestSubmitForReview_LoopTesting/"))
    for (lid, n, data, exp), key in zip(d.LOOP, loop_keys):
        lp_rows.append((lid, n, data, exp, st(key)))
    sheet(wb, "LOOP", "KIỂM THỬ VÒNG LẶP - SubmitForReview (event, BR-E1)",
          "Vòng lặp duyệt hạng vé; số lần lặp 0, 1, 2, m, n. Bổ sung, không thuộc basis path.",
          ["Mã", "Số lần lặp", "Dữ liệu", "Kết quả mong đợi", "Trạng thái"], lp_rows, [12, 16, 34, 28, 11], status_col=5)

    st_rows = []
    for s in d.ST_STATES:
        for e in d.ST_EVENTS:
            to = d.ST_VALID[s].get(e)
            key = f"TestEventLifecycle_StateTransitionTable/{s}_{e}"
            st_rows.append((f"ST-{d.ST_STATES.index(s)+1:02d}{d.ST_EVENTS.index(e)+1:02d}", s, e,
                            to or "- (không hợp lệ)", "Hợp lệ (0-switch)" if to else "Ca âm: ErrInvalidStateTransition, giữ nguyên trạng thái", st(key)))
    sheet(wb, "ST-EventLifecycle", "KIỂM THỬ CHUYỂN TRẠNG THÁI - Vòng đời sự kiện",
          "9 trạng thái × 9 sự kiện = 81 ô: 19 chuyển tiếp hợp lệ, 62 ô không hợp lệ. "
          "Test: services/event/internal/domain/event_state_transition_test.go",
          ["Mã", "Trạng thái nguồn", "Sự kiện", "Trạng thái đích", "Loại ca", "Trạng thái"], st_rows,
          [12, 20, 18, 24, 44, 11], status_col=6)

    sec_rows = [(i, cat, desc, exp, act, r) for i, cat, desc, exp, act, r in d.SEC_PROBES]
    ws = sheet(wb, "SEC", "KIỂM THỬ BẢO MẬT (OWASP Top 10 2021)",
               "Chạy thủ công bằng curl trên stack cục bộ; log: tests/report/raw/security/probes.txt. Chỉ chạy trên localhost.",
               ["Mã", "Nhóm OWASP", "Mô tả / payload", "Kết quả mong đợi", "Kết quả thực tế", "Trạng thái"], sec_rows,
               [10, 24, 44, 32, 40, 18], status_col=6)
    r0 = 5 + len(sec_rows) + 1
    ws.cell(row=r0, column=1, value="Ca bảo mật đã có trong bộ Postman (đã chạy, đạt)").font = FB
    for i, (cat, ids) in enumerate(d.SEC_EXISTING, r0 + 1):
        a = ws.cell(row=i, column=2, value=cat)
        b = ws.cell(row=i, column=3, value=ids)
        for c in (a, b):
            c.font, c.border, c.alignment = F, BOX, WRAP
        ws.merge_cells(start_row=i, start_column=3, end_row=i, end_column=6)

    ws = sheet(wb, "UC", "KIỂM THỬ THEO CA SỬ DỤNG (USE CASE TESTING)",
               "Đặc tả ca sử dụng; kịch bản ở bảng dưới. Chạy thật: deploy/scripts/demo.sh, log tests/report/raw/usecase/uc01-demo-run.txt (37/37 bước đạt).",
               ["Mã", "Tên ca sử dụng", "Tác nhân", "Tiền điều kiện", "Luồng chính", "Luồng thay thế", "Ngoại lệ", "Hậu điều kiện"],
               d.USECASES, [8, 20, 22, 24, 50, 34, 34, 26])
    r0 = 5 + len(d.USECASES) + 1
    for j, h in enumerate(["Mã kịch bản", "Kịch bản", "Bằng chứng thực thi", "Trạng thái"], 1):
        c = ws.cell(row=r0, column=j, value=h)
        c.font, c.fill, c.border, c.alignment = FB, HEAD, BOX, CENTER
    for i, r in enumerate(d.UC_SCENARIOS, r0 + 1):
        for j, v in enumerate(r, 1):
            c = ws.cell(row=i, column=j, value=v)
            c.font, c.border, c.alignment = F, BOX, WRAP
        ws.cell(row=i, column=4).fill = GREEN if r[3] == "Đạt" else RED

    ws = sheet(wb, "EXP", "KIỂM THỬ KHÁM PHÁ (EXPLORATORY TESTING)",
               "Phiên có charter và giới hạn thời gian; mọi thao tác được ghi lại và chạy lại lần 2 cho kết quả giống hệt "
               "(tests/exploratory/explore.py; log raw/exploratory/sessions-run1.json, sessions-run2.json).",
               ["Phiên", "Charter (mục tiêu khám phá)", "Thời lượng", "Số thao tác", "Lỗi tìm được"], d.EXP_CHARTERS, [10, 60, 12, 22, 34])
    r0 = 5 + len(d.EXP_CHARTERS) + 1
    for j, h in enumerate(["Mã lỗi", "Phát hiện", "Thao tác", "Mức độ"], 1):
        c = ws.cell(row=r0, column=j, value=h)
        c.font, c.fill, c.border, c.alignment = FB, HEAD, BOX, CENTER
    for i, r in enumerate(d.EXP_FINDINGS, r0 + 1):
        for j, v in enumerate(r, 1):
            c = ws.cell(row=i, column=j, value=v)
            c.font, c.border, c.alignment = F, BOX, WRAP

    rtm_rows = [(r[0], r[1], r[2], r[3], r[4], r[5], d.rtm_status(r)) for r in d.RTM]
    ws = sheet(wb, "RTM", "MA TRẬN TRUY VẾT YÊU CẦU (RTM)",
               "Yêu cầu: luật nghiệp vụ trong docs/01-nghiep-vu.md. Cột Unit/Integration: số tệp test có ghi mã BR (grep). "
               "API: tests/postman/testcases.csv; UI: tests/selenium/testcases.csv.",
               ["Mã yêu cầu", "Yêu cầu (rút gọn)", "Unit / Integration", "API (Postman)", "UI / E2E (Selenium)", "Khác", "Trạng thái truy vết"],
               rtm_rows, [12, 36, 16, 26, 20, 34, 16])
    for i, r in enumerate(rtm_rows, 5):
        c = ws.cell(row=i, column=7)
        c.fill = GREEN if r[6] == "Đã phủ" else (GREY if r[6] == "Một phần" else RED)

    # Report sheet first
    rep = wb.create_sheet("Report", 0)
    rep["A1"] = "TỔNG HỢP KIỂM THỬ HỘP TRẮNG, CHUYỂN TRẠNG THÁI, BẢO MẬT, CA SỬ DỤNG, KHÁM PHÁ VÀ RTM"
    rep["A1"].font = FT
    head = ["Sheet", "Kỹ thuật", "Tổng ca", "Pass", "Fail", "Not Run"]
    for j, h in enumerate(head, 1):
        c = rep.cell(row=3, column=j, value=h)
        c.font, c.fill, c.border, c.alignment = FB, HEAD, BOX, CENTER
    summary = [("WB-CreateHold", "Basis path, phủ nhánh", [r[-1] for r in ch_rows]),
               ("WB-PollInterval", "Basis path + BVA", [r[-1] for r in po_rows]),
               ("LOOP", "Kiểm thử vòng lặp", [r[-1] for r in lp_rows]),
               ("ST-EventLifecycle", "Chuyển trạng thái (0-switch + ca âm)", [r[-1] for r in st_rows]),
               ("SEC", "Bảo mật OWASP (probe thủ công)", [r[-1] for r in sec_rows]),
               ("UC", "Kiểm thử theo ca sử dụng", ["Pass" if r[3] == "Đạt" else "Fail" for r in d.UC_SCENARIOS])]
    for i, (n, k, sts) in enumerate(summary, 4):
        vals = [n, k, len(sts), sum(s.startswith("Pass") for s in sts), sum(s.startswith("Fail") for s in sts), sum(s == "Not Run" for s in sts)]
        for j, v in enumerate(vals, 1):
            c = rep.cell(row=i, column=j, value=v)
            c.font, c.border, c.alignment = F, BOX, WRAP
    i += 2
    rep.cell(row=i, column=1, value="RTM: số yêu cầu theo trạng thái truy vết").font = FB
    for k in ("Đã phủ", "Một phần", "Chưa truy vết"):
        i += 1
        rep.cell(row=i, column=1, value=k).font = F
        rep.cell(row=i, column=3, value=sum(d.rtm_status(r) == k for r in d.RTM)).font = F
    for j, w in enumerate([22, 38, 10, 10, 10, 10]):
        rep.column_dimensions[chr(65 + j)].width = w

    wb.save(OUT)
    print("wrote", OUT)
    for n, k, sts in summary:
        print(f"  {n}: {len(sts)} ca, pass {sum(s.startswith('Pass') for s in sts)}, fail {sum(s.startswith('Fail') for s in sts)}, not run {sum(s=='Not Run' for s in sts)}")


if __name__ == "__main__":
    main()
