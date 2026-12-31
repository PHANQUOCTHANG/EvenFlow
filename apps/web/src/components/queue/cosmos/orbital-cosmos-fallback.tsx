import { getCosmosConfig, rgbString, type CosmosVisualState } from "./orbital-math";

export interface OrbitalCosmosFallbackProps {
  visualState: CosmosVisualState;
  progress: number | null;
}

/** Giao dien 2D SVG toi gian khi thiet bi chon Tiet kiem pin, bat prefers-reduced-motion, hoac khong co Canvas 2D. */
export function OrbitalCosmosFallback({ visualState, progress }: OrbitalCosmosFallbackProps) {
  const config = getCosmosConfig(visualState, progress);
  const primary = rgbString(config.primaryRgb, 0.55);
  const secondary = rgbString(config.secondaryRgb, 0.35);
  const core = rgbString(config.coreRgb, 0.85);
  const glow = rgbString(config.coreRgb, 0.22);

  return (
    <div
      aria-hidden="true"
      className="relative flex h-full w-full items-center justify-center overflow-hidden"
      style={{
        background: `radial-gradient(circle at 50% 50%, ${glow} 0%, rgba(7, 12, 24, 0.96) 68%)`,
      }}
    >
      <svg viewBox="0 0 600 260" className="h-full w-full max-w-2xl">
        {/* Quy dao dong tam tinh te */}
        <g fill="none" transform="translate(300 130)">
          <ellipse
            cx="0"
            cy="0"
            rx="210"
            ry="74"
            stroke={secondary}
            strokeWidth="1.2"
            strokeDasharray="4 6"
            transform="rotate(-12)"
          />
          <ellipse
            cx="0"
            cy="0"
            rx="150"
            ry="52"
            stroke={primary}
            strokeWidth="1.4"
            transform="rotate(14)"
          />
          <ellipse
            cx="0"
            cy="0"
            rx="92"
            ry="34"
            stroke={core}
            strokeWidth="1.6"
            transform="rotate(-5)"
          />
        </g>

        {/* Ve tinh tren quy dao */}
        <g className="ef-orbit-slow" style={{ transformOrigin: "300px 130px" }}>
          <circle cx="445" cy="95" r="4" fill={core} />
          <circle cx="155" cy="165" r="3" fill={primary} />
        </g>
        <g className="ef-orbit-reverse" style={{ transformOrigin: "300px 130px" }}>
          <circle cx="390" cy="182" r="3" fill={secondary} />
          <circle cx="205" cy="84" r="2.5" fill={core} />
        </g>

        {/* Tam cong san khau */}
        <circle cx="300" cy="130" r={22 * config.portalScale} fill={glow} />
        <circle cx="300" cy="130" r={10 * config.portalScale} fill={core} />
      </svg>
    </div>
  );
}
