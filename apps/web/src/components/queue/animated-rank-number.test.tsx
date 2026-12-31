import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { AnimatedRankNumber } from "./animated-rank-number";

describe("AnimatedRankNumber", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("hien thi dung mot node text truy cap de tranh trung khop khi query", () => {
    render(<AnimatedRankNumber rank={7} />);
    expect(screen.getByText("7")).toBeInTheDocument();
    expect(screen.queryByTestId("rank-delta-pill")).toBeNull();
  });

  it("hien huy hieu Delta khi thu hang giam (tien gan cong hon) va tu an sau 4.5s", () => {
    const { rerender } = render(<AnimatedRankNumber rank={1500} />);
    expect(screen.getByText("1500")).toBeInTheDocument();

    rerender(<AnimatedRankNumber rank={1150} />);
    expect(screen.getByText("1150")).toBeInTheDocument();

    const pill = screen.getByTestId("rank-delta-pill");
    expect(pill).toHaveTextContent(/Tiến thêm 350 vị trí/);

    act(() => {
      vi.advanceTimersByTime(4600);
    });
    expect(screen.queryByTestId("rank-delta-pill")).toBeNull();
  });

  it("khong hien huy hieu Delta khi thu hang khong giam", () => {
    const { rerender } = render(<AnimatedRankNumber rank={200} />);
    rerender(<AnimatedRankNumber rank={210} />);
    expect(screen.queryByTestId("rank-delta-pill")).toBeNull();
  });
});
