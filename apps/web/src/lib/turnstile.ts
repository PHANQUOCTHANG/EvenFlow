/**
 * Cloudflare Turnstile loader and single-use join token helpers (EV-176 / EVF-103).
 *
 * Security boundary: tokens returned by Turnstile are ALWAYS verified server-side
 * by services/antibot (evaluate_join.go). The browser only collects and forwards them.
 */

export const TURNSTILE_SCRIPT_URL =
  "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";

/** Storage key prefix cleared on logout / user switch via BUY_FLOW_PREFIXES in session.ts. */
export const TURNSTILE_TOKEN_PREFIX = "ef:turnstile:join:";

const DEFAULT_TOKEN_MAX_AGE_MS = 240_000;

export interface TurnstileRenderOptions {
  sitekey: string;
  action?: string;
  appearance?: "always" | "execute" | "interaction-only";
  theme?: "auto" | "light" | "dark";
  callback?: (token: string) => void;
  "expired-callback"?: () => void;
  "error-callback"?: (errorCode?: string) => void;
}

export interface TurnstileApi {
  render: (container: HTMLElement | string, options: TurnstileRenderOptions) => string;
  reset: (widgetId?: string) => void;
  remove: (widgetId?: string) => void;
}

declare global {
  interface Window {
    turnstile?: TurnstileApi;
  }
}

interface StoredTurnstileToken {
  token: string;
  captured_at_ms: number;
}

let inflightLoad: Promise<TurnstileApi> | null = null;
const memoryPendingTokens = new Map<string, StoredTurnstileToken>();

/** Read the public Turnstile site key injected at build time. Returns null when unset. */
export function getTurnstileSiteKey(): string | null {
  const raw = process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY;
  const trimmed = typeof raw === "string" ? raw.trim() : "";
  return trimmed.length > 0 ? trimmed : null;
}

/** True when NEXT_PUBLIC_TURNSTILE_SITE_KEY is configured with a non-empty value. */
export function isTurnstileConfigured(): boolean {
  return getTurnstileSiteKey() !== null;
}

/** Reset the cached script loader promise (used by unit tests). */
export function resetTurnstileLoaderForTests(): void {
  inflightLoad = null;
}

/** Clear all in-memory pending Turnstile tokens (used by unit tests). */
export function clearPendingTurnstileTokensForTests(): void {
  memoryPendingTokens.clear();
}

/**
 * Load the Cloudflare Turnstile script once (singleflight) in explicit render mode.
 * Resets the cached promise on error so subsequent retries can attempt loading again.
 */
export function loadTurnstileScript(): Promise<TurnstileApi> {
  if (typeof window === "undefined" || typeof document === "undefined") {
    return Promise.reject(new Error("Turnstile chỉ khả dụng trên trình duyệt."));
  }
  if (window.turnstile) {
    return Promise.resolve(window.turnstile);
  }
  if (inflightLoad) {
    return inflightLoad;
  }

  inflightLoad = new Promise<TurnstileApi>((resolve, reject) => {
    const existing = document.querySelector<HTMLScriptElement>(
      `script[src="${TURNSTILE_SCRIPT_URL}"]`,
    );
    const script = existing ?? document.createElement("script");

    const cleanup = () => {
      script.removeEventListener("load", onLoad);
      script.removeEventListener("error", onError);
    };

    const onLoad = () => {
      cleanup();
      if (window.turnstile) {
        resolve(window.turnstile);
      } else {
        inflightLoad = null;
        reject(new Error("Turnstile script loaded but window.turnstile is unavailable."));
      }
    };

    const onError = () => {
      cleanup();
      inflightLoad = null;
      if (!existing && script.parentNode) {
        script.parentNode.removeChild(script);
      }
      reject(new Error("Không thể tải tiện ích xác minh Cloudflare Turnstile."));
    };

    script.addEventListener("load", onLoad);
    script.addEventListener("error", onError);

    if (!existing) {
      script.src = TURNSTILE_SCRIPT_URL;
      script.async = true;
      script.defer = true;
      document.head.appendChild(script);
    }
  });

  return inflightLoad;
}

function tokenStorageKey(eventId: string): string {
  return `${TURNSTILE_TOKEN_PREFIX}${eventId}`;
}

function getSessionStorage(): Storage | null {
  try {
    return typeof window === "undefined" ? null : (window.sessionStorage ?? null);
  } catch {
    return null;
  }
}

/** Stash a freshly verified Turnstile token before navigating from the event page to /waiting. */
export function stashPendingTurnstileToken(
  eventId: string,
  token: string,
  opts: { nowMs?: number } = {},
): void {
  const trimmed = typeof token === "string" ? token.trim() : "";
  if (!eventId || !trimmed) return;
  const entry: StoredTurnstileToken = {
    token: trimmed,
    captured_at_ms: opts.nowMs ?? Date.now(),
  };
  memoryPendingTokens.set(eventId, entry);
  const ss = getSessionStorage();
  if (!ss) return;
  try {
    ss.setItem(tokenStorageKey(eventId), JSON.stringify(entry));
  } catch {
    // Fallback remains in memoryPendingTokens
  }
}

/**
 * Consume and delete a stashed Turnstile token for an event (single-use).
 * Returns null if missing, corrupt, or older than maxAgeMs (default 240s).
 */
export function consumePendingTurnstileToken(
  eventId: string,
  opts: { maxAgeMs?: number; nowMs?: number } = {},
): string | null {
  if (!eventId) return null;
  const maxAgeMs = opts.maxAgeMs ?? DEFAULT_TOKEN_MAX_AGE_MS;
  const nowMs = opts.nowMs ?? Date.now();
  const key = tokenStorageKey(eventId);
  let parsed: StoredTurnstileToken | null = null;

  const ss = getSessionStorage();
  if (ss) {
    try {
      const raw = ss.getItem(key);
      ss.removeItem(key);
      if (raw) {
        const candidate: unknown = JSON.parse(raw);
        if (
          candidate &&
          typeof candidate === "object" &&
          typeof (candidate as Partial<StoredTurnstileToken>).token === "string" &&
          typeof (candidate as Partial<StoredTurnstileToken>).captured_at_ms === "number"
        ) {
          parsed = candidate as StoredTurnstileToken;
        }
      }
    } catch {
      parsed = null;
    }
  }

  const mem = memoryPendingTokens.get(eventId) ?? null;
  memoryPendingTokens.delete(eventId);

  const chosen = parsed ?? mem;
  if (!chosen) return null;
  const trimmed = chosen.token.trim();
  if (!trimmed) return null;
  if (nowMs - chosen.captured_at_ms > maxAgeMs) return null;
  return trimmed;
}
