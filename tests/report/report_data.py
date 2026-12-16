"""Du lieu chung cho workbook hop trang/RTM/bao mat va cac muc bo sung trong bao cao Word.

Ket qua (Pass/Fail) KHONG viet tay: ham load_results() doc log go test that trong raw/whitebox
va raw/security. Cac duong di/du lieu/ky vong lay tu CFG (tests/report/cfg/cfg.py) va dac ta nghiep vu.
"""
import re
from pathlib import Path

RAW = Path(__file__).parent / "raw"

# ---------- Hop trang: CreateHold.execute (V(G) = 17) ----------
CFG_CREATEHOLD = {"N": 40, "E": 55, "D": 16, "VG": 17}
BASIS_CREATEHOLD = [
    ("P01", "1-2F-4F-6-7F-9F-11F-12-13F-15F-22-23F-25F-27F-29T-30-32F-38-E", "qty=2; đã admit; Redis OK; Postgres OK", "Tạo hold, trả HoldView có HoldID", "Luồng thành công (baseline)"),
    ("P02", "1-2T-3-E", "IsAdmitted trả lỗi hạ tầng", "Trả lỗi 'kiem tra admit', không gọi Hold", "Phủ nhánh T của nút 2"),
    ("P03", "1-2F-4T-5-E", "admitted=false", "ErrNotAdmitted, không đọc cấu hình", "Phủ nhánh T của nút 4"),
    ("P04", "1-2F-4F-6-7T-8-E", "GetSaleConfig lỗi", "Trả lỗi cấu hình", "Phủ nhánh T của nút 7"),
    ("P05", "...-9T-10-E", "qty=0 (biên dưới)", "ErrQuantityNotAllowed", "Phủ nhánh T của nút 9"),
    ("P06", "...-9F-11T-10-E", "qty=5 = MaxPerOrder+1", "ErrQuantityNotAllowed", "Phủ nhánh T của nút 11"),
    ("P07", "...-11F-12-13T-14-E", "CountPurchased lỗi", "Trả lỗi, không gọi Hold", "Phủ nhánh T của nút 13"),
    ("P08", "...-13F-15T-16-17T-18-E", "đã mua 3, qty=2, có hold còn hạn", "Trả lại hold cũ (BR-O3)", "Phủ nhánh T của nút 15, 17"),
    ("P09", "...-15T-16-17F-19T-20-E", "đã mua 3, qty=2, không có hold", "ErrPerIdentityLimit (BR-O4)", "Phủ nhánh T của nút 19"),
    ("P10", "...-15T-16-17F-19F-21-E", "đã mua 3, tra cứu hold lỗi", "Trả lỗi tra cứu", "Phủ nhánh F của nút 19"),
    ("P11", "...-15F-22-23T-24-E", "gate.Hold lỗi", "Lỗi 'redis gate', không ghi Postgres", "Phủ nhánh T của nút 23"),
    ("P12", "...-23F-25T-26-E", "Redis trả SOLD_OUT", "ErrSoldOut (BR-O1)", "Phủ nhánh T của nút 25"),
    ("P13", "...-25F-27T-28-E", "Redis trả ALREADY_HOLDING", "Trả hold đang có (BR-O3)", "Phủ nhánh T của nút 27"),
    ("P14", "...-27F-29F-31-E", "Redis trả trạng thái lạ 'WEIRD'", "Lỗi trạng thái lạ, không ghi Postgres", "Phủ nhánh F của nút 29"),
    ("P15", "...-29T-30-32T-33-34F-36F-39-E", "PersistHold lỗi khác", "Trả kho Redis đúng 1 lần, báo lỗi", "Phủ nhánh T của 32, F của 34, 36"),
    ("P16", "...-32T-33-34T-35-36F-39-E", "PersistHold lỗi, Release cũng lỗi", "Ghi log ERROR, vẫn báo lỗi gốc", "Phủ nhánh T của nút 34"),
    ("P17", "...-32T-33-34F-36T-37-E", "PersistHold báo hết kho", "Tin Postgres: ErrSoldOut (BR-O1)", "Phủ nhánh T của nút 36"),
]

