# Hướng dẫn chạy tay: Postman, Selenium, JMeter

Tài liệu này dùng khi demo trước giảng viên. Thứ tự: bật hệ thống, seed dữ liệu, rồi chạy từng công cụ.
Mọi lệnh chạy ở **thư mục gốc repo** bằng **Git Bash**, trừ khi có ghi khác.

> Máy chỉ nên chạy **một công cụ nặng mỗi lần** (Selenium, JMeter, hoặc build web) để không vượt khoảng 5–6 GB RAM.

---

## 0. Bật hệ thống và seed dữ liệu

Phải mở **Docker Desktop** trước.

```bash
ANTIBOT_MODE=shadow docker compose -f deploy/compose/docker-compose.yml up -d   # lần đầu thêm --build
docker compose -f deploy/compose/docker-compose.yml run --rm migrate goose -dir /migrations up
RESET=1 bash deploy/scripts/seed.sh      # sự kiện demo 11111111-1111-4111-8111-111111111111, 10.000 vé/hạng
```

Kiểm tra nhanh: mở http://localhost:3000 (web) và http://localhost:8080/healthz (gateway trả HTTP 200).

Tài khoản demo (mật khẩu chung `Demo@123456`):

| Vai trò | Email |
|---|---|
| Người mua | `demo@eventflow.local` |
| Ban tổ chức | `organizer@eventflow.local` |
| Kiểm duyệt | `moderator@eventflow.local` |
| Vận hành (Ops) | `ops@eventflow.local` |

`ANTIBOT_MODE=shadow` là bắt buộc khi chạy JMeter, vì mọi người dùng ảo đi ra từ cùng một IP.

---

## 1. Postman: kiểm thử API

File cần dùng, nằm trong `tests/postman/`:
- `EventFlow.postman_collection.json`: 148 request, 10 thư mục.
- `EventFlow.local.postman_environment.json`: biến môi trường, không có mật khẩu thật.

### Chạy bằng giao diện Postman
1. Mở Postman, chọn **Import**, kéo cả hai file trên vào.
2. Góc trên bên phải chọn environment **EventFlow local (docker compose)**.
3. Mở environment, sửa biến `demo_password` thành `Demo@123456` ở cột **Current value**, rồi bấm **Save**.
4. Chuột phải vào collection **EventFlow API**, chọn **Run collection**.
5. Ở ô **Delay** đặt **150 ms** để tránh giới hạn tốc độ của gateway. Bấm **Run EventFlow API**.
6. Kết quả hiện theo từng request, gồm Pass/Fail của từng `pm.test`.

Mỗi request mở ra đều có tab **Tests** chứa các assertion, dùng để giải thích khi thầy hỏi.

### Chạy bằng newman (dòng lệnh, có báo cáo HTML)
```bash
RESET=1 bash deploy/scripts/seed.sh
npx -y -p newman -p newman-reporter-htmlextra newman run tests/postman/EventFlow.postman_collection.json \
  -e tests/postman/EventFlow.local.postman_environment.json \
  --env-var demo_password=Demo@123456 --delay-request 120 \
  -r cli,htmlextra,junit \
  --reporter-htmlextra-export tests/postman/report/newman.html \
  --reporter-junit-export tests/postman/report/junit.xml
```
Mở `tests/postman/report/newman.html` để xem báo cáo.

**Lưu ý:** mỗi lần chạy sẽ mua một vé thật và dùng 3 lượt hỏi AI của tài khoản demo, nên **seed lại trước mỗi lần chạy**.

---

## 2. Selenium: kiểm thử tự động giao diện

Cài đặt (chỉ lần đầu):
```bash
cd tests/selenium
python -m venv .venv
.venv/Scripts/python.exe -m pip install -r requirements.txt
```

Chạy, **hiện trình duyệt** để giảng viên xem trực tiếp:
```bash
cd tests/selenium
RESET=1 bash ../../deploy/scripts/seed.sh
HEADLESS=0 .venv/Scripts/python.exe -m pytest -v -k "UI_030"     # 1 luồng mua vé đầu-cuối
HEADLESS=0 .venv/Scripts/python.exe -m pytest -v                  # cả bộ 21 test
```

Chạy ẩn và xuất báo cáo:
```bash
.venv/Scripts/python.exe -m pytest -v --html=report/report.html --self-contained-html --junitxml=report/junit.xml
```
Mở `tests/selenium/report/report.html` để xem báo cáo.

