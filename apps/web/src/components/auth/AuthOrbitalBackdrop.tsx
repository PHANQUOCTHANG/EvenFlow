import type { ReactNode } from "react";

/** Nen vu tru quy dao toi gian dung chung cho cac trang Auth.
 *  Khong tai texture/SVG tu domain ngoai; toan bo dung gradient CSS + SVG noi bo. */
export function AuthOrbitalBackdrop({ children }: { children: ReactNode }) {
  return (
    <div
      data-theme="light"
      className="relative flex min-h-screen flex-col items-center justify-center overflow-hidden bg-cosmos-bg px-md py-xl font-sans"
    >
      {/* Orbital Cosmos Backdrop */}
      <div aria-hidden="true" className="pointer-events-none absolute inset-0 overflow-hidden">
        <div
          className="absolute inset-0"
          style={{
            background:
              "radial-gradient(circle at 22% 18%, rgba(91, 85, 231, 0.24), transparent 52%), radial-gradient(circle at 80% 84%, rgba(69, 199, 138, 0.14), transparent 48%), radial-gradient(circle at 50% 50%, rgba(124, 118, 255, 0.08), transparent 65%)",
          }}
        />
        <svg
          viewBox="0 0 1200 800"
          preserveAspectRatio="xMidYMid slice"
          className="h-full w-full opacity-40"
        >
          <g fill="none" stroke="rgba(165, 180, 252, 0.22)" strokeWidth="1">
            <ellipse cx="600" cy="400" rx="520" ry="200" transform="rotate(-14 600 400)" />
            <ellipse cx="600" cy="400" rx="380" ry="145" transform="rotate(11 600 400)" />
            <ellipse cx="600" cy="400" rx="240" ry="92" transform="rotate(-6 600 400)" />
          </g>
          <circle cx="195" cy="215" r="2.5" fill="rgba(165, 180, 252, 0.75)" />
          <circle cx="980" cy="310" r="2" fill="rgba(69, 199, 138, 0.7)" />
          <circle cx="840" cy="510" r="2" fill="rgba(240, 179, 85, 0.65)" />
        </svg>
      </div>

      <div className="relative z-10 w-full max-w-[480px]">{children}</div>
    </div>
  );
}