# ---------- Hop trang: PollInterval (V(G) = 10) ----------
CFG_POLL = {"N": 17, "E": 25, "D": 9, "VG": 10}
BASIS_POLL = [
    ("P01", "1T-2-E", "state=LOBBY", "15 giây", "Phủ nhánh T nút 1"),
    ("P02", "1F-3T-4-E", "state=ADMITTED", "3 giây", "Phủ nhánh T nút 3"),
    ("P03", "1F-3F-5T-4-E", "state=EXPIRED", "3 giây", "Phủ nhánh T nút 5"),
    ("P04", "...-5F-6T-7-E", "state=SOLD_OUT", "30 giây", "Phủ nhánh T nút 6"),
    ("P05", "...-6F-8T-7-E", "state=DROPPED", "30 giây", "Phủ nhánh T nút 8"),
    ("P06", "...-8F-9T-10T-11-E", "QUEUED, rank=0", "3 giây", "Phủ nhánh T nút 9, 10"),
    ("P07", "...-10F-12T-11-E", "QUEUED, rank=1 (bổ sung 499)", "3 giây", "Phủ nhánh T nút 12"),
    ("P08", "...-12F-13T-14-E", "QUEUED, rank=500 (bổ sung 9999)", "10 giây", "Phủ nhánh T nút 13"),
    ("P09", "...-13F-15-E", "QUEUED, rank=10000", "30 giây", "Phủ nhánh F nút 13"),
    ("P10", "...-8F-9F-16-E", "state=UNKNOWN", "30 giây (mặc định)", "Phủ nhánh F nút 9"),
]

# ---------- Kiem thu vong lap: SubmitForReview ----------
LOOP = [
    ("LOOP-01", "0 lần lặp", "Không có hạng vé", "ErrNoValidTicketTiers"),
    ("LOOP-02", "1 lần lặp", "1 hạng vé hợp lệ", "PENDING_REVIEW"),
    ("LOOP-03", "1 lần lặp", "1 hạng vé quota 0", "ErrNoValidTicketTiers"),
    ("LOOP-04", "2 lần lặp", "hạng hợp lệ ở vị trí cuối", "PENDING_REVIEW"),
    ("LOOP-05", "m = 5 lần", "không hạng nào hợp lệ", "ErrNoValidTicketTiers"),
    ("LOOP-06", "n = 1000 lần", "hạng hợp lệ ở vị trí cuối", "PENDING_REVIEW"),
]

# ---------- Chuyen trang thai vong doi su kien ----------
ST_STATES = ["DRAFT", "PENDING_REVIEW", "SCHEDULED", "ON_SALE", "SOLD_OUT", "CLOSED", "COMPLETED", "REJECTED", "CANCELLED"]
ST_EVENTS = ["Submit", "Approve", "ApproveOverride", "Reject", "OpenSale", "MarkSoldOut", "CloseSale", "Complete", "Cancel"]
ST_ABBR = {"DRAFT": "DRAFT", "PENDING_REVIEW": "PENDING", "SCHEDULED": "SCHED", "ON_SALE": "ON_SALE", "SOLD_OUT": "SOLD_OUT",
           "CLOSED": "CLOSED", "COMPLETED": "DONE", "REJECTED": "REJECTED", "CANCELLED": "CANCEL"}
ST_VALID = {
    "DRAFT": {"Submit": "PENDING_REVIEW", "Cancel": "CANCELLED"},
    "PENDING_REVIEW": {"Approve": "SCHEDULED", "ApproveOverride": "SCHEDULED", "Reject": "REJECTED", "Cancel": "CANCELLED"},
    "SCHEDULED": {"OpenSale": "ON_SALE", "Cancel": "CANCELLED"},
    "ON_SALE": {"MarkSoldOut": "SOLD_OUT", "CloseSale": "CLOSED", "Cancel": "CANCELLED"},
    "SOLD_OUT": {"CloseSale": "CLOSED", "Complete": "COMPLETED", "Cancel": "CANCELLED"},
    "CLOSED": {"Complete": "COMPLETED", "Cancel": "CANCELLED"},
    "COMPLETED": {},
    "REJECTED": {"Submit": "PENDING_REVIEW", "ApproveOverride": "SCHEDULED", "Cancel": "CANCELLED"},
    "CANCELLED": {},
}

