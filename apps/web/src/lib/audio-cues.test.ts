import { afterEach, describe, expect, it, vi } from "vitest";

import { playAdmittedCue, playRankMilestoneCue, playShuffleCue } from "./audio-cues";

describe("audio-cues", () => {
  const originalAudioContext = (window as unknown as { AudioContext?: unknown }).AudioContext;

  afterEach(() => {
    (window as unknown as { AudioContext?: unknown }).AudioContext = originalAudioContext;
    vi.restoreAllMocks();
  });

  it("khong bao loi khi AudioContext khong ton tai (jsdom/SSR)", () => {
    delete (window as unknown as { AudioContext?: unknown }).AudioContext;
    expect(() => playShuffleCue()).not.toThrow();
    expect(() => playAdmittedCue()).not.toThrow();
    expect(() => playRankMilestoneCue()).not.toThrow();
  });

  it("tao oscillator va phat not khi trinh duyet co AudioContext", () => {
    const start = vi.fn();
    const stop = vi.fn();
    const connect = vi.fn();
    const setValueAtTime = vi.fn();
    const exponentialRampToValueAtTime = vi.fn();
    const close = vi.fn().mockResolvedValue(undefined);

    const MockAudioContext = vi.fn(() => ({
      currentTime: 0,
      destination: {},
      createOscillator: () => ({
        type: "sine",
        frequency: { setValueAtTime },
        connect,
        start,
        stop,
      }),
      createGain: () => ({
        gain: { setValueAtTime, exponentialRampToValueAtTime },
        connect,
      }),
      close,
    }));

    (window as unknown as { AudioContext?: unknown }).AudioContext = MockAudioContext;

    playAdmittedCue();

    expect(MockAudioContext).toHaveBeenCalledTimes(1);
    expect(start).toHaveBeenCalledTimes(4);
    expect(stop).toHaveBeenCalledTimes(4);
  });
});
