"use client";

import { useEffect, useRef, useState } from "react";

import { useT } from "@/components/i18n/locale-provider";
import { Button, Spinner } from "@/components/ui";
import { cn } from "@/lib/cn";
import { getTurnstileSiteKey, loadTurnstileScript, type TurnstileApi } from "@/lib/turnstile";

export interface TurnstileWidgetProps {
  siteKey?: string | null;
  action?: "queue-join" | "queue-challenge";
  appearance?: "always" | "execute" | "interaction-only";
  theme?: "auto" | "light" | "dark";
  allowMockFallback?: boolean;
  onVerify: (token: string) => void;
  onExpire?: () => void;
  onError?: (errorCode?: string) => void;
  className?: string;
}

type WidgetStatus = "loading" | "ready" | "expired" | "error";

export function TurnstileWidget({
  siteKey,
  action = "queue-challenge",
  appearance = "always",
  theme = "auto",
  allowMockFallback = false,
  onVerify,
  onExpire,
  onError,
  className,
}: TurnstileWidgetProps) {
  const t = useT();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const apiRef = useRef<TurnstileApi | null>(null);
  const widgetIdRef = useRef<string | null>(null);

  const onVerifyRef = useRef(onVerify);
  const onExpireRef = useRef(onExpire);
  const onErrorRef = useRef(onError);
  useEffect(() => {
    onVerifyRef.current = onVerify;
    onExpireRef.current = onExpire;
    onErrorRef.current = onError;
  }, [onVerify, onExpire, onError]);

  const [status, setStatus] = useState<WidgetStatus>("loading");
  const [reloadTick, setReloadTick] = useState(0);

  const effectiveSiteKey =
    siteKey !== undefined ? (siteKey?.trim() || null) : getTurnstileSiteKey();

  useEffect(() => {
    if (!effectiveSiteKey) return;

    let cancelled = false;
    setStatus("loading");

    loadTurnstileScript()
      .then((api) => {
        if (cancelled || !containerRef.current) return;
        apiRef.current = api;
        const id = api.render(containerRef.current, {
          sitekey: effectiveSiteKey,
          action,
          appearance,
          theme,
          callback: (token: string) => {
            if (cancelled) return;
            setStatus("ready");
            onVerifyRef.current(token);
          },
          "expired-callback": () => {
            if (cancelled) return;
            setStatus("expired");
            onExpireRef.current?.();
          },
          "error-callback": (errorCode?: string) => {
            if (cancelled) return;
            setStatus("error");
            onErrorRef.current?.(errorCode);
          },
        });
        widgetIdRef.current = id;
        setStatus("ready");
      })
      .catch(() => {
        if (cancelled) return;
        setStatus("error");
        onErrorRef.current?.("script-load-failed");
      });

    return () => {
      cancelled = true;
      if (apiRef.current && widgetIdRef.current !== null) {
        try {
          apiRef.current.remove(widgetIdRef.current);
        } catch {
          // Ignore teardown errors if DOM node was already detached
        }
        widgetIdRef.current = null;
      }
    };
  }, [effectiveSiteKey, action, appearance, theme, reloadTick]);

  // Unconfigured at join step: render nothing so default flows remain unchanged.
  if (!effectiveSiteKey && !allowMockFallback) {
    return null;
  }

  // Unconfigured at challenge step: accessible mock trigger (token still verified server-side).
  if (!effectiveSiteKey && allowMockFallback) {
    return (
      <div
        data-testid="turnstile-mock-fallback"
        className={cn(
          "flex flex-col items-center gap-sm rounded-card border border-border bg-surface-subtle p-md text-center",
          className,
        )}
      >
        <p className="text-body-sm text-fg-muted">{t("waiting.challengeMockNote")}</p>
        <Button
          variant="primary"
          size="md"
          onClick={() => onVerify(`mock-turnstile-${Date.now()}`)}
        >
          {t("waiting.challengeMockAction")}
        </Button>
      </div>
    );
  }

  const handleRetry = () => {
    setStatus("loading");
    setReloadTick((n) => n + 1);
  };

  return (
    <div className={cn("flex flex-col items-center gap-sm", className)}>
      {status === "loading" ? (
        <div role="status" aria-live="polite" className="flex items-center gap-xs text-body-sm text-fg-muted">
          <Spinner size="sm" />
          <span>{t("waiting.challengeLoading")}</span>
        </div>
      ) : null}

      <div
        ref={containerRef}
        data-testid="turnstile-container"
        data-action={action}
        data-appearance={appearance}
      />

      {status === "expired" ? (
        <div role="status" aria-live="polite" className="flex flex-col items-center gap-xs text-center">
          <p className="text-body-sm text-fg-muted">{t("waiting.challengeExpired")}</p>
          <Button variant="secondary" size="sm" onClick={handleRetry}>
            {t("waiting.challengeRetry")}
          </Button>
        </div>
      ) : null}

      {status === "error" ? (
        <div
          role="alert"
          className="flex flex-col items-center gap-xs rounded-card border border-danger bg-danger-soft px-md py-sm text-center"
        >
          <p className="text-body-sm text-danger">{t("waiting.challengeError")}</p>
          <Button variant="secondary" size="sm" onClick={handleRetry}>
            {t("waiting.challengeRetry")}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
