"""Charts for the test report. Every number comes from a real run recorded in tests/report/raw
or tests/jmeter/report/statistics.json (see the comment next to each dataset)."""
import json, sys
from pathlib import Path
import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

ROOT = Path(__file__).resolve().parents[3]
OUT = Path(sys.argv[1]) if len(sys.argv) > 1 else Path(__file__).parent
plt.rcParams.update({"font.family": "Times New Roman", "font.size": 12})

# 1. Pass/fail per test level (tests/report/raw: unit, integration, playwright; newman; selenium; jmeter; oversell CI)
# Re-run on develop e4375dd, 2026-12-17 (tests/report/raw/RERUN-2026-12-17.md). The single Go integration
# failure is TestNoOversell on Docker Desktop for Windows (i/o timeout); it passes in CI on Linux.
levels = [("Unit web\n(Vitest)", 2776, 0), ("Unit Go", 2187, 0), ("Unit AI\n(pytest)", 355, 0),
          ("Integration\nGo", 280, 1), ("Integration\nAI", 23, 0), ("API\n(Postman)", 148, 0),
          ("UI Selenium", 21, 0), ("UI Playwright", 69, 0), ("Hiệu năng\nJMeter", 19, 0)]
fig, ax = plt.subplots(figsize=(11, 5))
names = [l[0] for l in levels]
rate = [100 * p / (p + f) for _, p, f in levels]
bars = ax.bar(names, rate, color=["#2e7d32" if f == 0 else "#1565c0" for _, _, f in levels])
for b, (_, p, f) in zip(bars, levels):
    ax.text(b.get_x() + b.get_width() / 2, b.get_height() + 0.3, f"{p}/{p+f}", ha="center", fontsize=10)
ax.set_ylim(95, 101.5); ax.set_ylabel("Tỉ lệ ca đạt (%)")
ax.axhline(100, color="#999", lw=0.8, ls="--")
fig.tight_layout(); fig.savefig(OUT / "chart_ketqua_theo_tang.png", dpi=200); plt.close(fig)

# 2. JMeter p50/p95/p99 of the main requests (tests/jmeter/report/statistics.json)
st = json.load(open(ROOT / "tests/jmeter/report/statistics.json", encoding="utf-8"))
keys = [("1.1 queue join (spike)", "Vào hàng chờ"), ("2.2 queue status (poll)", "Đọc trạng thái"),
        ("3.1 hold", "Giữ vé"), ("3.4 payment create", "Tạo thanh toán"),
        ("3.6 sandbox webhook", "Webhook"), ("4.1 AI ask", "Hỏi trợ lý AI")]
import numpy as np
x = np.arange(len(keys)); w = 0.27
fig, ax = plt.subplots(figsize=(11, 5))
for i, (fld, lab, col) in enumerate([("medianResTime", "p50", "#90caf9"), ("pct2ResTime", "p95", "#1e88e5"), ("pct3ResTime", "p99", "#0d47a1")]):
    vals = [st[k][fld] for k, _ in keys]
    bs = ax.bar(x + (i - 1) * w, vals, w, label=lab, color=col)
    for b, v in zip(bs, vals):
        ax.text(b.get_x() + b.get_width() / 2, v + 0.6, f"{v:.0f}", ha="center", fontsize=9)
ax.set_xticks(x); ax.set_xticklabels([l for _, l in keys]); ax.set_ylabel("Thời gian phản hồi (ms)")
ax.legend(); fig.tight_layout(); fig.savefig(OUT / "chart_jmeter_phanvi.png", dpi=200); plt.close(fig)

# 3. Coverage per module (tests/report/raw/coverage-final, develop e4375dd), target 90%:
#    unit domain+app (CI gate script) and unit + integration on product code (excl. cmd/ and test support).
cov = [("identity", 90.6, 94.7), ("event", 99.5, 95.5), ("waitingroom", 98.7, 96.5), ("ticketing", 99.2, 90.8),
       ("payment", 99.8, 94.8), ("notification", 97.1, 95.0), ("antibot", 100.0, 98.8),
       ("gateway*", 91.0, 98.4), ("libs/go*", 91.0, 97.8), ("ai-worker*", 92.0, None), ("web*", 96.05, None)]
