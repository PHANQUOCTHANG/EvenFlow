import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ToastProvider } from "@/components/ui";
import OTPVerification from "./OTPVerification";

vi.mock("next/image", () => ({
  default: (props: React.ImgHTMLAttributes<HTMLImageElement>) => (
    // eslint-disable-next-line @next/next/no-img-element
    <img alt={props.alt ?? ""} src={typeof props.src === "string" ? props.src : ""} />
  ),
}));

function renderOTP(overrides?: Partial<React.ComponentProps<typeof OTPVerification>>) {
  const onVerify = vi.fn().mockResolvedValue(undefined);
  const onResend = vi.fn().mockResolvedValue(undefined);
  const onCancel = vi.fn();
  render(
    <ToastProvider>
      <OTPVerification
        identifier="buyer@eventflow.local"
        onVerify={onVerify}
        onResend={onResend}
        onCancel={onCancel}
        {...overrides}
      />
    </ToastProvider>,
  );
  return { onVerify, onResend, onCancel };
}

describe("OTPVerification", () => {
  beforeEach(() => {
    vi.useRealTimers();
  });

  it("renders identifier, focuses first box, and enables submit after 6 digits", async () => {
    const { onVerify } = renderOTP();
    expect(screen.getByText("buyer@eventflow.local")).toBeInTheDocument();

    const inputs = screen.getAllByRole("textbox");
    expect(inputs).toHaveLength(6);
    expect(document.activeElement).toBe(inputs[0]);

    const submitBtn = screen.getByRole("button", { name: "Xác nhận tài khoản" });
    expect(submitBtn).toBeDisabled();

    // Non-numeric input is ignored
    fireEvent.change(inputs[0], { target: { value: "a" } });
    expect(inputs[0]).toHaveValue("");

    "123456".split("").forEach((d, idx) => {
      fireEvent.change(inputs[idx], { target: { value: d } });
    });

    expect(submitBtn).toBeEnabled();
    fireEvent.click(submitBtn);

    await waitFor(() => {
      expect(onVerify).toHaveBeenCalledWith("123456");
    });
  });

  it("supports pasting 6 digits, backspace navigation, and Enter submit", async () => {
    const { onVerify } = renderOTP();
    const inputs = screen.getAllByRole("textbox");

    fireEvent.paste(inputs[0], {
      clipboardData: { getData: () => "654321" },
    });
    expect(inputs.map((i) => (i as HTMLInputElement).value).join("")).toBe("654321");

    fireEvent.change(inputs[5], { target: { value: "" } });
    fireEvent.keyDown(inputs[5], { key: "Backspace" });
    expect(document.activeElement).toBe(inputs[4]);

    fireEvent.change(inputs[5], { target: { value: "9" } });
    fireEvent.keyDown(inputs[5], { key: "Enter" });
    await waitFor(() => {
      expect(onVerify).toHaveBeenCalledWith("654329");
    });
  });

  it("clears OTP inputs and shows error toast when onVerify rejects", async () => {
    const onVerify = vi.fn().mockRejectedValue({ detail: "OTP sai" });
    renderOTP({ onVerify });
    const inputs = screen.getAllByRole("textbox");

    fireEvent.paste(inputs[0], {
      clipboardData: { getData: () => "111222" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận tài khoản" }));

    await waitFor(() => {
      expect(screen.getByText("OTP sai")).toBeInTheDocument();
    });
    expect(inputs.every((i) => (i as HTMLInputElement).value === "")).toBe(true);
  });

  it("counts down resend timer, resends OTP, and handles cancel", async () => {
    vi.useFakeTimers();
    const { onResend, onCancel } = renderOTP();

    expect(screen.getByText("Gửi lại sau 60s")).toBeInTheDocument();
    act(() => {
      vi.advanceTimersByTime(60_000);
    });

    const resendBtn = screen.getByRole("button", { name: "Gửi lại mã ngay" });
    await act(async () => {
      fireEvent.click(resendBtn);
    });
    expect(onResend).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole("button", { name: "Quay lại sửa thông tin" }));
    expect(onCancel).toHaveBeenCalledTimes(1);
  });
});

