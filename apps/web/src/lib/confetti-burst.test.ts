import { afterEach, describe, expect, it, vi } from "vitest";

import { launchAdmitConfetti } from "./confetti-burst";

describe("confetti-burst", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("khong crash trong jsdom khi khong co 2d canvas context", () => {
    const stop = launchAdmitConfetti();
    expect(typeof stop).toBe("function");
    expect(() => stop()).not.toThrow();
  });

  it("tao canvas va don dep sach khi co 2d context", () => {
    const fakeCtx = {
      scale: vi.fn(),
      clearRect: vi.fn(),
      save: vi.fn(),
      restore: vi.fn(),
      translate: vi.fn(),
      rotate: vi.fn(),
      fillRect: vi.fn(),
      globalAlpha: 1,
      fillStyle: "",
    } as unknown as CanvasRenderingContext2D;

    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(fakeCtx);
    vi.spyOn(window, "requestAnimationFrame").mockReturnValue(1);
    vi.spyOn(window, "cancelAnimationFrame").mockImplementation(() => {});

    const stop = launchAdmitConfetti();
    expect(document.querySelectorAll("canvas")).toHaveLength(1);

    stop();
    expect(document.querySelectorAll("canvas")).toHaveLength(0);
  });
});
