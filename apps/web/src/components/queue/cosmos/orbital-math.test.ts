import { describe, expect, it } from "vitest";

import {
  computeProgressRatio,
  generateOrbitalParticles,
  getCosmosConfig,
  lerp,
  lerpRgb,
  projectPoint3D,
  resolveCosmosState,
  rgbString,
  rotatePoint3D,
} from "./orbital-math";

describe("orbital-math", () => {
  it("resolveCosmosState chuyen dung moi trang thai nghiep vu", () => {
    expect(resolveCosmosState("LOBBY")).toBe("LOBBY");
    expect(resolveCosmosState("LOBBY", { isShuffling: true })).toBe("SHUFFLING");
    expect(resolveCosmosState("QUEUED", { transport: "polling" })).toBe("QUEUED");
    expect(resolveCosmosState("QUEUED", { transport: "sse" })).toBe("QUEUED_SSE");
    expect(resolveCosmosState("QUEUED", { isShuffling: true })).toBe("SHUFFLING");
    expect(resolveCosmosState("QUEUED", { connection: "reconnecting" })).toBe("RECONNECTING");
    expect(resolveCosmosState("RECONNECTING")).toBe("RECONNECTING");
    expect(resolveCosmosState("ADMITTED", { connection: "reconnecting" })).toBe("ADMITTED");
    expect(resolveCosmosState("SOLD_OUT")).toBe("SOLD_OUT");
    expect(resolveCosmosState("EXPIRED")).toBe("EXPIRED");
    expect(resolveCosmosState("DROPPED")).toBe("EXPIRED");
  });

  it("computeProgressRatio khong bao gio tao tien trinh gia khi thieu du lieu", () => {
    expect(computeProgressRatio(50, null)).toBeNull();
    expect(computeProgressRatio(null, 100)).toBeNull();
    expect(computeProgressRatio(50, 0)).toBeNull();
    expect(computeProgressRatio(-1, 100)).toBeNull();

    expect(computeProgressRatio(100, 100)).toBe(0);
    expect(computeProgressRatio(50, 100)).toBe(0.5);
    expect(computeProgressRatio(0, 100)).toBe(1);
    expect(computeProgressRatio(150, 100)).toBe(0);
  });

  it("getCosmosConfig tien camera lai gan hon khi tien trinh tang", () => {
    const start = getCosmosConfig("QUEUED", 0);
    const end = getCosmosConfig("QUEUED", 1);
    const unknown = getCosmosConfig("QUEUED", null);

    expect(end.cameraZ).toBeLessThan(start.cameraZ);
    expect(end.portalScale).toBeGreaterThan(start.portalScale);
    expect(unknown.cameraZ).toBe(8.6);
    expect(getCosmosConfig("ADMITTED", 1).portalScale).toBeGreaterThan(1.5);
  });

  it("generateOrbitalParticles cho ket qua tat dinh va chia 3 quy dao dong tam", () => {
    const p1 = generateOrbitalParticles(60, 42);
    const p2 = generateOrbitalParticles(60, 42);

    expect(p1).toEqual(p2);
    expect(p1).toHaveLength(60);
    expect(p1.some((p) => !p.isStarfield && p.ringIndex === 0)).toBe(true);
    expect(p1.some((p) => !p.isStarfield && p.ringIndex === 2)).toBe(true);
    expect(p1.some((p) => p.isStarfield)).toBe(true);
  });

  it("rotatePoint3D va projectPoint3D tinh dung toa do phoi canh", () => {
    const rotated = rotatePoint3D(1, 0, 0, 0, Math.PI / 2, 0);
    expect(rotated.x).toBeCloseTo(0, 5);
    expect(rotated.z).toBeCloseTo(-1, 5);

    const front = projectPoint3D(0, 0, 0, 800, 400, 10);
    expect(front.visible).toBe(true);
    expect(front.x).toBeCloseTo(400, 2);
    expect(front.y).toBeCloseTo(200, 2);

    const behind = projectPoint3D(0, 0, 12, 800, 400, 10);
    expect(behind.visible).toBe(false);
  });

  it("lerp, lerpRgb va rgbString noi suy chuan", () => {
    expect(lerp(10, 20, 0.5)).toBe(15);
    expect(lerpRgb([0, 100, 200], [100, 200, 0], 0.5)).toEqual([50, 150, 100]);
    expect(rgbString([91, 85, 231], 0.5)).toBe("rgba(91, 85, 231, 0.5)");
  });
});