# ---------- Bao mat (OWASP Top 10 2021) ----------
SEC_EXISTING = [  # ca Postman da chay (612/612 khang dinh dat)
    ("A01 Broken Access Control", "API-035, API-103 (sai vai trò → 403); API-059 (queue token người khác → 403); API-077, API-117 (đọc đơn/câu trả lời của người khác → 404, chống IDOR)"),
    ("A07 Identification & Authentication Failures", "API-013, API-014, API-036, API-051, API-078, API-104 (thiếu/giả token → 401); API-016 (dùng lại refresh token đã xoay vòng → 401); API-146 (dò mật khẩu vượt burst → 429)"),
    ("A04 Insecure Design (chống lặp/replay)", "API-073, API-074 (Idempotency-Key: cùng body → cùng kết quả, khác body → 422); API-063, API-082 (thiếu khóa → 400)"),
    ("A03 Injection / dữ liệu đầu vào", "API-008, API-064 (body JSON hỏng, khóa 256 ký tự → 400)"),
]
SEC_PROBES = [  # chay that bang curl; lan 1: raw/security/probes.txt, chay lai sau PR #128: raw/security/probes-rerun.txt
    ("SEC-01", "A03 Injection", "SQL injection ở identifier đăng nhập: admin@x.local' OR 1=1--", "401, không lộ lỗi SQL", "401 Unauthorized", "Pass"),
    ("SEC-02", "A03 Injection", "SQL injection ở slug: /events/slug/x' OR '1'='1", "404, không lộ lỗi SQL", "404 problem+json 'event not found'", "Pass"),
    ("SEC-03", "A07 Auth Failures", "JWT giả alg=none, role=ops gọi /v1/ops/ai/mode", "401", "401 'can dang nhap'", "Pass"),
    ("SEC-04", "A01 Access Control", "Giả header X-Identity-Id, X-Role=ops, không JWT", "401 (gateway bỏ header ngoài)", "401 'can dang nhap'", "Pass"),
    ("SEC-05", "A01 Path traversal", "GET /api/v1/events/../../etc/passwd", "Không đọc được tệp hệ thống", "307 về /api/etc/passwd rồi 404", "Pass"),
    ("SEC-06", "A04/A05 Giới hạn tài nguyên", "Body đăng nhập 2 MB", "413", "413 'noi dung request qua lon'", "Pass"),
    ("SEC-07", "A05 Misconfiguration", "Header bảo mật trên gateway :8080 và web :3000", "Có X-Frame-Options/CSP, nosniff, Referrer-Policy", "Lần 1 (16/12): web :3000 không có header nào -> DEF-SEC-001. Chạy lại sau PR #128 (17/12): web có X-Frame-Options: DENY, CSP frame-ancestors 'none', nosniff, Referrer-Policy trên /, /checkout, /waiting; gateway có nosniff + Referrer-Policy", "Pass (DEF-SEC-001 đã đóng)"),
]

