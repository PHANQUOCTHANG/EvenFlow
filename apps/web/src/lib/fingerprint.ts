/**
 * Client behavioral and device signal collector (EV-173 / EVF-100).
 *
 * Collects signals consumed by services/antibot (internal/domain/signal.go: ParseSignals)
 * for rules R1-R7 without slowing page rendering (< 10 ms per snapshot):
 * - Behavioral: mouse_moves, key_presses (non-repeat), scroll_events, render_to_click_ms
 * - Environment: webdriver, has_webgl, timezone_offset_min, font_count, user_agent, device_fp
 * - Sequence (R7): optional seat_sequence_hash (FNV-1a 64-bit hex of recent tier/qty actions)
 * - Integrity: collected_at_ms + deterministic FNV-1a 64-bit signal_hash
 */

import { getDeviceFingerprint } from "@/lib/device";

export interface ClientSignals {
  render_to_click_ms: number;
  mouse_moves: number;
  key_presses: number;
  scroll_events: number;
  webdriver: boolean;
  has_webgl: boolean;
  timezone_offset_min: number;
  font_count: number;
  user_agent: string;
  device_fp: string;
  seat_sequence_hash?: string;
  collected_at_ms: number;
  signal_hash: string;
}

export interface EnvironmentSignals {
  webdriver: boolean;
  has_webgl: boolean;
  timezone_offset_min: number;
  font_count: number;
  user_agent: string;
  device_fp: string;
}

export interface SignalSnapshotOptions {
  clicked?: boolean;
  includeSeatSequence?: boolean;
}

export interface SignalTrackerOptions {
  now?: () => number;
  perfNow?: () => number;
}

export interface SignalTracker {
  start: () => void;
  stop: () => void;
  recordAction: (action: string) => void;
  markClick: (atPerfMs?: number) => void;
  snapshot: (opts?: SignalSnapshotOptions) => ClientSignals;
}

const MAX_COUNTER = 10_000;
const MAX_ACTIONS = 32;
const DEFAULT_PENDING_MAX_AGE_MS = 60_000;

/** Storage key prefix cleared on logout / user switch via BUY_FLOW_PREFIXES in session.ts. */
export const JOIN_SIGNALS_PREFIX = "ef:signals:join:";

const FONT_PROBE_TEXT = "mmmmmmmmmmlli";
const FONT_BASE_FAMILIES = ["monospace", "sans-serif", "serif"] as const;
const FONT_CANDIDATES = [
  "Arial",
  "Helvetica",
  "Times New Roman",
  "Courier New",
  "Georgia",
  "Verdana",
  "Trebuchet MS",
  "Segoe UI",
  "Roboto",
  "SF Pro Text",
  "Helvetica Neue",
  "Ubuntu",
  "Noto Sans",
  "DejaVu Sans",
  "Liberation Sans",
  "Tahoma",
  "Consolas",
  "Monaco",
] as const;

let cachedWebGL: boolean | null = null;
let cachedFontCount: number | null = null;

/** Reset cached environment probes (used by unit tests). */
export function resetEnvironmentProbeCacheForTests(): void {
  cachedWebGL = null;
  cachedFontCount = null;
}

function encodeUtf8(str: string): Uint8Array {
  if (typeof TextEncoder !== "undefined") {
    return new TextEncoder().encode(str);
  }
  const encoded = unescape(encodeURIComponent(str));
  const out = new Uint8Array(encoded.length);
  for (let i = 0; i < encoded.length; i++) {
    out[i] = encoded.charCodeAt(i);
  }
  return out;
}

/**
 * FNV-1a 64-bit digest as 16 lowercase hex chars using 16-bit limbs (no BigInt required).
 * Matches tests/load/lib/signals.js.
 */
