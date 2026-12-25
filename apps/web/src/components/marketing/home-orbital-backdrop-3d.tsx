"use client";

import { useEffect, useMemo, useRef, useState } from "react";

import { useVisualPreferences } from "@/components/motion/visual-preferences-provider";
import {
  generateOrbitalParticles,
  lerp,
  projectPoint3D,
  rgbString,
  rotatePoint3D,
} from "@/components/queue/cosmos/orbital-math";

const HERO_RINGS = [
  { radius: 2.3, tiltX: 1.08, tiltZ: 0.24, speedMul: 0.72 },
  { radius: 3.6, tiltX: 1.18, tiltZ: -0.22, speedMul: -0.52 },
  { radius: 4.95, tiltX: 1.0, tiltZ: 0.14, speedMul: 0.36 },
] as const;

const RING_SEGMENTS = 64;

function StaticOrbitalSvg() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 900 420"
      preserveAspectRatio="xMidYMid slice"
      className="pointer-events-none absolute inset-0 h-full w-full opacity-35"
    >
      <g fill="none" stroke="rgba(165, 180, 252, 0.25)" strokeWidth="1">
        <ellipse cx="640" cy="210" rx="340" ry="130" transform="rotate(-14 640 210)" />
        <ellipse cx="640" cy="210" rx="230" ry="86" transform="rotate(11 640 210)" />
        <ellipse cx="640" cy="210" rx="125" ry="48" transform="rotate(-6 640 210)" />
      </g>
      <circle cx="640" cy="210" r="9" fill="rgba(139, 135, 245, 0.9)" />
      <circle cx="385" cy="145" r="3" fill="rgba(69, 199, 138, 0.85)" />
      <circle cx="790" cy="285" r="2.5" fill="rgba(240, 179, 85, 0.8)" />
    </svg>
  );
}

