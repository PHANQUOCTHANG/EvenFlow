# UI Automation — Selenium WebDriver (EventFlow)

Bộ kiểm thử giao diện tự động bằng **Python + Selenium 4 + pytest**, chạy trên Chrome headless.
Selenium Manager (đi kèm selenium ≥ 4.6) tự tải ChromeDriver khớp phiên bản Chrome, không cần cài driver tay.

Danh sách test case: [`testcases.csv`](testcases.csv) (ID UI-xxx, màn hình, bước, dữ liệu, kết quả mong đợi, kỹ thuật thiết kế).

| Màn hình | Test | File |
|---|---|---|
| Phòng chờ ảo | UI-001 … UI-006 | `tests/test_waiting_room.py` |
| Chọn vé & Giữ chỗ 10 phút | UI-010 … UI-015 | `tests/test_checkout_hold.py` |
| Trợ lý ảo | UI-020 … UI-025 | `tests/test_assistant.py` |
| E2E: đăng nhập → phòng chờ → được vào → chọn vé → giữ chỗ → thanh toán → vé QR | UI-030 | `tests/test_e2e_journey.py` |
| War room vận hành | UI-040, UI-041 | `tests/test_ops_war_room.py` |

## Cấu trúc

```
tests/selenium/
├── conftest.py          # fixture driver (mỗi test 1 phiên Chrome), chụp màn hình khi fail
├── pytest.ini           # markers real_stack / stubbed / e2e
├── requirements.txt     # phiên bản đã ghim
├── .env.example         # BASE_URL, tài khoản demo, sự kiện seed
├── pages/               # Page Object: login, event, waiting room, checkout, payment, result, assistant, ops
├── support/
│   ├── config.py        # đọc biến môi trường / .env
│   ├── api_stub.py      # giả lập một số endpoint ngay trong trình duyệt (CDP)
│   └── flows.py         # tiền điều kiện dùng chung (đăng nhập, vào checkout)
└── tests/               # test case
```

**Locator**: theo chiến lược của bộ Playwright `tests/e2e/specs` — vai trò + tên truy cập
(`aria-label`, chữ trên nút, heading), id ổn định (`#login-identifier`, `#assistant-user-input`),
thuộc tính dữ liệu (`data-qr-state`). Trang SSR được chờ React hydrate (`__reactProps$*`) trước khi bấm.

**Hai loại test** (marker):

- `real_stack` — chạy hoàn toàn trên stack thật, không giả lập gì (UI-001, 002, 010–013, 030, 040, 041).
- `stubbed` — các trạng thái biên không tái tạo ổn định trên stack thật (hết vé, hold hết hạn sau 6 s,
  409, polling đổi vị trí, quota trợ lý). `support/api_stub.py` nạp script qua CDP
  `Page.addScriptToEvaluateOnNewDocument` để bọc `window.fetch`: chỉ request khớp (method + URL) nhận phản
  hồi giả, mọi request khác (đăng nhập, sự kiện, …) vẫn đi tới gateway thật. Tương đương
  `addInitScript` + `page.route` của bộ Playwright. Chỉ chạy được trên Chrome/Chromium.

Mỗi test tạo phiên Chrome riêng và tự đăng nhập → các test độc lập, chạy theo thứ tự bất kỳ.

## Cài đặt

Yêu cầu: Python ≥ 3.10, Google Chrome, Docker (để chạy stack).

```bash
cd tests/selenium
python -m venv .venv
# Windows: .venv\Scripts\activate    |  Linux/macOS: source .venv/bin/activate
pip install -r requirements.txt
cp .env.example .env    # tuỳ chọn, sửa nếu khác mặc định
```

## Chạy stack và seed dữ liệu

Từ thư mục gốc repo:

```bash
make up                                   # web :3000, gateway :8080
RESET=1 bash deploy/scripts/seed.sh       # sự kiện demo ON_SALE, quota 10.000/hạng, giữ chỗ 600 s
```

Seed tạo: sự kiện **EventFlow Demo Concert** (id `11111111-1111-4111-8111-111111111111`,
slug `demo-11111111`), hạng **Standard** / **VIP**, tài khoản `demo@eventflow.local` (buyer) và
`ops@eventflow.local` (ops), mật khẩu chung `Demo@123456` (đã xác thực OTP sẵn).

Nên seed lại với `RESET=1` trước mỗi lần chạy cả bộ: UI-030 mua vé thật, lặp nhiều lần sẽ chạm giới hạn
vé mỗi tài khoản (BR-O4) và UI-011 đọc giới hạn còn lại từ màn hình.

## Chạy test

```bash
cd tests/selenium
pytest -v --html=report/report.html --self-contained-html --junitxml=report/junit.xml
```

Một số lựa chọn:

```bash
pytest -v -m stubbed                 # chỉ các test có giả lập (nhanh, không phụ thuộc tốc độ admit)
pytest -v -m "real_stack and not e2e"
pytest -v -k UI_030                   # chỉ hành trình E2E
HEADLESS=0 pytest -v -k UI_012        # xem trình duyệt chạy
```

Kết quả:

- `report/report.html` — báo cáo pytest-html (ảnh chụp màn hình nhúng vào test fail).
- `report/junit.xml` — JUnit cho CI.
- `report/screenshots/*.png` — ảnh chụp khi test fail.

## Biến môi trường

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `BASE_URL` | `http://localhost:3000` | Web Next.js |
| `HEADLESS` | `1` | `0` để mở cửa sổ Chrome |
| `TIMEOUT` | `15` | Chờ phần tử (giây) |
| `ADMIT_TIMEOUT` | `120` | Chờ được admit khỏi phòng chờ thật |
| `PAYMENT_TIMEOUT` | `90` | Chờ đơn chuyển PAID và phát hành vé QR |
| `EVENT_ID` / `EVENT_SLUG` / `EVENT_TITLE` / `TIER_NAME` | theo seed | Dữ liệu sự kiện |
| `BUYER_EMAIL` / `OPS_EMAIL` / `DEMO_PASSWORD` | theo seed | Tài khoản demo |

## Giới hạn đã biết

- Bộ test được viết khi stack không chạy được (Docker tắt); đã kiểm `py_compile` + `ruff`, chưa chạy
  trên trình duyệt thật. Lần chạy đầu với `make up` có thể cần chỉnh nhỏ locator/thời gian chờ.
- UI-001/010–013/030 phụ thuộc tốc độ admit của hàng đợi thật (`ADMIT_TIMEOUT`).
- UI-030 phụ thuộc webhook sandbox → payment → phát hành vé; nếu worker chậm, tăng `PAYMENT_TIMEOUT`.
