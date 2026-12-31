import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { getDeviceFingerprint } from "@/lib/device";
import {
  clearPendingJoinSignalsMemoryForTests,
  computeSignalHash,
  consumePendingJoinSignals,
  createSignalTracker,
  detectEnvironment,
  fnv1a64Hex,
  JOIN_SIGNALS_PREFIX,
  mergeSignals,
  resetEnvironmentProbeCacheForTests,
  stashPendingJoinSignals,
  verifySignalHash,
  type ClientSignals,
} from "./fingerprint";

describe("fingerprint signal collector (EV-173 / EVF-100)", () => {
  beforeEach(() => {
    window.localStorage.clear();
    window.sessionStorage.clear();
    clearPendingJoinSignalsMemoryForTests();
    resetEnvironmentProbeCacheForTests();
    vi.restoreAllMocks();
  });

  afterEach(() => {
    clearPendingJoinSignalsMemoryForTests();
    resetEnvironmentProbeCacheForTests();
    vi.restoreAllMocks();
  });

  it("fnv1a64Hex returns deterministic 16-char lowercase hex", () => {
    const a = fnv1a64Hex("tier-ga:1,tier-vip:2");
    const b = fnv1a64Hex("tier-ga:1,tier-vip:2");
    const c = fnv1a64Hex("tier-ga:2,tier-vip:1");
    expect(a).toMatch(/^[0-9a-f]{16}$/);
    expect(a).toBe(b);
    expect(a).not.toBe(c);
  });

  it("tracks mouse, keyboard (ignoring repeat), scroll/wheel with passive listeners and cleans up on stop", () => {
    const addSpy = vi.spyOn(window, "addEventListener");
    const removeSpy = vi.spyOn(window, "removeEventListener");

    let perf = 100;
    const tracker = createSignalTracker({ now: () => 1_700_000_000_000, perfNow: () => perf });
    tracker.start();
    // Calling start twice is idempotent
    tracker.start();

    expect(addSpy).toHaveBeenCalledTimes(6);
    for (const call of addSpy.mock.calls) {
      expect(call[2]).toEqual({ passive: true });
    }

    window.dispatchEvent(new Event("mousemove"));
    window.dispatchEvent(new Event("pointerdown"));
    window.dispatchEvent(new Event("touchstart"));
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "a", repeat: false }));
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "a", repeat: true }));
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", repeat: false }));
    window.dispatchEvent(new Event("scroll"));
    window.dispatchEvent(new Event("wheel"));

    perf = 420;
    const snap = tracker.snapshot();
    expect(snap.mouse_moves).toBe(3);
    expect(snap.key_presses).toBe(2);
    expect(snap.scroll_events).toBe(2);
    expect(snap.render_to_click_ms).toBe(0);
    expect(snap.collected_at_ms).toBe(1_700_000_000_000);
    expect(snap.device_fp).toBe(getDeviceFingerprint());
    expect(verifySignalHash(snap)).toBe(true);

    tracker.stop();
    tracker.stop();
    expect(removeSpy).toHaveBeenCalledTimes(6);

    // Events after stop must not be counted
    window.dispatchEvent(new Event("mousemove"));
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "b" }));
    window.dispatchEvent(new Event("scroll"));
    const afterStop = tracker.snapshot();
    expect(afterStop.mouse_moves).toBe(3);
    expect(afterStop.key_presses).toBe(2);
    expect(afterStop.scroll_events).toBe(2);
  });

  it("caps behavioral counters at 10_000", () => {
    const tracker = createSignalTracker({ now: () => 1_700_000_000_000, perfNow: () => 10 });
    tracker.start();
    const move = new Event("mousemove");
    for (let i = 0; i < 10_050; i++) {
      window.dispatchEvent(move);
    }
    const snap = tracker.snapshot();
    tracker.stop();
    expect(snap.mouse_moves).toBe(10_000);
  });

  it("computes render_to_click_ms accurately and clamps clicked value to >= 1", () => {
    let perf = 500;
    const tracker = createSignalTracker({ now: () => 1_700_000_000_000, perfNow: () => perf });
    expect(tracker.snapshot().render_to_click_ms).toBe(0);

    // Even if elapsed is 0ms, clicked snapshot yields >= 1
    expect(tracker.snapshot({ clicked: true }).render_to_click_ms).toBe(1);

    perf = 775;
    expect(tracker.snapshot({ clicked: true }).render_to_click_ms).toBe(275);

    // markClick preserves click time for subsequent non-clicked snapshots
    tracker.markClick(620);
    perf = 999;
    expect(tracker.snapshot().render_to_click_ms).toBe(120);
  });

  it("collects webdriver, WebGL, font_count, timezone, UA, and device_fp and caches probes", () => {
    const origWebdriver = Object.getOwnPropertyDescriptor(window.navigator, "webdriver");
    const origUA = Object.getOwnPropertyDescriptor(window.navigator, "userAgent");
    const origWebGL = (window as unknown as { WebGLRenderingContext?: unknown }).WebGLRenderingContext;
    const origCtx2D = (window as unknown as { CanvasRenderingContext2D?: unknown }).CanvasRenderingContext2D;

    Object.defineProperty(window.navigator, "webdriver", { value: true, configurable: true });
    Object.defineProperty(window.navigator, "userAgent", { value: "TestAgent/1.0", configurable: true });
    (window as unknown as { WebGLRenderingContext?: unknown }).WebGLRenderingContext = function WebGL() {};
    (window as unknown as { CanvasRenderingContext2D?: unknown }).CanvasRenderingContext2D = function Ctx2D() {};

    const getContextSpy = vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockImplementation(((type: string) => {
      if (type === "webgl2" || type === "webgl") return { mock: true };
      if (type === "2d") {
        let currentFont = "";
        return {
          set font(v: string) {
            currentFont = v;
          },
          get font() {
            return currentFont;
          },
          measureText: () => {
            if (currentFont.includes("Arial") || currentFont.includes("Roboto")) {
              return { width: 120 };
            }
            return { width: 100 };
          },
        };
      }
      return null;
    }) as unknown as typeof HTMLCanvasElement.prototype.getContext);

    try {
      const env1 = detectEnvironment();
      expect(env1.webdriver).toBe(true);
      expect(env1.has_webgl).toBe(true);
      expect(env1.font_count).toBe(2);
      expect(env1.timezone_offset_min).toBe(new Date().getTimezoneOffset());
      expect(env1.user_agent).toBe("TestAgent/1.0");
      expect(env1.device_fp).toBe(getDeviceFingerprint());

      const callsAfterFirst = getContextSpy.mock.calls.length;
      const env2 = detectEnvironment();
      expect(env2.has_webgl).toBe(true);
      expect(env2.font_count).toBe(2);
      // Both WebGL and font probes are cached
      expect(getContextSpy.mock.calls.length).toBe(callsAfterFirst);
    } finally {
      if (origWebdriver) Object.defineProperty(window.navigator, "webdriver", origWebdriver);
      else delete (window.navigator as unknown as { webdriver?: unknown }).webdriver;
      if (origUA) Object.defineProperty(window.navigator, "userAgent", origUA);
      (window as unknown as { WebGLRenderingContext?: unknown }).WebGLRenderingContext = origWebGL;
      (window as unknown as { CanvasRenderingContext2D?: unknown }).CanvasRenderingContext2D = origCtx2D;
    }
  });

  it("returns has_webgl=false and font_count=0 safely when canvas APIs are missing", () => {
    const origWebGL = (window as unknown as { WebGLRenderingContext?: unknown }).WebGLRenderingContext;
    const origWebGL2 = (window as unknown as { WebGL2RenderingContext?: unknown }).WebGL2RenderingContext;
    const origCtx2D = (window as unknown as { CanvasRenderingContext2D?: unknown }).CanvasRenderingContext2D;
    delete (window as unknown as { WebGLRenderingContext?: unknown }).WebGLRenderingContext;
    delete (window as unknown as { WebGL2RenderingContext?: unknown }).WebGL2RenderingContext;
    delete (window as unknown as { CanvasRenderingContext2D?: unknown }).CanvasRenderingContext2D;
    try {
      const env = detectEnvironment();
      expect(env.has_webgl).toBe(false);
      expect(env.font_count).toBe(0);
    } finally {
      (window as unknown as { WebGLRenderingContext?: unknown }).WebGLRenderingContext = origWebGL;
      (window as unknown as { WebGL2RenderingContext?: unknown }).WebGL2RenderingContext = origWebGL2;
      (window as unknown as { CanvasRenderingContext2D?: unknown }).CanvasRenderingContext2D = origCtx2D;
    }
  });

  it("computes seat_sequence_hash deterministically and bounds action history to last 32 entries", () => {
    const tracker = createSignalTracker({ now: () => 1_700_000_000_000, perfNow: () => 10 });
    expect(tracker.snapshot({ includeSeatSequence: true }).seat_sequence_hash).toBeUndefined();

    tracker.recordAction("   ");
    expect(tracker.snapshot({ includeSeatSequence: true }).seat_sequence_hash).toBeUndefined();

    for (let i = 1; i <= 35; i++) {
      tracker.recordAction(`tier-${i}:1`);
    }
    const snap = tracker.snapshot({ includeSeatSequence: true });
    const expected = Array.from({ length: 32 }, (_, idx) => `tier-${idx + 4}:1`).join(",");
    expect(snap.seat_sequence_hash).toBe(fnv1a64Hex(expected));
    expect(verifySignalHash(snap)).toBe(true);
  });

  it("detects tampering via verifySignalHash", () => {
    const tracker = createSignalTracker({ now: () => 1_700_000_000_000, perfNow: () => 10 });
    const snap = tracker.snapshot({ clicked: true });
    expect(verifySignalHash(snap)).toBe(true);
    expect(verifySignalHash({ ...snap, mouse_moves: snap.mouse_moves + 1 })).toBe(false);
    expect(verifySignalHash({ ...snap, signal_hash: "short" })).toBe(false);
    expect(computeSignalHash(snap)).toBe(snap.signal_hash);
  });

  it("stashes and consumes pending join signals once, rejects expired or tampered payloads, and falls back to memory", () => {
    const tracker = createSignalTracker({ now: () => 1_000_000, perfNow: () => 10 });
    const snap = tracker.snapshot({ clicked: true });

    stashPendingJoinSignals("evt-1", snap);
    expect(window.sessionStorage.getItem(`${JOIN_SIGNALS_PREFIX}evt-1`)).not.toBeNull();
    expect(consumePendingJoinSignals("evt-1", { nowMs: 1_010_000 })).toEqual(snap);
    // Second consume returns null
    expect(consumePendingJoinSignals("evt-1", { nowMs: 1_010_000 })).toBeNull();

    // Expired (> 60s)
    stashPendingJoinSignals("evt-exp", snap);
    expect(consumePendingJoinSignals("evt-exp", { nowMs: 1_061_000 })).toBeNull();

    // Tampered payload in sessionStorage rejected
    const tampered: ClientSignals = { ...snap, webdriver: !snap.webdriver };
    window.sessionStorage.setItem(`${JOIN_SIGNALS_PREFIX}evt-bad`, JSON.stringify(tampered));
    expect(consumePendingJoinSignals("evt-bad", { nowMs: 1_001_000 })).toBeNull();

    // Fallback to memory when sessionStorage throws
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("quota");
    });
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    stashPendingJoinSignals("evt-mem", snap);
    expect(consumePendingJoinSignals("evt-mem", { nowMs: 1_005_000 })).toEqual(snap);
  });

  it("merges pre-navigation and live signals and recomputes a valid signal_hash", () => {
    const base: ClientSignals = {
      render_to_click_ms: 450,
      mouse_moves: 12,
      key_presses: 1,
      scroll_events: 3,
      webdriver: false,
      has_webgl: true,
      timezone_offset_min: -420,
      font_count: 8,
      user_agent: "UA/1",
      device_fp: "dev-1",
      collected_at_ms: 1000,
      signal_hash: "",
    };
    base.signal_hash = computeSignalHash(base);

    const delta: ClientSignals = {
      ...base,
      render_to_click_ms: 0,
      mouse_moves: 4,
      key_presses: 2,
      scroll_events: 1,
      webdriver: true,
      collected_at_ms: 3500,
      signal_hash: "",
    };
    delta.signal_hash = computeSignalHash(delta);

    const merged = mergeSignals(base, delta);
    expect(merged.render_to_click_ms).toBe(450);
    expect(merged.mouse_moves).toBe(16);
    expect(merged.key_presses).toBe(3);
    expect(merged.scroll_events).toBe(4);
    expect(merged.webdriver).toBe(true);
    expect(merged.collected_at_ms).toBe(3500);
    expect(verifySignalHash(merged)).toBe(true);
  });

  it("snapshot executes in under 10 ms", () => {
    const tracker = createSignalTracker();
    tracker.start();
    const t0 = performance.now();
    const snap = tracker.snapshot({ clicked: true, includeSeatSequence: true });
    const elapsed = performance.now() - t0;
    tracker.stop();

    expect(verifySignalHash(snap)).toBe(true);
    expect(elapsed).toBeLessThan(10);
  });
});
