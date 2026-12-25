import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ToastProvider } from "@/components/ui";
import * as authApi from "@/lib/api/auth";
import RegisterForm from "./RegisterForm";

const identity: authApi.IdentityResponse = {
  id: "u-1",
  role: "buyer",
  created_at: "2026-01-01T00:00:00Z",
};

vi.mock("next/image", () => ({
  default: (props: React.ImgHTMLAttributes<HTMLImageElement>) => (
    // eslint-disable-next-line @next/next/no-img-element
    <img alt={props.alt ?? ""} src={typeof props.src === "string" ? props.src : ""} />
  ),
}));

vi.mock("next/link", () => ({
  default: ({
    href,
    children,
    className,
    onClick,
  }: {
    href: string;
    children: React.ReactNode;
    className?: string;
    onClick?: React.MouseEventHandler<HTMLAnchorElement>;
  }) => (
    <a href={href} className={className} onClick={onClick}>
      {children}
    </a>
  ),
}));

vi.mock("@react-oauth/google", () => ({
  GoogleOAuthProvider: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  GoogleLogin: ({
    onSuccess,
    onError,
  }: {
    onSuccess?: (res: { credential?: string }) => void;
    onError?: () => void;
  }) => (
    <div>
      <button type="button" data-testid="google-success" onClick={() => onSuccess?.({ credential: "google-jwt" })}>
        Google OK
      </button>
      <button type="button" data-testid="google-error" onClick={() => onError?.()}>
        Google Fail
      </button>
    </div>
  ),
}));

vi.mock("@/lib/api/auth", () => ({
  requestRegistrationOTP: vi.fn(),
  verifyRegistrationOTP: vi.fn(),
  loginWithGoogle: vi.fn(),
  REGISTERED_LOGIN_FAILED: "REGISTERED_LOGIN_FAILED",
}));

function renderRegister() {
  return render(
    <ToastProvider>
      <RegisterForm />
    </ToastProvider>,
  );
}

