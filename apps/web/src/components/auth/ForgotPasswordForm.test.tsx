import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ToastProvider } from "@/components/ui";
import * as authApi from "@/lib/api/auth";
import ForgotPasswordForm from "./ForgotPasswordForm";

vi.mock("next/image", () => ({
  default: (props: React.ImgHTMLAttributes<HTMLImageElement>) => (
    // eslint-disable-next-line @next/next/no-img-element
    <img alt={props.alt ?? ""} src={typeof props.src === "string" ? props.src : ""} />
  ),
}));

vi.mock("next/link", () => ({
  default: ({ href, children, className }: { href: string; children: React.ReactNode; className?: string }) => (
    <a href={href} className={className}>
      {children}
    </a>
  ),
}));

vi.mock("@/lib/api/auth", () => ({
  requestResetPasswordOTP: vi.fn(),
  resetPassword: vi.fn(),
}));

function renderForm() {
  return render(
    <ToastProvider>
      <ForgotPasswordForm />
    </ToastProvider>,
  );
}

describe("ForgotPasswordForm", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("validates identifier format before requesting OTP", async () => {
    renderForm();

    const input = screen.getByLabelText("Email hoặc Số điện thoại");
    fireEvent.change(input, { target: { value: "invalid-id" } });
    fireEvent.submit(input.closest("form")!);

    await waitFor(() => {
      expect(screen.getByText("Định dạng Email hoặc Số điện thoại (VN) không hợp lệ")).toBeInTheDocument();
    });
    expect(authApi.requestResetPasswordOTP).not.toHaveBeenCalled();
  });

  it("shows error toast when requestResetPasswordOTP fails", async () => {
    vi.mocked(authApi.requestResetPasswordOTP).mockRejectedValueOnce({ detail: "Không tìm thấy tài khoản" });
    renderForm();

    const input = screen.getByLabelText("Email hoặc Số điện thoại");
    fireEvent.change(input, { target: { value: "user@eventflow.local" } });
    fireEvent.submit(input.closest("form")!);

    await waitFor(() => {
      expect(screen.getByText("Không tìm thấy tài khoản")).toBeInTheDocument();
    });
  });

  it("completes full email reset flow through SUCCESS state", async () => {
    vi.mocked(authApi.requestResetPasswordOTP).mockResolvedValueOnce(undefined);
    vi.mocked(authApi.resetPassword).mockResolvedValueOnce(undefined);
    renderForm();

    const idInput = screen.getByLabelText("Email hoặc Số điện thoại");
    fireEvent.change(idInput, { target: { value: "user@eventflow.local" } });
    fireEvent.submit(idInput.closest("form")!);

    await waitFor(() => {
      expect(screen.getByText("Tạo mật khẩu mới")).toBeInTheDocument();
    });
    expect(authApi.requestResetPasswordOTP).toHaveBeenCalledWith("user@eventflow.local");

    const otpBoxes = screen.getAllByRole("textbox");
    fireEvent.paste(otpBoxes[0], {
      clipboardData: { getData: () => "123456" },
    });

    const pwdInput = screen.getByLabelText("Mật khẩu mới");
    const confirmInput = screen.getByLabelText("Xác nhận mật khẩu");
    fireEvent.change(pwdInput, { target: { value: "NewPass@123" } });
    fireEvent.change(confirmInput, { target: { value: "NewPass@123" } });
    fireEvent.submit(pwdInput.closest("form")!);

    await waitFor(() => {
      expect(authApi.resetPassword).toHaveBeenCalledWith("user@eventflow.local", "123456", "NewPass@123");
      expect(screen.getByText("Thành công!")).toBeInTheDocument();
    });
    expect(screen.getByRole("link", { name: "Về trang Đăng nhập" })).toHaveAttribute("href", "/auth/sign-in");
  });

  it("renders Telegram QR instructions for phone identifier and validates mismatched password", async () => {
    vi.mocked(authApi.requestResetPasswordOTP).mockResolvedValueOnce(undefined);
    renderForm();

    const idInput = screen.getByLabelText("Email hoặc Số điện thoại");
    fireEvent.change(idInput, { target: { value: "0912345678" } });
    fireEvent.submit(idInput.closest("form")!);

    await waitFor(() => {
      expect(screen.getByAltText("Telegram Bot QR Code")).toBeInTheDocument();
      expect(screen.getByText("Vui lòng mở Telegram để nhận mã OTP.")).toBeInTheDocument();
    });

    const pwdInput = screen.getByLabelText("Mật khẩu mới");
    const confirmInput = screen.getByLabelText("Xác nhận mật khẩu");
    fireEvent.change(pwdInput, { target: { value: "Password123" } });
    fireEvent.change(confirmInput, { target: { value: "Mismatch123" } });
    fireEvent.submit(pwdInput.closest("form")!);

    await waitFor(() => {
      expect(screen.getByText("Mật khẩu xác nhận không khớp")).toBeInTheDocument();
    });
  });
});

