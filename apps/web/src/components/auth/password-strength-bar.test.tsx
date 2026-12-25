import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { evaluatePasswordStrength, PasswordStrengthBar } from "./password-strength-bar";

describe("evaluatePasswordStrength & PasswordStrengthBar", () => {
  it("tra ve score 0 va khong render thanh do khi mat khau rong", () => {
    expect(evaluatePasswordStrength("")).toEqual({
      score: 0,
      level: "empty",
      label: "",
      hints: [],
    });

    const { container } = render(<PasswordStrengthBar password="" />);
    expect(container.firstChild).toBeNull();
  });

  it("phan loai dung cac muc Yeu -> Trung binh -> Kha tot -> Rat manh", () => {
    expect(evaluatePasswordStrength("abc")).toMatchObject({ score: 1, level: "weak", label: "Yếu" });
    expect(evaluatePasswordStrength("abcdefgh")).toMatchObject({ score: 1, level: "weak", label: "Yếu" });
    expect(evaluatePasswordStrength("Abcdefgh")).toMatchObject({ score: 2, level: "fair", label: "Trung bình" });
    expect(evaluatePasswordStrength("Abcdefg1")).toMatchObject({ score: 3, level: "good", label: "Khá tốt" });
    expect(evaluatePasswordStrength("Orbit@2026Sky")).toMatchObject({
      score: 4,
      level: "strong",
      label: "Rất mạnh",
      hints: [],
    });
  });

  it("render role='meter' voi aria-valuenow va nhan tieng Viet tuong ung", () => {
    render(<PasswordStrengthBar password="Orbit@2026Sky" />);

    const meter = screen.getByRole("meter", { name: "Độ mạnh mật khẩu: Rất mạnh" });
    expect(meter).toHaveAttribute("aria-valuenow", "4");
    expect(meter).toHaveAttribute("aria-valuemin", "0");
    expect(meter).toHaveAttribute("aria-valuemax", "4");
    expect(screen.getByText("Rất mạnh")).toBeInTheDocument();
  });
});
