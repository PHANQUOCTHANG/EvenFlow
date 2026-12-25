import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { ToastProvider } from "@/components/ui";
import { PrimitiveGallery } from "./primitive-gallery";

describe("PrimitiveGallery", () => {
  it("renders all UI variants, interactive inputs, and triggers sample toast", () => {
    render(
      <ToastProvider>
        <PrimitiveGallery />
      </ToastProvider>,
    );

    expect(screen.getByText("Thành phần dùng chung")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "primary sm" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "destructive lg" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Vô hiệu hoá" })).toBeDisabled();
    expect(screen.getByRole("button", { name: /Đang xử lý/ })).toBeInTheDocument();

    for (const badge of ["lobby", "queued", "admitted", "holding", "paid", "pending", "expired", "soldout", "failed", "neutral"]) {
      expect(screen.getByText(badge, { exact: true })).toBeInTheDocument();
    }

    const qtyInput = screen.getByLabelText("Số lượng");
    fireEvent.change(qtyInput, { target: { value: "3" } });
    expect(qtyInput).toHaveValue("3");

    const termsCheckbox = screen.getByRole("checkbox", { name: "Tôi đồng ý với điều khoản" });
    expect(termsCheckbox).not.toBeChecked();
    fireEvent.click(termsCheckbox);
    expect(termsCheckbox).toBeChecked();

    const ewalletRadio = screen.getByRole("radio", { name: "Ví điện tử" });
    fireEvent.click(ewalletRadio);
    expect(ewalletRadio).toBeChecked();

    fireEvent.click(screen.getByRole("button", { name: "Hiện một toast" }));
    expect(screen.getByText("Đây là toast mẫu")).toBeInTheDocument();
  });
});
