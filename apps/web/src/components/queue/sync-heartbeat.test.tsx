import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { SyncHeartbeat } from "./sync-heartbeat";

describe("SyncHeartbeat", () => {
  it("hien thi nhip polling theo pollAfterMs cua server", () => {
    render(<SyncHeartbeat transport="polling" pollAfterMs={10000} connection="live" />);
    expect(screen.getByText(/Tự động cập nhật mỗi 10s/)).toBeInTheDocument();
  });

  it("hien thi trang thai SSE khi can luot", () => {
    render(<SyncHeartbeat transport="sse" pollAfterMs={3000} connection="live" />);
    expect(screen.getByText(/Kết nối trực tiếp \(SSE\)/)).toBeInTheDocument();
  });

  it("hien thi canh bao giu cho khi dang ket noi lai hoac mat mang", () => {
    const { rerender } = render(<SyncHeartbeat connection="reconnecting" />);
    expect(screen.getByText(/Vị trí vẫn được giữ nguyên/)).toBeInTheDocument();

    rerender(<SyncHeartbeat connection="offline" />);
    expect(screen.getByText(/Mất kết nối mạng/)).toBeInTheDocument();
  });
});
