import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import ForgotPasswordPage, { metadata as forgotMeta } from "./forgot-password/page";
import SignInPage, { metadata as signInMeta } from "./sign-in/page";
import SignUpPage, { metadata as signUpMeta } from "./sign-up/page";

vi.mock("@/components/auth/LoginForm", () => ({
  default: () => <div data-testid="login-form">LoginForm</div>,
}));
vi.mock("@/components/auth/RegisterForm", () => ({
  default: () => <div data-testid="register-form">RegisterForm</div>,
}));
vi.mock("@/components/auth/ForgotPasswordForm", () => ({
  default: () => <div data-testid="forgot-form">ForgotPasswordForm</div>,
}));

describe("Auth route pages", () => {
  it("renders SignInPage with light theme wrapper and metadata", () => {
    expect(signInMeta.title).toContain("Đăng nhập");
    const { container } = render(<SignInPage />);
    expect(screen.getByTestId("login-form")).toBeInTheDocument();
    expect(container.firstElementChild).toHaveAttribute("data-theme", "light");
  });

  it("renders SignUpPage with light theme wrapper and metadata", () => {
    expect(signUpMeta.title).toContain("Đăng ký");
    const { container } = render(<SignUpPage />);
    expect(screen.getByTestId("register-form")).toBeInTheDocument();
    expect(container.firstElementChild).toHaveAttribute("data-theme", "light");
  });

  it("renders ForgotPasswordPage with light theme wrapper and metadata", () => {
    expect(forgotMeta.title).toContain("Quên mật khẩu");
    const { container } = render(<ForgotPasswordPage />);
    expect(screen.getByTestId("forgot-form")).toBeInTheDocument();
    expect(container.firstElementChild).toHaveAttribute("data-theme", "light");
  });
});

