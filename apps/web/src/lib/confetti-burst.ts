/** Hieu ung phao hoa hat orbital nhe (0 dependency) khi mo cong ADMITTED.
 *  Tu dong bo qua trong SSR, jsdom (khong co 2d context) hoac prefers-reduced-motion. */

interface ConfettiParticle {
  x: number;
  y: number;
  vx: number;
  vy: number;
  size: number;
  color: string;
  alpha: number;
  rotation: number;
  vRot: number;
}

const ORBITAL_COLORS = ["#5b55e7", "#8b87f5", "#45c78a", "#f0b355", "#a5b4fc"];

export function launchAdmitConfetti(): () => void {
  if (typeof window === "undefined" || typeof document === "undefined") {
    return () => {};
  }
  if (
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
  ) {
    return () => {};
  }

  const canvas = document.createElement("canvas");
  let ctx: CanvasRenderingContext2D | null = null;
  try {
    ctx = canvas.getContext("2d");
  } catch {
    ctx = null;
  }
  if (!ctx) {
    return () => {};
  }

  canvas.setAttribute("aria-hidden", "true");
  canvas.style.position = "fixed";
  canvas.style.inset = "0";
  canvas.style.width = "100%";
  canvas.style.height = "100%";
  canvas.style.pointerEvents = "none";
  canvas.style.zIndex = "60";

  const width = window.innerWidth || 1024;
  const height = window.innerHeight || 768;
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  canvas.width = Math.floor(width * dpr);
  canvas.height = Math.floor(height * dpr);
  ctx.scale(dpr, dpr);

  document.body.appendChild(canvas);

  const originX = width * 0.5;
  const originY = height * 0.28;
  const particles: ConfettiParticle[] = Array.from({ length: 68 }, (_, i) => {
    const angle = (Math.PI * 2 * i) / 68 + (Math.random() - 0.5) * 0.35;
    const speed = 3 + Math.random() * 7;
    return {
      x: originX,
      y: originY,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed - 2.5,
      size: 4 + Math.random() * 4,
      color: ORBITAL_COLORS[i % ORBITAL_COLORS.length],
      alpha: 1,
      rotation: Math.random() * Math.PI * 2,
      vRot: (Math.random() - 0.5) * 0.18,
    };
  });

  let rafId = 0;
  let cleaned = false;
  const startedAt = performance.now();
  const DURATION_MS = 1600;

  const cleanup = () => {
    if (cleaned) return;
    cleaned = true;
    if (rafId) cancelAnimationFrame(rafId);
    canvas.remove();
  };

  const renderFrame = (now: number) => {
    if (cleaned || !ctx) return;
    const elapsed = now - startedAt;
    if (elapsed >= DURATION_MS) {
      cleanup();
      return;
    }

    ctx.clearRect(0, 0, width, height);
    const fade = Math.max(0, 1 - elapsed / DURATION_MS);

    for (const p of particles) {
      p.x += p.vx;
      p.y += p.vy;
      p.vy += 0.16;
      p.vx *= 0.985;
      p.rotation += p.vRot;
      p.alpha = fade;

      ctx.save();
      ctx.globalAlpha = p.alpha;
      ctx.translate(p.x, p.y);
      ctx.rotate(p.rotation);
      ctx.fillStyle = p.color;
      ctx.fillRect(-p.size / 2, -p.size / 2, p.size, p.size * 0.6);
      ctx.restore();
    }

    rafId = requestAnimationFrame(renderFrame);
  };

  rafId = requestAnimationFrame(renderFrame);
  return cleanup;
}