Kết quả gần nhất: **20/21 pass**. UI-002 fail do một lỗi thật đã ghi vào defect log (DEF-UI-001): người chưa đăng nhập vào phòng chờ không được đưa tới trang đăng nhập.

---

## 3. JMeter: kiểm thử hiệu năng

JMeter cài sẵn ở `D:\Tools\apache-jmeter-5.6.3`.

### Chuẩn bị dữ liệu (bắt buộc)
```bash
USERS=50 bash tests/load/seed-load.sh seed       # sự kiện tải 22222222-...-000000000194 + 50 người dùng tải
```

### Mở bằng giao diện (GUI) để trình bày
1. Chạy `D:\Tools\apache-jmeter-5.6.3\bin\jmeter.bat`.
2. Vào **File**, chọn **Open**, rồi mở `tests\jmeter\EventFlow-OnSale.jmx`.
3. Giải thích cây kịch bản:
   - **setUp:** tự kiểm JWT, kiểm tra health và hạng vé.
   - **1. Opening spike:** dồn vào hàng chờ lúc mở bán.
   - **2. Waiting room:** chờ trong hàng, dùng ETag/304.
   - **3. Checkout:** giữ vé, tạo đơn, thanh toán, webhook, đơn ISSUED.
   - **4. AI assistant burst:** hỏi AI dồn dập, không được trả 429.
   - **tearDown:** kiểm tra bất biến, không bán vượt.
4. Để xem nhanh trên GUI, bật tạm **View Results Tree** (đang tắt sẵn). Bấm **Start** (nút ▶).
5. Trước khi chạy tải thật, **tắt lại View Results Tree**, vì listener này ngốn RAM.

### Chạy không giao diện và xuất báo cáo HTML (cách nên dùng để lấy số liệu)
```bash
cd tests/jmeter
JMETER="D:/Tools/apache-jmeter-5.6.3/bin/jmeter.bat" HEAP="-Xms512m -Xmx1g" bash run.sh          # smoke, khoảng 1 phút
cd ../..
bash tests/load/seed-load.sh verify          # kiểm tra trong Postgres: không bán vượt
```
Mở `tests/jmeter/report/index.html`. Bảng **Statistics** có các cột **95th pct**, **Throughput** và **Error %**.

Kết quả gần nhất (bản smoke, JMeter 5.6.3 trên máy): 394 mẫu, **0% lỗi**, p95 tổng 19 ms, p99 tổng 50 ms. Vào hàng chờ p99 50 ms (SLO dưới 300 ms), đọc trạng thái p99 8 ms (SLO dưới 150 ms). Không có 429, không bán vượt. Số liệu chi tiết ở `tests/jmeter/results/stats-summary.txt`.

---

## 4. Excel nộp kèm

Tất cả nằm trong `tests/report/`. Dựng lại từ kết quả mới bằng:
```bash
uvx --with openpyxl python tests/report/build_excel.py
uvx --with openpyxl python tests/report/build_ui_workbook.py
```

| File | Nội dung |
|---|---|
| `EventFlow_Testcase_API.xlsx` | Test case API theo mẫu `mau_API`, có kết quả newman |
| `EventFlow_Testcase_UI_E2E.xlsx` | UI Selenium, Playwright, Unit, Integration, JMeter; có sheet Report tổng hợp |
| `EventFlow_Performance.xlsx` | Số liệu JMeter theo từng request |
| `EventFlow_DefectLog.xlsx` | Defect log và thống kê |

---

## 5. Lỗi thường gặp

| Hiện tượng | Nguyên nhân | Cách xử lý |
|---|---|---|
| Đăng nhập trả 429 `too-many-devices` | Tài khoản đã có 5 thiết bị (EV-113) | Seed lại (`RESET=1 bash deploy/scripts/seed.sh`) |
| Postman báo 429 | Chạy quá nhanh, vướng giới hạn tốc độ của gateway | Tăng Delay lên 150–200 ms |
| Mua vé báo hết vé hoặc vượt giới hạn mua | Đã chạy nhiều lần | Seed lại |
| JMeter: mọi join trả 401 | Chưa seed người dùng tải | Chạy `USERS=50 bash tests/load/seed-load.sh seed` |
| JMeter: join trả 403 | Anti-bot đang ở chế độ enforce | Bật hệ thống với `ANTIBOT_MODE=shadow` |
| Trang web không mở | Hệ thống chưa chạy hoặc trùng cổng 3000/8080 | `docker compose ... ps`, rồi tắt các tiến trình khác đang chiếm cổng |
