import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { CheckoutStepper } from "./checkout-stepper";

describe("CheckoutStepper", () => {
  it("danh dau dung buoc hien tai va cac buoc da hoan tat", () => {
    const { container, rerender } = render(<CheckoutStepper currentStep="select" />);

    expect(screen.getByRole("navigation", { name: "Tiến trình đặt vé" })).toBeInTheDocument();
    expect(container.querySelector('[data-step="select"]')).toHaveAttribute("aria-current", "step");
    expect(container.querySelector('[data-step="payment"]')).not.toHaveAttribute("aria-current");

    rerender(<CheckoutStepper currentStep="result" />);
    expect(container.querySelector('[data-step="result"]')).toHaveAttribute("aria-current", "step");
  });
});