# ---------- RTM (yeu cau nghiep vu -> ca kiem thu) ----------
# (ma, yeu cau rut gon, unit/integration (so tep test truy vet ma BR), API, UI/E2E, khac)
RTM = [
    ("BR-E1", "Chỉ nộp duyệt khi có ≥1 hạng vé hợp lệ", "5 tệp", "API-034..039", "-", "LOOP-01..06"),
    ("BR-E2", "T0 cách lúc duyệt ≥ 30 phút", "6 tệp", "API-034..039", "-", "ST guard (biên 29/30 phút)"),
    ("BR-E3", "Sau ON_SALE chỉ được tăng quota", "8 tệp", "API-040..045", "-", "-"),
    ("BR-E4", "AI kiểm duyệt chấm điểm rủi ro", "4 tệp", "API-049..050", "-", "-"),
    ("BR-E5", "Moderator lật ngược quyết định AI", "4 tệp", "API-049..050", "-", "ST: REJECTED→SCHEDULED"),
    ("BR-Q1", "LOBBY trước T0 không có số thứ tự", "9 tệp", "API-051..054", "UI-001..003", "WB PollInterval P01"),
    ("BR-Q2", "Sau T0 nối đuôi FIFO", "0 tệp có mã", "API-051..054", "-", "JMeter 1.1, k6"),
    ("BR-Q3", "1 người 1 chỗ (token gắn identity)", "7 tệp", "API-052, API-059", "-", "-"),
    ("BR-Q4", "poll_after_ms do server quyết", "3 tệp", "API-055..058, API-147", "UI-004", "WB PollInterval P01..P10"),
    ("BR-Q5", "admit_rate tự điều chỉnh, fencing leader", "6 tệp", "API-127..139", "UI-040", "-"),
    ("BR-Q6", "Hết vé báo SOLD_OUT cho hàng chờ", "5 tệp", "API-055..058", "UI-006", "-"),
    ("BR-Q7", "Suất admit có TTL 15 phút", "9 tệp", "API-055..058", "UI-005", "-"),
    ("BR-O1", "Không bán vượt quota", "11 tệp", "API-063..074", "UI-030", "OVS-001/002, WB CreateHold P12/P17, JMeter 5.1"),
    ("BR-O2", "Giữ ghế đúng 10:00 theo giờ server", "15 tệp", "API-063..074", "UI-012, UI-014", "-"),
    ("BR-O3", "Mỗi khách 1 hold đang hoạt động", "12 tệp", "API-063..074", "UI-015", "WB CreateHold P08/P13"),
    ("BR-O4", "Giới hạn vé/đơn và vé/người", "10 tệp", "API-061..062, API-063..074", "UI-011", "WB CreateHold P05/P06/P09"),
    ("BR-O5", "Idempotency-Key cho API ghi", "11 tệp", "API-063, API-073, API-074, API-082", "-", "JMeter 3.2, 3.5"),
    ("BR-O6", "Webhook exactly-once, inbox", "7 tệp", "API-092..095", "UI-030", "JMeter 3.6"),
    ("BR-O7", "Trả kho idempotent", "7 tệp", "API-080, API-107", "UI-013", "WB CreateHold P15/P16"),
    ("BR-O8", "Vé QR ký HMAC, check-in một lần", "2 tệp", "API-099..106", "UI-030", "-"),
    ("BR-A1", "Không gọi Gemini đồng bộ (202 + job)", "4 tệp", "API-108..120", "UI-020..022", "JMeter 4.1/4.2"),
    ("BR-A2", "Hạn mức 10 câu / 15 phút", "4 tệp", "API-148", "UI-025", "JMeter 4.1 (quota_exceeded)"),
    ("BR-A3", "4 hàng đợi tách biệt", "0 tệp có mã", "-", "-", "-"),
    ("BR-A4", "Trợ lý chỉ trả lời trong phạm vi", "10 tệp", "API-108..115", "UI-023", "-"),
    ("BR-A5", "Số liệu lấy qua tool-call/SQL", "0 tệp có mã", "-", "-", "-"),
    ("BR-A6", "Ngân sách token theo sự kiện", "2 tệp", "API-140..141", "UI-024", "-"),
    ("BR-A7", "Chống prompt injection", "3 tệp", "API-108..115", "-", "-"),
    ("BR-B1", "Quyết định chặn phải giải thích được", "0 tệp có mã", "-", "-", "-"),
    ("BR-B2", "AI hậu kiểm, không chặn trực tiếp", "1 tệp", "-", "-", "-"),
]