export function fnv1a64Hex(input: string): string {
  // offset basis 0xcbf29ce484222325, limbs little-endian
  let h = [0x2325, 0x8422, 0x9ce4, 0xcbf2];
  const bytes = encodeUtf8(input);
  for (let i = 0; i < bytes.length; i++) {
    h[0] ^= bytes[i];
    // h * 0x100000001b3 = h * 0x1b3 + (h << 40)
    const r = [0, 0, 0, 0];
    let carry = 0;
    for (let j = 0; j < 4; j++) {
      const v = h[j] * 0x1b3 + carry;
      r[j] = v & 0xffff;
      carry = Math.floor(v / 0x10000);
    }
    const s = [0, 0, (h[0] << 8) & 0xffff, ((h[1] << 8) | (h[0] >>> 8)) & 0xffff];
    carry = 0;
    for (let j = 0; j < 4; j++) {
      const v = r[j] + s[j] + carry;
      r[j] = v & 0xffff;
      carry = v >>> 16;
    }
    h = r;
  }
  return h
    .slice()
    .reverse()
    .map((x) => x.toString(16).padStart(4, "0"))
    .join("");
}

/** Compute deterministic integrity digest over all signal fields except signal_hash. */
export function computeSignalHash(signals: Omit<ClientSignals, "signal_hash">): string {
  const canonical = [
    signals.render_to_click_ms,
    signals.mouse_moves,
    signals.key_presses,
    signals.scroll_events,
    signals.webdriver ? 1 : 0,
    signals.has_webgl ? 1 : 0,
    signals.timezone_offset_min,
    signals.font_count,
    signals.user_agent,
    signals.device_fp,
    signals.seat_sequence_hash ?? "",
    signals.collected_at_ms,
  ].join("|");
  return fnv1a64Hex(canonical);
}

/** Verify signal_hash matches the recomputed digest for the provided payload. */
export function verifySignalHash(signals: ClientSignals): boolean {
  if (!signals || typeof signals.signal_hash !== "string" || signals.signal_hash.length !== 16) {
    return false;
  }
  return computeSignalHash(signals) === signals.signal_hash;
}

function detectWebGL(): boolean {
  if (cachedWebGL !== null) return cachedWebGL;
  if (typeof window === "undefined" || typeof document === "undefined") return false;
  const win = window as unknown as {
    WebGLRenderingContext?: unknown;
    WebGL2RenderingContext?: unknown;
  };
  if (typeof win.WebGLRenderingContext === "undefined" && typeof win.WebGL2RenderingContext === "undefined") {
    cachedWebGL = false;
    return false;
  }
  try {
    const canvas = document.createElement("canvas");
    const ctx =
      canvas.getContext("webgl2") ??
      canvas.getContext("webgl") ??
      canvas.getContext("experimental-webgl");
    cachedWebGL = Boolean(ctx);
  } catch {
    cachedWebGL = false;
  }
  return cachedWebGL;
}

function detectFontCount(): number {
  if (cachedFontCount !== null) return cachedFontCount;
  if (typeof window === "undefined" || typeof document === "undefined") return 0;
  if (typeof (window as unknown as { CanvasRenderingContext2D?: unknown }).CanvasRenderingContext2D === "undefined") {
    cachedFontCount = 0;
    return 0;
  }
  try {
    const canvas = document.createElement("canvas");
    const ctx = canvas.getContext("2d");
    if (!ctx || typeof ctx.measureText !== "function") {
      cachedFontCount = 0;
      return 0;
    }
    const baseWidths: Record<string, number> = {};
    for (const base of FONT_BASE_FAMILIES) {
      ctx.font = `72px ${base}`;
      baseWidths[base] = ctx.measureText(FONT_PROBE_TEXT).width;
    }
    let count = 0;
    for (const family of FONT_CANDIDATES) {
      let detected = false;
      for (const base of FONT_BASE_FAMILIES) {
        ctx.font = `72px "${family}", ${base}`;
        if (ctx.measureText(FONT_PROBE_TEXT).width !== baseWidths[base]) {
          detected = true;
          break;
        }
      }
      if (detected) count += 1;
    }
    cachedFontCount = count;
  } catch {
    cachedFontCount = 0;
  }
  return cachedFontCount;
}

/** Collect cached browser environment & device fingerprint signals. Safe on SSR. */
export function detectEnvironment(): EnvironmentSignals {
  const isBrowser = typeof window !== "undefined";
  const nav = isBrowser && typeof navigator !== "undefined" ? navigator : null;
  return {
    webdriver: Boolean(nav && (nav as Navigator & { webdriver?: boolean }).webdriver),
    has_webgl: isBrowser ? detectWebGL() : false,
    timezone_offset_min: new Date().getTimezoneOffset(),
    font_count: isBrowser ? detectFontCount() : 0,
    user_agent: nav?.userAgent ?? "",
    device_fp: isBrowser ? getDeviceFingerprint() : "",
  };
}