/** Nen Canvas 3D Vu tru quy dao cho Hero trang chu; tu dong dung animation khi an hoac che do 2D. */
export function HomeOrbitalBackdrop3D() {
  const { effectiveVisualMode } = useVisualPreferences();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const particles = useMemo(() => generateOrbitalParticles(180, 20261217), []);
  const pointerRef = useRef({ targetX: 0, targetY: 0, x: 0, y: 0 });
  const [canvasSupported, setCanvasSupported] = useState(true);

  const showCanvas = effectiveVisualMode === "3d" && canvasSupported;

  useEffect(() => {
    if (!showCanvas) return;
    const canvas = canvasRef.current;
    const container = containerRef.current;
    if (!canvas || !container) return;

    let ctx: CanvasRenderingContext2D | null = null;
    try {
      ctx = canvas.getContext("2d");
    } catch {
      ctx = null;
    }

    if (!ctx) {
      setCanvasSupported(false);
      return;
    }

    let width = container.clientWidth || 960;
    let height = container.clientHeight || 420;
    let dpr = Math.min(window.devicePixelRatio || 1, 1.5);

    const resize = () => {
      if (!canvas || !ctx || !container) return;
      const rect = container.getBoundingClientRect();
      width = rect.width > 0 ? rect.width : 960;
      height = rect.height > 0 ? rect.height : 420;
      dpr = Math.min(window.devicePixelRatio || 1, 1.5);
      canvas.width = Math.max(1, Math.floor(width * dpr));
      canvas.height = Math.max(1, Math.floor(height * dpr));
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    };

    resize();

    let resizeObserver: ResizeObserver | null = null;
    if (typeof ResizeObserver !== "undefined") {
      resizeObserver = new ResizeObserver(resize);
      resizeObserver.observe(container);
    } else {
      window.addEventListener("resize", resize);
    }

    let inViewport = true;
    let intersectionObserver: IntersectionObserver | null = null;
    if (typeof IntersectionObserver !== "undefined") {
      intersectionObserver = new IntersectionObserver(
        (entries) => {
          inViewport = entries[0]?.isIntersecting ?? true;
        },
        { threshold: 0.05 },
      );
      intersectionObserver.observe(container);
    }

    const onPointerMove = (e: PointerEvent) => {
      if (e.pointerType === "touch") return;
      const rect = container.getBoundingClientRect();
      if (rect.width <= 0 || rect.height <= 0) return;
      pointerRef.current.targetX = ((e.clientX - rect.left) / rect.width - 0.5) * 0.34;
      pointerRef.current.targetY = ((e.clientY - rect.top) / rect.height - 0.5) * 0.24;
    };

    window.addEventListener("pointermove", onPointerMove, { passive: true });

    let rafId = 0;
    let lastTime = performance.now();
    let elapsed = 0;

    const drawFrame = (now: number) => {
      if (!ctx) return;
      rafId = window.requestAnimationFrame(drawFrame);

      if (document.hidden || !inViewport) {
        lastTime = now;
        return;
      }

      const dt = Math.min(0.05, Math.max(0.001, (now - lastTime) / 1000));
      lastTime = now;
      elapsed += dt;

      const ptr = pointerRef.current;
      ptr.x = lerp(ptr.x, ptr.targetX, Math.min(1, dt * 4));
      ptr.y = lerp(ptr.y, ptr.targetY, Math.min(1, dt * 4));

      ctx.clearRect(0, 0, width, height);

      const centerOffsetX = width >= 768 ? width * 0.22 : width * 0.08;
      const fov = 440;
      const cameraZ = 9.4;

      // Ve 3 vanh quy dao nghieng 3D
      for (let rIdx = 0; rIdx < HERO_RINGS.length; rIdx++) {
        const ring = HERO_RINGS[rIdx];
        ctx.beginPath();
        let started = false;

        for (let s = 0; s <= RING_SEGMENTS; s++) {
          const theta = (s / RING_SEGMENTS) * Math.PI * 2 + elapsed * 0.08 * ring.speedMul;
          const x = Math.cos(theta) * ring.radius;
          const z = Math.sin(theta) * ring.radius;
          const rot = rotatePoint3D(x, 0, z, ring.tiltX + ptr.y, ptr.x, ring.tiltZ);
          const proj = projectPoint3D(rot.x, rot.y, rot.z, width, height, cameraZ, fov);
          if (!proj.visible) continue;

          const px = proj.x + centerOffsetX;
          if (!started) {
            ctx.moveTo(px, proj.y);
            started = true;
          } else {
            ctx.lineTo(px, proj.y);
          }
        }

        ctx.strokeStyle =
          rIdx === 1 ? rgbString([69, 199, 138], 0.2) : rgbString([139, 135, 245], 0.24);
        ctx.lineWidth = rIdx === 0 ? 1.3 : 1;
        ctx.stroke();
      }

      // Lõi phát sáng trung tâm quỹ đạo
      const coreProj = projectPoint3D(0, 0, 0, width, height, cameraZ, fov);
      const coreX = coreProj.x + centerOffsetX;
      const coreY = coreProj.y;
      const coreGlow = ctx.createRadialGradient(coreX, coreY, 2, coreX, coreY, 82);
      coreGlow.addColorStop(0, "rgba(139, 135, 245, 0.55)");
      coreGlow.addColorStop(0.45, "rgba(91, 85, 231, 0.16)");
      coreGlow.addColorStop(1, "rgba(91, 85, 231, 0)");
      ctx.fillStyle = coreGlow;
      ctx.beginPath();
      ctx.arc(coreX, coreY, 82, 0, Math.PI * 2);
      ctx.fill();

      ctx.fillStyle = "rgba(165, 180, 252, 0.92)";
      ctx.beginPath();
      ctx.arc(coreX, coreY, 5.5, 0, Math.PI * 2);
      ctx.fill();

      // Hat quy dao & sao nen
      for (let i = 0; i < particles.length; i++) {
        const p = particles[i];
        const ring = HERO_RINGS[p.ringIndex];
        const angle = p.angle + elapsed * 0.22 * p.speedFactor * Math.sign(ring.speedMul);
        const x = Math.cos(angle) * p.radius;
        const z = Math.sin(angle) * p.radius;
        const rot = p.isStarfield
          ? rotatePoint3D(x, p.yOffset, z, ptr.y * 0.4, elapsed * 0.03 + ptr.x * 0.4, 0)
          : rotatePoint3D(x, p.yOffset, z, ring.tiltX + ptr.y, ptr.x, ring.tiltZ);
        const proj = projectPoint3D(rot.x, rot.y, rot.z, width, height, cameraZ, fov);
        if (!proj.visible) continue;

        const px = proj.x + centerOffsetX;
        const radius = Math.max(0.7, p.size * proj.scale);
        const color: readonly [number, number, number] =
          i % 7 === 0 ? [69, 199, 138] : i % 11 === 0 ? [240, 179, 85] : [165, 180, 252];

        ctx.fillStyle = rgbString(color, p.brightness * proj.alpha);
        ctx.beginPath();
        ctx.arc(px, proj.y, radius, 0, Math.PI * 2);
        ctx.fill();
      }
    };

    rafId = window.requestAnimationFrame(drawFrame);

    return () => {
      window.cancelAnimationFrame(rafId);
      window.removeEventListener("pointermove", onPointerMove);
      if (resizeObserver) resizeObserver.disconnect();
      else window.removeEventListener("resize", resize);
      if (intersectionObserver) intersectionObserver.disconnect();
    };
  }, [particles, showCanvas]);

  return (
    <div ref={containerRef} aria-hidden="true" className="pointer-events-none absolute inset-0 overflow-hidden">
      <div
        className="absolute inset-0"
        style={{
          background:
            "radial-gradient(circle at 18% 22%, rgba(91, 85, 231, 0.34), transparent 54%), radial-gradient(circle at 85% 75%, rgba(69, 199, 138, 0.2), transparent 48%)",
        }}
      />
      {showCanvas ? (
        <canvas ref={canvasRef} className="block h-full w-full" />
      ) : (
        <StaticOrbitalSvg />
      )}
    </div>
  );
}
