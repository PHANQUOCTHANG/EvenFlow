import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { LocaleProvider } from "@/components/i18n/locale-provider";
import {
  TURNSTILE_SCRIPT_URL,
  resetTurnstileLoaderForTests,
  type TurnstileApi,
  type TurnstileRenderOptions,
} from "@/lib/turnstile";

import { TurnstileWidget } from "./turnstile-widget";

function renderWithLocale(ui: React.ReactElement) {
  return render(<LocaleProvider>{ui}</LocaleProvider>);
}

describe("TurnstileWidget (EV-176)", () => {
  const originalSiteKey = process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY;

  beforeEach(() => {
    delete process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY;
    delete window.turnstile;
    document.head.querySelectorAll(`script[src="${TURNSTILE_SCRIPT_URL}"]`).forEach((el) => el.remove());
    resetTurnstileLoaderForTests();
  });

  afterEach(() => {
    if (originalSiteKey === undefined) {
      delete process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY;
    } else {
      process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY = originalSiteKey;
    }
    vi.restoreAllMocks();
  });

  it("renders nothing when siteKey is unset and allowMockFallback is false", () => {
    const { container } = renderWithLocale(
      <TurnstileWidget allowMockFallback={false} onVerify={vi.fn()} />,
    );
    expect(container.firstChild).toBeNull();
  });

  it("renders accessible mock fallback when siteKey is unset and allowMockFallback is true", () => {
    const onVerify = vi.fn();
    renderWithLocale(
      <TurnstileWidget siteKey={null} allowMockFallback={true} onVerify={onVerify} />,
    );

    expect(screen.getByTestId("turnstile-mock-fallback")).toBeInTheDocument();
    const btn = screen.getByRole("button", { name: "Tôi là người thật" });
    fireEvent.click(btn);
    expect(onVerify).toHaveBeenCalledTimes(1);
    expect(onVerify.mock.calls[0][0]).toMatch(/^mock-turnstile-\d+$/);
  });

  it("renders Turnstile widget via window.turnstile, forwards callbacks, and removes on unmount", async () => {
    const captured: { opts: TurnstileRenderOptions | null } = { opts: null };
    const remove = vi.fn();
    const api: TurnstileApi = {
      render: vi.fn((_el, opts) => {
        captured.opts = opts;
        return "widget-42";
      }),
      reset: vi.fn(),
      remove,
    };
    window.turnstile = api;

    const onVerify = vi.fn();
    const onExpire = vi.fn();
    const onError = vi.fn();

    const { unmount } = renderWithLocale(
      <TurnstileWidget
        siteKey="site-key-abc"
        action="queue-challenge"
        appearance="always"
        onVerify={onVerify}
        onExpire={onExpire}
        onError={onError}
      />,
    );

    await waitFor(() => {
      expect(api.render).toHaveBeenCalledTimes(1);
    });
    expect(captured.opts).not.toBeNull();
    expect(captured.opts?.sitekey).toBe("site-key-abc");
    expect(captured.opts?.action).toBe("queue-challenge");
    expect(captured.opts?.appearance).toBe("always");

    captured.opts?.callback?.("verified-tok");
    expect(onVerify).toHaveBeenCalledWith("verified-tok");

    captured.opts?.["expired-callback"]?.();
    await waitFor(() => {
      expect(screen.getByText("Mã xác minh đã hết hạn. Vui lòng xác minh lại.")).toBeInTheDocument();
    });
    expect(onExpire).toHaveBeenCalledTimes(1);

    captured.opts?.["error-callback"]?.("300010");
    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent("Xác minh không thành công. Vui lòng thử lại.");
    });
    expect(onError).toHaveBeenCalledWith("300010");

    // Clicking retry cleans up previous widget and renders a new one
    fireEvent.click(screen.getByRole("button", { name: "Thử xác minh lại" }));
    await waitFor(() => {
      expect(remove).toHaveBeenCalledWith("widget-42");
      expect(api.render).toHaveBeenCalledTimes(2);
    });

    unmount();
    expect(remove).toHaveBeenCalledTimes(2);
  });

  it("shows error alert and retry button when script fails to load", async () => {
    const onError = vi.fn();
    renderWithLocale(
      <TurnstileWidget siteKey="site-key-err" allowMockFallback={true} onVerify={vi.fn()} onError={onError} />,
    );

    const script = document.head.querySelector<HTMLScriptElement>(
      `script[src="${TURNSTILE_SCRIPT_URL}"]`,
    );
    expect(script).not.toBeNull();
    script?.dispatchEvent(new Event("error"));

    await waitFor(() => {
      expect(screen.getByRole("alert")).toHaveTextContent("Xác minh không thành công. Vui lòng thử lại.");
    });
    expect(onError).toHaveBeenCalledWith("script-load-failed");
  });
});