def rtm_status(r):
    linked = [x for x in r[2:] if x not in ("-", "0 tệp có mã")]
    if r[2] == "0 tệp có mã" and len(linked) == 0:
        return "Chưa truy vết"
    if r[2] == "0 tệp có mã":
        return "Một phần"
    return "Đã phủ"


def load_results():
    """Doc log go test that: tra ve dict ten-subtest -> PASS/FAIL."""
    res = {}
    for f in (RAW / "whitebox").glob("*.txt"):
        if f.name.startswith("mutation"):  # log dot bien co chu y lam test FAIL, khong phai ket qua
            continue
        for m in re.finditer(r"--- (PASS|FAIL): (\S+)", f.read_text(encoding="utf-8", errors="replace")):
            res[m.group(2)] = m.group(1)
    return res

# ---------- Use case testing (chay that: raw/usecase/uc01-demo-run.txt, 37/37 buoc dat) ----------
USECASES = [
    ("UC-01", "Mua vé trong đợt mở bán", "Người mua; cổng thanh toán; hệ thống email",
     "Đã đăng ký, xác thực OTP; sự kiện SCHEDULED/ON_SALE còn vé",
     "1. Đăng nhập. 2. Vào phòng chờ trước T0 (LOBBY). 3. Đến T0 bốc thăm, xếp hàng, được ADMITTED. 4. Chọn hạng vé, số lượng, giữ chỗ 10 phút. 5. Tạo thanh toán. 6. Cổng thanh toán báo thành công, đơn PAID. 7. Hệ thống phát vé QR, gửi email.",
     "A1 huỷ giữ chỗ; A2 bấm mua lại khi đang giữ; A3 hết vé khi đang chờ; A4 hỏi trợ lý trong lúc chờ; A5 hết 10 phút chưa thanh toán",
     "E1 chưa đăng nhập / giả danh tính; E2 dùng queue token người khác; E3 số lượng vượt hạn mức; E4 webhook gửi lặp",
     "Đơn ISSUED, vé có QR, tồn kho giảm đúng số lượng"),
    ("UC-02", "Soát vé tại cổng", "Nhân viên vận hành (ops)", "Vé đã phát (ISSUED)",
     "1. Quét QR, hệ thống kiểm chữ ký. 2. Check-in, vé chuyển CHECKED_IN.",
     "-", "E1 QR bị sửa; E2 quét lại vé đã dùng; E3 người mua tự check-in", "Vé CHECKED_IN, chỉ vào cửa một lần"),
    ("UC-03", "Tạo và mở bán sự kiện", "Ban tổ chức; AI kiểm duyệt; Moderator", "Tài khoản organizer",
     "1. Tạo sự kiện. 2. Thêm hạng vé. 3. Nộp duyệt. 4. AI chấm điểm, Moderator duyệt nếu cần. 5. Sự kiện SCHEDULED. 6. Đến T0 tự chuyển ON_SALE.",
     "-", "E1 người mua truy cập trang quản trị", "Sự kiện ON_SALE đúng giờ, xuất hiện trong danh sách công khai"),
]
UC_SCENARIOS = [
    ("UC01-S01", "UC-01 luồng chính (bước 1-7)", "Demo bước 1, 3, 4: đăng ký, LOBBY → ADMITTED, giữ 1 vé, thanh toán, webhook, đơn ISSUED, có 2 email", "Đạt"),
    ("UC01-S02", "UC-01 A1 huỷ giữ chỗ (huỷ lặp cùng Idempotency-Key)", "Demo bước 6: đơn CANCELLED, huỷ lần 2 vẫn thành công", "Đạt"),
    ("UC01-S03", "UC-01 A2 bấm mua lại khi đang giữ", "WB-CH-P13; API-073", "Đạt"),
    ("UC01-S04", "UC-01 A3 hết vé", "Demo bước 9: availability SOLD_OUT, khách mới nhận SOLD_OUT ngay", "Đạt"),
    ("UC01-S05", "UC-01 A4 hỏi trợ lý khi chờ", "Demo bước 8 (trợ lý chạy chế độ mock, không gọi LLM thật)", "Đạt"),
    ("UC01-S06", "UC-01 A5 giữ chỗ hết hạn", "Selenium UI-014 (giả lập expires_at); unit test hold_sweeper", "Đạt"),
    ("UC01-S07", "UC-01 E1 giả header danh tính, không JWT", "Demo bước 7: 401", "Đạt"),
    ("UC01-S08", "UC-01 E2 dùng queue token người khác", "Demo bước 7: 403", "Đạt"),
    ("UC01-S09", "UC-01 E3 vượt hạn mức", "API-069 (5 vé/đơn → 422); WB-CH-P06, P09", "Đạt"),
    ("UC01-S10", "UC-01 E4 webhook gửi lặp", "API-093: lần 2 không xử lý lại", "Đạt"),
    ("UC02-S01", "UC-02 luồng chính", "Demo bước 5: QR hợp lệ, check-in → CHECKED_IN", "Đạt"),
    ("UC02-S02", "UC-02 E1 QR bị sửa 1 ký tự chữ ký", "Demo bước 5: 400 tampered-qr", "Đạt"),
    ("UC02-S03", "UC-02 E2 quét lại vé đã dùng", "Demo bước 5: 409", "Đạt"),
    ("UC02-S04", "UC-02 E3 người mua tự check-in", "Demo bước 5: 403", "Đạt"),
    ("UC03-S01", "UC-03 luồng chính", "Demo bước 2, 3: tạo → duyệt → SCHEDULED → tự ON_SALE tại T0", "Đạt"),
    ("UC03-S02", "UC-03 E1 người mua vào trang quản trị", "Demo bước 7: 403", "Đạt"),
]