function defaultPerfNow(): number {
  if (typeof performance !== "undefined" && typeof performance.now === "function") {
    return performance.now();
  }
  return Date.now();
}

function withHash(base: Omit<ClientSignals, "signal_hash">): ClientSignals {
  return {
    ...base,
    signal_hash: computeSignalHash(base),
  };
}

/** Create a lightweight passive behavioral signal tracker for a single view/component lifecycle. */
export function createSignalTracker(opts: SignalTrackerOptions = {}): SignalTracker {
  const now = opts.now ?? Date.now;
  const perfNow = opts.perfNow ?? defaultPerfNow;

  const renderedAt = perfNow();
  let mouseMoves = 0;
  let keyPresses = 0;
  let scrollEvents = 0;
  let lastClickAt: number | null = null;
  const actions: string[] = [];
  let active = false;

  const onMouse = () => {
    mouseMoves = Math.min(MAX_COUNTER, mouseMoves + 1);
  };
  const onKey = (event: Event) => {
    const kb = event as KeyboardEvent;
    if (kb && kb.repeat) return;
    keyPresses = Math.min(MAX_COUNTER, keyPresses + 1);
  };
  const onScroll = () => {
    scrollEvents = Math.min(MAX_COUNTER, scrollEvents + 1);
  };

  const listenerOpts: AddEventListenerOptions = { passive: true };

  function start(): void {
    if (active || typeof window === "undefined") return;
    active = true;
    window.addEventListener("mousemove", onMouse, listenerOpts);
    window.addEventListener("pointerdown", onMouse, listenerOpts);
    window.addEventListener("touchstart", onMouse, listenerOpts);
    window.addEventListener("keydown", onKey, listenerOpts);
    window.addEventListener("scroll", onScroll, listenerOpts);
    window.addEventListener("wheel", onScroll, listenerOpts);
  }

  function stop(): void {
    if (!active || typeof window === "undefined") return;
    active = false;
    window.removeEventListener("mousemove", onMouse, listenerOpts);
    window.removeEventListener("pointerdown", onMouse, listenerOpts);
    window.removeEventListener("touchstart", onMouse, listenerOpts);
    window.removeEventListener("keydown", onKey, listenerOpts);
    window.removeEventListener("scroll", onScroll, listenerOpts);
    window.removeEventListener("wheel", onScroll, listenerOpts);
  }

  function recordAction(action: string): void {
    const trimmed = action.trim();
    if (!trimmed) return;
    if (actions.length >= MAX_ACTIONS) {
      actions.shift();
    }
    actions.push(trimmed);
  }

  function markClick(atPerfMs?: number): void {
    lastClickAt = atPerfMs ?? perfNow();
  }

  function snapshot(snapOpts: SignalSnapshotOptions = {}): ClientSignals {
    let renderToClickMs = 0;
    if (snapOpts.clicked) {
      renderToClickMs = Math.max(1, Math.round(perfNow() - renderedAt));
    } else if (lastClickAt !== null) {
      renderToClickMs = Math.max(1, Math.round(lastClickAt - renderedAt));
    }

    const env = detectEnvironment();
    const base: Omit<ClientSignals, "signal_hash"> = {
      render_to_click_ms: renderToClickMs,
      mouse_moves: mouseMoves,
      key_presses: keyPresses,
      scroll_events: scrollEvents,
      webdriver: env.webdriver,
      has_webgl: env.has_webgl,
      timezone_offset_min: env.timezone_offset_min,
      font_count: env.font_count,
      user_agent: env.user_agent,
      device_fp: env.device_fp,
      collected_at_ms: Math.round(now()),
    };
    if (snapOpts.includeSeatSequence && actions.length > 0) {
      base.seat_sequence_hash = fnv1a64Hex(actions.join(","));
    }
    return withHash(base);
  }

  return { start, stop, recordAction, markClick, snapshot };
}

