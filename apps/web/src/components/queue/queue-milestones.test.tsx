import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { QueueMilestones } from "./queue-milestones";

describe("QueueMilestones", () => {
  it("danh dau dung chang dang hoat dong cho LOBBY, QUEUED, SSE va ADMITTED", () => {
    const { container, rerender } = render(<QueueMilestones state="LOBBY" />);
    expect(screen.getByLabelText("Các chặng trong phòng chờ")).toBeInTheDocument();
    expect(container.querySelector('[data-step="lobby"]')).toHaveAttribute("data-active", "true");

    rerender(<QueueMilestones state="QUEUED" transport="polling" />);
    expect(container.querySelector('[data-step="queued"]')).toHaveAttribute("data-active", "true");

    rerender(<QueueMilestones state="QUEUED" transport="sse" />);
    expect(container.querySelector('[data-step="near"]')).toHaveAttribute("data-active", "true");

    rerender(<QueueMilestones state="ADMITTED" />);
    expect(container.querySelector('[data-step="admitted"]')).toHaveAttribute("data-active", "true");
  });
});
