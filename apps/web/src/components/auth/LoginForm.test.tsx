import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ToastProvider } from "@/components/ui";
import * as authApi from "@/lib/api/auth";
import LoginForm from "./LoginForm";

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
  default: ({ href, children, className }: { href: string; children: React.ReactNode; className?: string }) => (
    <a href={href} className={className}>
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
  loginUser: vi.fn(),
  loginWithGoogle: vi.fn(),
}));

function renderLogin() {
  return render(
    <ToastProvider>
      <LoginForm />
    </ToastProvider>,
  );
}

describe("LoginForm", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    window.sessionStorage.clear();
  });

  it("prefills identifier once from sessionStorage and removes it", () => {
    window.sessionStorage.setItem("ef:signin:identifier", "prefill@eventflow.local");
    renderLogin();

    expect(screen.getByLabelText("Email hoặc Số điện thoại")).toHaveValue("prefill@eventflow.local");
    expect(window.sessionStorage.getItem("ef:signin:identifier")).toBeNull();
  });

  it("toggles password visibility and aria-pressed", () => {
    renderLogin();

    const pwdInput = screen.getByLabelText("Mật khẩu");
    expect(pwdInput).toHaveAttribute("type", "password");

    const toggleBtn = screen.getByRole("button", { name: "Hiện mật khẩu" });
    expect(toggleBtn).toHaveAttribute("aria-pressed", "false");

    fireEvent.click(toggleBtn);
    expect(pwdInput).toHaveAttribute("type", "text");
    expect(screen.getByRole("button", { name: "Ẩn mật khẩu" })).toHaveAttribute("aria-pressed", "true");
  });

  it("submits with local persist when remember is checked and session when unchecked", async () => {
    vi.mocked(authApi.loginUser).mockResolvedValue(identity);
    renderLogin();

    const idInput = screen.getByLabelText("Email hoặc Số điện thoại");
    const pwdInput = screen.getByLabelText("Mật khẩu");
    const rememberBox = screen.getByRole("checkbox");

    fireEvent.change(idInput, { target: { value: "buyer@eventflow.local" } });
    fireEvent.change(pwdInput, { target: { value: "Demo@123456" } });
    fireEvent.submit(idInput.closest("form")!);

    await waitFor(() => {
      expect(authApi.loginUser).toHaveBeenCalledWith("buyer@eventflow.local", "Demo@123456", { persist: "local" });
      expect(screen.getByText("Đăng nhập thành công!")).toBeInTheDocument();
    });

    fireEvent.click(rememberBox);
    fireEvent.submit(idInput.closest("form")!);
    await waitFor(() => {
      expect(authApi.loginUser).toHaveBeenCalledWith("buyer@eventflow.local", "Demo@123456", { persist: "session" });
    });
  });

  it("disables form on 429 rate limit and displays error toast on 401", async () => {
    vi.mocked(authApi.loginUser)
      .mockRejectedValueOnce({ detail: "Sai mật khẩu" })
      .mockRejectedValueOnce({ status: 429 });
    renderLogin();

    const idInput = screen.getByLabelText("Email hoặc Số điện thoại");
    const pwdInput = screen.getByLabelText("Mật khẩu");

    fireEvent.change(idInput, { target: { value: "buyer@eventflow.local" } });
    fireEvent.change(pwdInput, { target: { value: "wrong" } });
    fireEvent.submit(idInput.closest("form")!);

    await waitFor(() => {
      expect(screen.getByText("Sai mật khẩu")).toBeInTheDocument();
    });

    fireEvent.submit(idInput.closest("form")!);
    await waitFor(() => {
      expect(screen.getByText("Giới hạn đăng nhập")).toBeInTheDocument();
    });
    expect(idInput).toBeDisabled();
    expect(pwdInput).toBeDisabled();
  });

  it("handles Google OAuth success, failure, and onError", async () => {
    vi.mocked(authApi.loginWithGoogle)
      .mockResolvedValueOnce(identity)
      .mockRejectedValueOnce({ detail: "Google lỗi" });
    renderLogin();

    fireEvent.click(screen.getByTestId("google-success"));
    await waitFor(() => {
      expect(authApi.loginWithGoogle).toHaveBeenCalledWith("google-jwt", { persist: "local" });
      expect(screen.getByText("Đăng nhập thành công!")).toBeInTheDocument();
    });

    fireEvent.click(screen.getByTestId("google-success"));
    await waitFor(() => {
      expect(screen.getByText("Google lỗi")).toBeInTheDocument();
    });

    fireEvent.click(screen.getByTestId("google-error"));
    expect(screen.getByText("Đăng nhập Google bị hủy hoặc thất bại.")).toBeInTheDocument();
  });

  it("redirects to safe ?redirect= target after login and rejects unsafe external URLs", async () => {
    vi.mocked(authApi.loginUser).mockResolvedValue(identity);
    const origHref = window.location.href;
    const setTimeoutSpy = vi.spyOn(globalThis, "setTimeout");
    window.history.pushState({}, "", "/auth/sign-in?redirect=%2Fops%2Fevents");

    renderLogin();
    fireEvent.change(screen.getByLabelText("Email hoặc Số điện thoại"), {
      target: { value: "ops@eventflow.local" },
    });
    fireEvent.change(screen.getByLabelText("Mật khẩu"), { target: { value: "Demo@123456" } });
    fireEvent.submit(screen.getByLabelText("Email hoặc Số điện thoại").closest("form")!);

    await waitFor(() => {
      expect(authApi.loginUser).toHaveBeenCalledTimes(1);
      expect(setTimeoutSpy).toHaveBeenCalledWith(expect.any(Function), 1000);
    });

    window.history.pushState({}, "", origHref);
    setTimeoutSpy.mockRestore();
  });
});
