import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import {
  FunnelBarChart,
  LiveSparkline,
  PaymentDonutChart,
  TierFillChart,
} from "./svg-charts";

describe("svg-charts", () => {
  it("FunnelBarChart render bieu do voi cac trang thai ok / stale / unavailable", () => {
    render(
      <FunnelBarChart
        steps={[
          { label: "Sảnh chờ", value: 1000, unit: "khách", health: "ok" },
          { label: "Hàng chờ", value: 600, unit: "khách", health: "stale" },
          { label: "Giữ vé", value: 0, unit: "vé", health: "unavailable" },
        ]}
      />,
    );

    expect(
      screen.getByRole("img", { name: "Biểu đồ tỷ lệ các bước trong phễu chuyển đổi" }),
    ).toBeInTheDocument();
  });

  it("LiveSparkline khong ve duong gia khi it hon 2 diem du lieu", () => {
    const { rerender } = render(
      <LiveSparkline title="Nhịp admit" values={[40]} unit="khách/giây" />,
    );
    expect(screen.getByText(/Đang thu thập chuỗi thời gian/)).toBeInTheDocument();

    rerender(<LiveSparkline title="Nhịp admit" values={[40, 52, 61]} unit="khách/giây" />);
    expect(
      screen.getByRole("img", { name: /Biểu đồ xu hướng Nhịp admit qua 3 lần cập nhật/ }),
    ).toBeInTheDocument();
  });

  it("TierFillChart va PaymentDonutChart render dung khi co du lieu va an khi rong", () => {
    const { container, rerender } = render(<TierFillChart tiers={[]} />);
    expect(container).toBeEmptyDOMElement();

    rerender(
      <TierFillChart
        tiers={[
          { id: "t1", name: "VIP", fillRatePercentage: 75, revenue: 3000000, sold: 3, quota: 4 },
        ]}
      />,
    );
    expect(screen.getByText("VIP (75%)")).toBeInTheDocument();

    const donut = render(
      <PaymentDonutChart
        breakdown={[{ provider: "vnpay", amount: 1000, orders: 1 }]}
        totalAmount={1000}
      />,
    );
    expect(donut.getByText("vnpay (100%)")).toBeInTheDocument();
  });
});