const memoryPendingJoin = new Map<string, ClientSignals>();

function pendingKey(eventId: string): string {
  return `${JOIN_SIGNALS_PREFIX}${eventId}`;
}

function getSessionStorage(): Storage | null {
  try {
    return typeof window === "undefined" ? null : (window.sessionStorage ?? null);
  } catch {
    return null;
  }
}

/** Stash signals captured when clicking "Join queue" on the event page before jitter delay. */
export function stashPendingJoinSignals(eventId: string, signals: ClientSignals): void {
  if (!eventId) return;
  memoryPendingJoin.set(eventId, signals);
  const ss = getSessionStorage();
  if (!ss) return;
  try {
    ss.setItem(pendingKey(eventId), JSON.stringify(signals));
  } catch {
    // Fallback remains in memoryPendingJoin
  }
}

function isClientSignalsShape(value: unknown): value is ClientSignals {
  if (!value || typeof value !== "object") return false;
  const v = value as Partial<ClientSignals>;
  return (
    typeof v.render_to_click_ms === "number" &&
    typeof v.mouse_moves === "number" &&
    typeof v.key_presses === "number" &&
    typeof v.scroll_events === "number" &&
    typeof v.webdriver === "boolean" &&
    typeof v.has_webgl === "boolean" &&
    typeof v.timezone_offset_min === "number" &&
    typeof v.font_count === "number" &&
    typeof v.user_agent === "string" &&
    typeof v.device_fp === "string" &&
    typeof v.collected_at_ms === "number" &&
    typeof v.signal_hash === "string"
  );
}

/** Consume and delete stashed join signals for an event. Returns null if missing, corrupt, or expired. */
export function consumePendingJoinSignals(
  eventId: string,
  opts: { maxAgeMs?: number; nowMs?: number } = {},
): ClientSignals | null {
  if (!eventId) return null;
  const maxAgeMs = opts.maxAgeMs ?? DEFAULT_PENDING_MAX_AGE_MS;
  const nowMs = opts.nowMs ?? Date.now();
  const key = pendingKey(eventId);
  let parsed: ClientSignals | null = null;

  const ss = getSessionStorage();
  if (ss) {
    try {
      const raw = ss.getItem(key);
      ss.removeItem(key);
      if (raw) {
        const candidate: unknown = JSON.parse(raw);
        if (isClientSignalsShape(candidate)) {
          parsed = candidate;
        }
      }
    } catch {
      parsed = null;
    }
  }

  const mem = memoryPendingJoin.get(eventId) ?? null;
  memoryPendingJoin.delete(eventId);

  const chosen = parsed ?? mem;
  if (!chosen) return null;
  if (!verifySignalHash(chosen)) return null;
  if (nowMs - chosen.collected_at_ms > maxAgeMs) return null;
  return chosen;
}

/** Clear all in-memory stashed join signals (used by unit tests). */
export function clearPendingJoinSignalsMemoryForTests(): void {
  memoryPendingJoin.clear();
}

/** Merge pre-navigation join signals (base) with live waiting-room signals (delta). */
export function mergeSignals(base: ClientSignals, delta: ClientSignals): ClientSignals {
  const merged: Omit<ClientSignals, "signal_hash"> = {
    render_to_click_ms: base.render_to_click_ms > 0 ? base.render_to_click_ms : delta.render_to_click_ms,
    mouse_moves: Math.min(MAX_COUNTER, base.mouse_moves + delta.mouse_moves),
    key_presses: Math.min(MAX_COUNTER, base.key_presses + delta.key_presses),
    scroll_events: Math.min(MAX_COUNTER, base.scroll_events + delta.scroll_events),
    webdriver: base.webdriver || delta.webdriver,
    has_webgl: delta.has_webgl,
    timezone_offset_min: delta.timezone_offset_min,
    font_count: delta.font_count,
    user_agent: delta.user_agent || base.user_agent,
    device_fp: delta.device_fp || base.device_fp,
    collected_at_ms: delta.collected_at_ms,
  };
  const seatHash = delta.seat_sequence_hash ?? base.seat_sequence_hash;
  if (seatHash) {
    merged.seat_sequence_hash = seatHash;
  }
  return withHash(merged);
}