describe("RegisterForm", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    window.sessionStorage.clear();
  });

  it("validates identifier, password rules, mismatch, and terms checkbox client-side", async () => {
    renderRegister();

    fireEvent.change(screen.getByLabelText("Email hoặc Số điện thoại"), { target: { value: "bad-id" } });
    fireEvent.change(screen.getByLabelText("Mật khẩu"), { target: { value: "123" } });
    fireEvent.change(screen.getByLabelText("Xác nhận mật khẩu"), { target: { value: "456" } });
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));

    await waitFor(() => {
      expect(screen.getByText("Định dạng Email hoặc Số điện thoại (VN) không hợp lệ")).toBeInTheDocument();
      expect(screen.getByText("Mật khẩu phải có tối thiểu 8 ký tự")).toBeInTheDocument();
      expect(screen.getByText("Mật khẩu xác nhận không khớp")).toBeInTheDocument();
      expect(screen.getByText("Bạn phải đồng ý với điều khoản sử dụng")).toBeInTheDocument();
    });
    expect(authApi.requestRegistrationOTP).not.toHaveBeenCalled();
  });

  it("completes email registration flow and stores identifier on sign-in click", async () => {
    vi.mocked(authApi.requestRegistrationOTP).mockResolvedValueOnce(undefined);
    vi.mocked(authApi.verifyRegistrationOTP).mockResolvedValueOnce(identity);
    renderRegister();

    fireEvent.change(screen.getByLabelText("Email hoặc Số điện thoại"), { target: { value: "buyer@eventflow.local" } });
    fireEvent.change(screen.getByLabelText("Mật khẩu"), { target: { value: "StrongPass@1" } });
    fireEvent.change(screen.getByLabelText("Xác nhận mật khẩu"), { target: { value: "StrongPass@1" } });
    fireEvent.click(screen.getByRole("checkbox"));
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));

    await waitFor(() => {
      expect(authApi.requestRegistrationOTP).toHaveBeenCalledWith("buyer@eventflow.local");
      expect(screen.getByText("Xác thực OTP")).toBeInTheDocument();
    });

    const otpInputs = screen.getAllByRole("textbox");
    fireEvent.paste(otpInputs[0], { clipboardData: { getData: () => "123456" } });
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận tài khoản" }));

    await waitFor(() => {
      expect(authApi.verifyRegistrationOTP).toHaveBeenCalledWith("buyer@eventflow.local", "StrongPass@1", "123456");
      expect(screen.getByText("Xác thực thành công!")).toBeInTheDocument();
    });

    const signInLink = screen.getByRole("link", { name: "Về trang Đăng nhập" });
    fireEvent.click(signInLink);
    expect(window.sessionStorage.getItem("ef:signin:identifier")).toBe("buyer@eventflow.local");
  });

  it("handles REGISTERED_LOGIN_FAILED by showing pending login message", async () => {
    vi.mocked(authApi.requestRegistrationOTP).mockResolvedValueOnce(undefined);
    vi.mocked(authApi.verifyRegistrationOTP).mockRejectedValueOnce({ code: "REGISTERED_LOGIN_FAILED" });
    renderRegister();

    fireEvent.change(screen.getByLabelText("Email hoặc Số điện thoại"), { target: { value: "buyer@eventflow.local" } });
    fireEvent.change(screen.getByLabelText("Mật khẩu"), { target: { value: "StrongPass@1" } });
    fireEvent.change(screen.getByLabelText("Xác nhận mật khẩu"), { target: { value: "StrongPass@1" } });
    fireEvent.click(screen.getByRole("checkbox"));
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));

    await waitFor(() => {
      expect(screen.getByText("Xác thực OTP")).toBeInTheDocument();
    });

    const otpInputs = screen.getAllByRole("textbox");
    fireEvent.paste(otpInputs[0], { clipboardData: { getData: () => "123456" } });
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận tài khoản" }));

    await waitFor(() => {
      expect(screen.getByText("Tài khoản đã được tạo, vui lòng đăng nhập để tiếp tục.")).toBeInTheDocument();
    });
  });

  it("switches to Telegram OTP for Vietnamese phone numbers and supports verify/cancel", async () => {
    vi.mocked(authApi.requestRegistrationOTP).mockResolvedValueOnce(undefined);
    vi.mocked(authApi.verifyRegistrationOTP)
      .mockRejectedValueOnce({ detail: "OTP Telegram sai" })
      .mockResolvedValueOnce(identity);
    renderRegister();

    fireEvent.change(screen.getByLabelText("Email hoặc Số điện thoại"), { target: { value: "0912345678" } });
    expect(screen.getByText(/Mã OTP sẽ được gửi qua ứng dụng/)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("Mật khẩu"), { target: { value: "StrongPass@1" } });
    fireEvent.change(screen.getByLabelText("Xác nhận mật khẩu"), { target: { value: "StrongPass@1" } });
    fireEvent.click(screen.getByRole("checkbox"));
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));

    await waitFor(() => {
      expect(screen.getByText("Xác thực qua Telegram")).toBeInTheDocument();
      expect(screen.getByAltText("Telegram Bot QR Code")).toBeInTheDocument();
    });

    const otpInputs = screen.getAllByRole("textbox");
    fireEvent.paste(otpInputs[0], { clipboardData: { getData: () => "654321" } });
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận" }));

    await waitFor(() => {
      expect(screen.getByText("OTP Telegram sai")).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole("button", { name: "Bạn không sử dụng Telegram? Quay lại" }));
    expect(screen.getByText("Đăng ký mới")).toBeInTheDocument();
  });

  it("shows error toast when requestRegistrationOTP rejects", async () => {
    vi.mocked(authApi.requestRegistrationOTP).mockRejectedValueOnce({ detail: "Email đã tồn tại" });
    renderRegister();

    fireEvent.change(screen.getByLabelText("Email hoặc Số điện thoại"), { target: { value: "dup@eventflow.local" } });
    fireEvent.change(screen.getByLabelText("Mật khẩu"), { target: { value: "StrongPass@1" } });
    fireEvent.change(screen.getByLabelText("Xác nhận mật khẩu"), { target: { value: "StrongPass@1" } });
    fireEvent.click(screen.getByRole("checkbox"));
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));

    await waitFor(() => {
      expect(screen.getByText("Email đã tồn tại")).toBeInTheDocument();
    });
  });

  it("handles Google OAuth success, rejected login, and onError", async () => {
    vi.mocked(authApi.loginWithGoogle)
      .mockResolvedValueOnce(identity)
      .mockRejectedValueOnce({ detail: "Google token từ chối" });
    renderRegister();

    fireEvent.click(screen.getByTestId("google-success"));
    await waitFor(() => {
      expect(authApi.loginWithGoogle).toHaveBeenCalledWith("google-jwt");
      expect(screen.getByText("Đăng nhập thành công!")).toBeInTheDocument();
    });

    fireEvent.click(screen.getByTestId("google-success"));
    await waitFor(() => {
      expect(screen.getByText("Google token từ chối")).toBeInTheDocument();
    });

    fireEvent.click(screen.getByTestId("google-error"));
    expect(screen.getByText("Đăng nhập Google bị hủy hoặc thất bại.")).toBeInTheDocument();
  });
});
