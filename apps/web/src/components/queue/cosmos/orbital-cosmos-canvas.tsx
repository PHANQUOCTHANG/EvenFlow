"use client";

import { useEffect, useMemo, useRef } from "react";

import {
  clamp,
  generateOrbitalParticles,
  getCosmosConfig,
  lerp,
  lerpRgb,
  projectPoint3D,
  rgbString,
  rotatePoint3D,
  type CosmosVisualState,
  type RgbTuple,
} from "./orbital-math";

export interface OrbitalCosmosCanvasProps {
  visualState: CosmosVisualState;
  progress: number | null;
  onUnavailable?: () => void;
  className?: string;
}

interface RingDefinition {
  radius: number;
  tiltX: number;
  tiltZ: number;
  speedMul: number;
}

const ORBITAL_RINGS: readonly RingDefinition[] = [
  { radius: 2.1, tiltX: 1.08, tiltZ: 0.22, speedMul: 1.15 },
  { radius: 3.25, tiltX: 1.18, tiltZ: -0.26, speedMul: -0.85 },
  { radius: 4.45, tiltX: 1.02, tiltZ: 0.14, speedMul: 0.62 },
];

const RING_SEGMENTS = 72;

/** San khau 3D Vu tru quy dao toi gian bang phep chieu phoi canh thuan HTML5 Canvas (0 dependency). */
export function OrbitalCosmosCanvas({
  visualState,
  progress,
  onUnavailable,
  className,
}: OrbitalCosmosCanvasProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const particles = useMemo(() => generateOrbitalParticles(320), []);
  const targetRef = useRef(getCosmosConfig(visualState, progress));
  const visualStateRef = useRef<CosmosVisualState>(visualState);
  const progressRef = useRef<number | null>(progress);
  const lastPulseStateRef = useRef<CosmosVisualState>(visualState);
  const shockwavesRef = useRef<Array<{ age: number; maxAge: number; rgb: RgbTuple }>>([]);
  const pointerRef = useRef({ targetX: 0, targetY: 0, x: 0, y: 0 });
  const unavailableCalledRef = useRef(false);

  useEffect(() => {
    targetRef.current = getCosmosConfig(visualState, progress);
    visualStateRef.current = visualState;
    progressRef.current = progress;
    if (visualState !== lastPulseStateRef.current) {
      if (visualState === "SHUFFLING") {
        shockwavesRef.current.push({ age: 0, maxAge: 1.4, rgb: [240, 179, 85] });
      } else if (visualState === "ADMITTED") {
        shockwavesRef.current.push({ age: 0, maxAge: 1.8, rgb: [69, 199, 138] });
      }
      lastPulseStateRef.current = visualState;
    }
  }, [visualState, progress]);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;

    let ctx: CanvasRenderingContext2D | null = null;
    try {
      ctx = canvas.getContext("2d");
    } catch {
      ctx = null;
    }

    if (!ctx) {
      if (!unavailableCalledRef.current) {
        unavailableCalledRef.current = true;
        onUnavailable?.();
      }
      return;
    }

    let width = canvas.clientWidth || 720;
    let height = canvas.clientHeight || 280;
    let dpr = Math.min(window.devicePixelRatio || 1, 1.75);

    const resize = () => {
      if (!canvas || !ctx) return;
      const rect = canvas.getBoundingClientRect();
      width = rect.width > 0 ? rect.width : 720;
      height = rect.height > 0 ? rect.height : 280;
      dpr = Math.min(window.devicePixelRatio || 1, 1.75);
      canvas.width = Math.max(1, Math.floor(width * dpr));
      canvas.height = Math.max(1, Math.floor(height * dpr));
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    };

    resize();

    let observer: ResizeObserver | null = null;
    if (typeof ResizeObserver !== "undefined") {
      observer = new ResizeObserver(resize);
      observer.observe(canvas);
    } else {
      window.addEventListener("resize", resize);
    }

    // Trang thai noi suy muot giua cac frame
    const initial = targetRef.current;
    let curPrimary: [number, number, number] = [...initial.primaryRgb];
    let curSecondary: [number, number, number] = [...initial.secondaryRgb];
    let curCore: [number, number, number] = [...initial.coreRgb];
    let curSpeed = initial.orbitSpeed;
    let curCameraZ = initial.cameraZ;
    let curPortalScale = initial.portalScale;
    let curRingSpread = initial.ringSpread;
    let curBeaconRadius = 4.35;
    let shufflePulseTimer = 0;
    let phase = 0;
    let lastTime = performance.now();
    let rafId = 0;
    let hidden = typeof document !== "undefined" ? document.hidden : false;

    const drawFrame = (now: number) => {
      if (!ctx) return;
      const dt = clamp((now - lastTime) / 1000, 0, 0.05);
      lastTime = now;

      const target = targetRef.current;
      const stateNow = visualStateRef.current;
      const smooth = 1 - Math.exp(-dt * 3.6);

      curPrimary = lerpRgb(curPrimary, target.primaryRgb, smooth);
      curSecondary = lerpRgb(curSecondary, target.secondaryRgb, smooth);
      curCore = lerpRgb(curCore, target.coreRgb, smooth);
      curSpeed = lerp(curSpeed, target.orbitSpeed, smooth);
      curCameraZ = lerp(curCameraZ, target.cameraZ, smooth);
      curPortalScale = lerp(curPortalScale, target.portalScale, smooth);
      curRingSpread = lerp(curRingSpread, target.ringSpread, smooth);

      pointerRef.current.x = lerp(pointerRef.current.x, pointerRef.current.targetX, smooth);
      pointerRef.current.y = lerp(pointerRef.current.y, pointerRef.current.targetY, smooth);

      phase += dt * curSpeed;
      const pulse = 1 + Math.sin(now * 0.0022) * (stateNow === "SHUFFLING" ? 0.14 : 0.06);
      const fov = Math.min(width, height) * 1.45;
      const cx = width / 2;
      const cy = height / 2;

      // 1. Nen vu tru sau + hao quang tam
      ctx.clearRect(0, 0, width, height);
      const bgGrad = ctx.createRadialGradient(cx, cy, 8, cx, cy, Math.max(width, height) * 0.72);
      bgGrad.addColorStop(0, rgbString(curCore, stateNow === "ADMITTED" ? 0.24 : 0.13));
      bgGrad.addColorStop(0.42, rgbString(curPrimary, 0.08));
      bgGrad.addColorStop(1, "rgba(7, 12, 24, 0.98)");
      ctx.fillStyle = bgGrad;
      ctx.fillRect(0, 0, width, height);

      // 2. Tia sang nhe khi ADMITTED (mo cong)
      if (stateNow === "ADMITTED") {
        ctx.save();
        ctx.translate(cx, cy);
        for (let ray = 0; ray < 6; ray++) {
          const angle = phase * 0.35 + (ray * Math.PI) / 3;
          const x2 = Math.cos(angle) * Math.max(width, height) * 0.48;
          const y2 = Math.sin(angle) * Math.max(width, height) * 0.48;
          const rayGrad = ctx.createLinearGradient(0, 0, x2, y2);
          rayGrad.addColorStop(0, rgbString(curCore, 0.18));
          rayGrad.addColorStop(1, rgbString(curCore, 0));
          ctx.strokeStyle = rayGrad;
          ctx.lineWidth = 18;
          ctx.beginPath();
          ctx.moveTo(0, 0);
          ctx.lineTo(x2, y2);
          ctx.stroke();
        }
        ctx.restore();
      }

      const pitchOffset = pointerRef.current.y * 0.16;
      const yawOffset = pointerRef.current.x * 0.2;

      // 3. 3 vong quy dao 3D dong tam toi gian
      ORBITAL_RINGS.forEach((ring, idx) => {
        if (!ctx) return;
        const r = ring.radius * curRingSpread;
        const ringSpin = phase * ring.speedMul;
        const tiltX = ring.tiltX + pitchOffset + (stateNow === "SHUFFLING" ? Math.sin(phase) * 0.16 : 0);
        const tiltZ = ring.tiltZ + yawOffset;

        ctx.beginPath();
        for (let s = 0; s <= RING_SEGMENTS; s++) {
          const theta = (s / RING_SEGMENTS) * Math.PI * 2 + ringSpin;
          const localX = Math.cos(theta) * r;
          const localZ = Math.sin(theta) * r;
          const rot = rotatePoint3D(localX, 0, localZ, tiltX, yawOffset * 0.6, tiltZ);
          const proj = projectPoint3D(rot.x, rot.y, rot.z, width, height, curCameraZ, fov);
          if (s === 0) ctx.moveTo(proj.x, proj.y);
          else ctx.lineTo(proj.x, proj.y);
        }

        const ringColor = idx === 1 ? curSecondary : curPrimary;
        ctx.strokeStyle = rgbString(ringColor, stateNow === "SOLD_OUT" ? 0.16 : 0.36 - idx * 0.06);
        ctx.lineWidth = idx === 0 ? 1.5 : 1.1;
        ctx.stroke();
      });

      // 4. Tam quy dao (Event-Horizon Portal Core)
      const coreRadius = 24 * curPortalScale * pulse;
      const haloGrad = ctx.createRadialGradient(cx, cy, coreRadius * 0.15, cx, cy, coreRadius * 3.1);
      haloGrad.addColorStop(0, rgbString(curCore, 0.92));
      haloGrad.addColorStop(0.28, rgbString(curPrimary, 0.42));
      haloGrad.addColorStop(0.65, rgbString(curSecondary, 0.12));
      haloGrad.addColorStop(1, rgbString(curPrimary, 0));

      ctx.fillStyle = haloGrad;
      ctx.beginPath();
      ctx.arc(cx, cy, coreRadius * 3.1, 0, Math.PI * 2);
      ctx.fill();

      // Vong vien sac net quanh tam
      ctx.strokeStyle = rgbString(curCore, 0.72);
      ctx.lineWidth = 1.4;
      ctx.beginPath();
      ctx.arc(cx, cy, coreRadius * 0.72, 0, Math.PI * 2);
      ctx.stroke();

      // 5. Cac hat quy dao 3D (chi ve nhung hat nam truoc mat camera)
      const projectedParticles: Array<{
        x: number;
        y: number;
        z: number;
        radiusPx: number;
        alpha: number;
        isStarfield: boolean;
        ringIndex: 0 | 1 | 2;
      }> = [];

      for (const p of particles) {
        const ring = ORBITAL_RINGS[p.ringIndex];
        const angle = p.angle + phase * p.speedFactor * (p.isStarfield ? 0.25 : ring.speedMul);
        const radialScale = p.isStarfield ? 1 : curRingSpread;
        const r = p.radius * radialScale;
        const lx = Math.cos(angle) * r;
        const lz = Math.sin(angle) * r;
        const ly = p.yOffset;

        const rot = p.isStarfield
          ? rotatePoint3D(lx, ly, lz, 0.25 + pitchOffset * 0.4, phase * 0.04 + yawOffset, 0)
          : rotatePoint3D(lx, ly, lz, ring.tiltX + pitchOffset, yawOffset * 0.6, ring.tiltZ + yawOffset);

        const proj = projectPoint3D(rot.x, rot.y, rot.z, width, height, curCameraZ, fov);
        if (!proj.visible) continue;

        projectedParticles.push({
          x: proj.x,
          y: proj.y,
          z: proj.z,
          radiusPx: Math.max(0.7, p.size * proj.scale),
          alpha: proj.alpha * p.brightness,
          isStarfield: p.isStarfield,
          ringIndex: p.ringIndex,
        });
      }

      projectedParticles.sort((a, b) => a.z - b.z);

      for (const pt of projectedParticles) {
        const color = pt.isStarfield
          ? curSecondary
          : pt.ringIndex === 0
            ? curCore
            : pt.ringIndex === 1
              ? curPrimary
              : curSecondary;
        ctx.fillStyle = rgbString(color, pt.alpha);
        ctx.beginPath();
        ctx.arc(pt.x, pt.y, pt.radiusPx, 0, Math.PI * 2);
        ctx.fill();
      }

      // 6. Song xung kich 3D khi SHUFFLING hoac ADMITTED
      if (stateNow === "SHUFFLING") {
        shufflePulseTimer += dt;
        if (shufflePulseTimer >= 1.7 && shockwavesRef.current.length < 3) {
          shufflePulseTimer = 0;
          shockwavesRef.current.push({ age: 0, maxAge: 1.45, rgb: [240, 179, 85] });
        }
      } else {
        shufflePulseTimer = 0;
      }

      for (let i = shockwavesRef.current.length - 1; i >= 0; i--) {
        const wave = shockwavesRef.current[i];
        wave.age += dt;
        if (wave.age >= wave.maxAge) {
          shockwavesRef.current.splice(i, 1);
          continue;
        }
        const t = wave.age / wave.maxAge;
        const ease = 1 - Math.pow(1 - t, 3);
        const waveR = 0.65 + ease * 4.8;
        const waveAlpha = (1 - t) * 0.72;

        ctx.beginPath();
        for (let s = 0; s <= 48; s++) {
          const theta = (s / 48) * Math.PI * 2;
          const rot = rotatePoint3D(
            Math.cos(theta) * waveR,
            0,
            Math.sin(theta) * waveR,
            1.08 + pitchOffset,
            yawOffset * 0.6,
            0.18 + yawOffset,
          );
          const proj = projectPoint3D(rot.x, rot.y, rot.z, width, height, curCameraZ, fov);
          if (s === 0) ctx.moveTo(proj.x, proj.y);
          else ctx.lineTo(proj.x, proj.y);
        }
        ctx.strokeStyle = rgbString(wave.rgb, waveAlpha);
        ctx.lineWidth = 2 * (1 - t * 0.5);
        ctx.stroke();
      }

      // 7. Hat dinh vi nguoi dung tien dan vao loi khi dang xep hang that
      const qProgress = progressRef.current;
      if ((stateNow === "QUEUED" || stateNow === "QUEUED_SSE") && qProgress !== null) {
        const targetBeaconR = lerp(4.35, 1.45, clamp(qProgress, 0, 1));
        curBeaconRadius = lerp(curBeaconRadius, targetBeaconR, smooth);
        const baseAngle = phase * 1.15;

        for (let step = 4; step >= 0; step--) {
          const a = baseAngle - step * 0.12;
          const rot = rotatePoint3D(
            Math.cos(a) * curBeaconRadius,
            0,
            Math.sin(a) * curBeaconRadius,
            1.08 + pitchOffset,
            yawOffset * 0.6,
            0.22 + yawOffset,
          );
          const proj = projectPoint3D(rot.x, rot.y, rot.z, width, height, curCameraZ, fov);
          if (!proj.visible) continue;

          if (step === 0) {
            const beaconGlow = ctx.createRadialGradient(proj.x, proj.y, 1, proj.x, proj.y, 15);
            beaconGlow.addColorStop(0, "rgba(69, 199, 138, 0.95)");
            beaconGlow.addColorStop(0.5, "rgba(139, 135, 245, 0.35)");
            beaconGlow.addColorStop(1, "rgba(69, 199, 138, 0)");
            ctx.fillStyle = beaconGlow;
            ctx.beginPath();
            ctx.arc(proj.x, proj.y, 15, 0, Math.PI * 2);
            ctx.fill();

            ctx.fillStyle = "rgba(241, 245, 249, 0.98)";
            ctx.beginPath();
            ctx.arc(proj.x, proj.y, 3.6, 0, Math.PI * 2);
            ctx.fill();
          } else {
            ctx.fillStyle = rgbString([69, 199, 138], 0.55 - step * 0.11);
            ctx.beginPath();
            ctx.arc(proj.x, proj.y, Math.max(1.1, 3.2 - step * 0.5), 0, Math.PI * 2);
            ctx.fill();
          }
        }
      }

      if (!hidden) {
        rafId = requestAnimationFrame(drawFrame);
      }
    };

    const onVisibilityChange = () => {
      hidden = document.hidden;
      if (hidden) {
        if (rafId) {
          cancelAnimationFrame(rafId);
          rafId = 0;
        }
      } else {
        lastTime = performance.now();
        rafId = requestAnimationFrame(drawFrame);
      }
    };

    document.addEventListener("visibilitychange", onVisibilityChange);
    if (!hidden) {
      rafId = requestAnimationFrame(drawFrame);
    }

    return () => {
      if (rafId) cancelAnimationFrame(rafId);
      document.removeEventListener("visibilitychange", onVisibilityChange);
      if (observer) observer.disconnect();
      else window.removeEventListener("resize", resize);
    };
  }, [onUnavailable, particles]);

  return (
    <canvas
      ref={canvasRef}
      aria-hidden="true"
      onPointerMove={(event) => {
        const rect = event.currentTarget.getBoundingClientRect();
        if (rect.width <= 0 || rect.height <= 0) return;
        pointerRef.current.targetX = ((event.clientX - rect.left) / rect.width - 0.5) * 2;
        pointerRef.current.targetY = ((event.clientY - rect.top) / rect.height - 0.5) * 2;
      }}
      onPointerLeave={() => {
        pointerRef.current.targetX = 0;
        pointerRef.current.targetY = 0;
      }}
      className={className ?? "block h-full w-full"}
    />
  );
}