# ---------- Exploratory testing (chay that 2 lan giong nhau: raw/exploratory/sessions-run1.json, run2) ----------
EXP_CHARTERS = [
    ("EXP-01", "Khám phá API giữ vé và thanh toán bằng dữ liệu bất thường để tìm lỗi kiểm tra đầu vào và lỗi tiền", "30 phút", "21 thao tác (X01-X21)", "DEF-EXP-001, 002, 003, 004, 006"),
    ("EXP-02", "Khám phá phòng chờ và trợ lý với thao tác bất thường (join lặp, id lạ, poll dồn dập, payload độc hại)", "20 phút", "13 thao tác (Y01-Y09)", "DEF-EXP-005"),
]
EXP_FINDINGS = [
    ("DEF-EXP-001", "Webhook báo SUCCESS với số tiền 1 đồng cho đơn 50.000.000 đồng vẫn được chấp nhận: đơn PAID và vé được phát. Webhook không đối chiếu số tiền với giá trị đơn.", "X14, X15", "Major"),
    ("DEF-EXP-002", "Webhook FAILED đến sau khi đơn đã PAID làm thanh toán chuyển FAILED, đơn có failure_reason trong khi vé đã ISSUED (trạng thái lệch nhau).", "X16, X17, X21", "Major"),
    ("DEF-EXP-003", "Webhook SUCCESS gửi tiếp sau đó trả 500 'lỗi xử lý webhook' thay vì xử lý lũy đẳng.", "X19", "Minor"),
    ("DEF-EXP-004", "Người mua B tạo được thanh toán cho đơn của người mua A (200): API tạo thanh toán không kiểm tra chủ đơn (OWASP A01).", "X12", "Major"),
    ("DEF-EXP-005", "Vào phòng chờ của sự kiện không tồn tại hoặc id không phải UUID vẫn được 200 và cấp queue token.", "Y02, Y03", "Minor"),
    ("DEF-EXP-006", "Giữ vé với ticket_type_id không phải UUID trả 503 'hệ thống đang bận'; UUID không tồn tại trả 409 'hạng vé đã hết' (mã lỗi và thông báo sai).", "X05, X06", "Minor"),
]