import numpy as np
x = np.arange(len(cov)); w = 0.4
fig, ax = plt.subplots(figsize=(12, 5))
b1 = ax.bar(x - w / 2, [c[1] for c in cov], w, color="#00897b", label="Unit (domain+app; * = toàn mô-đun)")
b2 = ax.bar([i + w / 2 for i, c in enumerate(cov) if c[2] is not None], [c[2] for c in cov if c[2] is not None], w,
            color="#1e88e5", label="Unit + integration, mã sản phẩm")
for b in list(b1) + list(b2):
    ax.text(b.get_x() + b.get_width() / 2, b.get_height() + 0.8, f"{b.get_height():.1f}", ha="center", fontsize=8.5)
ax.axhline(90, color="#c62828", ls="--", label="Mục tiêu 90%")
ax.set_xticks(x); ax.set_xticklabels([c[0] for c in cov])
ax.set_ylim(0, 108); ax.set_ylabel("Độ bao phủ (%)"); ax.legend(loc="lower right", fontsize=10)
plt.xticks(rotation=20); fig.tight_layout(); fig.savefig(OUT / "chart_do_phu.png", dpi=200); plt.close(fig)

# 4. k6 stress: requested vs sent and join p99 (tests/report/raw/stress/SUMMARY.md)
req = [500, 1000, 2000, 5000]; sent = [494, 990, 1884, 4139]; p99 = [31.5, 11.6, 18.7, 286.8]
fig, ax1 = plt.subplots(figsize=(11, 5))
ax1.bar([str(r) for r in req], sent, color="#7e57c2", label="Số lượt k6 gửi được")
ax1.set_xlabel("Số lượt yêu cầu vào hàng chờ trong 5 giây"); ax1.set_ylabel("Số lượt đã gửi")
ax2 = ax1.twinx(); ax2.plot([str(r) for r in req], p99, color="#e65100", marker="o", label="p99 vào hàng chờ (ms)")
ax2.axhline(300, color="#c62828", ls="--", lw=1, label="SLO p99 300 ms"); ax2.set_ylim(0, 360); ax2.set_ylabel("p99 (ms)")
for i, v in enumerate(p99): ax2.text(i + 0.12, v + 10, f"{v}", ha="center", color="#e65100", fontsize=10)
h1, l1 = ax1.get_legend_handles_labels(); h2, l2 = ax2.get_legend_handles_labels()
ax1.legend(h1 + h2, l1 + l2 + [], loc="upper left"); fig.tight_layout()
fig.savefig(OUT / "chart_k6_stress.png", dpi=200); plt.close(fig)
print("charts written to", OUT)

# 5. Test pyramid: number of automated cases per level vs the 70/20/10 guideline (lecture 2)
lv = [("UI / E2E\n(Selenium 21 + Playwright 69)", 90), ("API\n(Postman 148)", 148),
      ("Integration\n(Go 281 + AI 23)", 304), ("Unit\n(web 2776 + Go 2187 + AI 355)", 5318)]
tot = sum(v for _, v in lv)
fig, ax = plt.subplots(figsize=(10, 5))
cols = ["#ef6c00", "#fdd835", "#43a047", "#1e88e5"]
for i, ((lab, v), col) in enumerate(zip(lv, cols)):
    width = 0.25 + 0.75 * (i + 1) / len(lv)
    ax.barh(i, width, left=(1 - width) / 2, color=col, height=0.9)
    ax.text(0.5, i, f"{lab}: {v} ca ({100*v/tot:.1f}%)", ha="center", va="center", fontsize=11)
ax.set_xlim(0, 1); ax.invert_yaxis(); ax.axis("off")
ax.set_title(f"Tháp kiểm thử thực tế của EventFlow (tổng {tot} ca tự động)")
fig.tight_layout(); fig.savefig(OUT / "chart_thap_kiem_thu.png", dpi=200); plt.close(fig)
print("pyramid written")
