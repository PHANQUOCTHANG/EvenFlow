import Link from "next/link";
import type { ReactNode } from "react";

import { OrbitIcon, ShieldCheckIcon, TicketIcon, ZapIcon } from "@/components/ui/icons";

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
            <g className="ef-orbit-slow" style={{ transformOrigin: "600px 400px" }}>
              <ellipse cx="600" cy="400" rx="520" ry="200" transform="rotate(-14 600 400)" />
              <circle cx="195" cy="215" r="2.5" fill="rgba(165, 180, 252, 0.75)" stroke="none" />
            </g>
            <g className="ef-orbit-reverse" style={{ transformOrigin: "600px 400px" }}>
              <ellipse cx="600" cy="400" rx="380" ry="145" transform="rotate(11 600 400)" />
              <circle cx="980" cy="310" r="2" fill="rgba(69, 199, 138, 0.7)" stroke="none" />
            </g>
            <ellipse cx="600" cy="400" rx="240" ry="92" transform="rotate(-6 600 400)" />
          </g>
          <circle cx="840" cy="510" r="2" fill="rgba(240, 179, 85, 0.65)" />
        </svg>
      </div>

      <div className="relative z-10 w-full max-w-5xl">
        <div className="mb-md flex items-center justify-between lg:hidden">
          <Link
            href="/"
            className="ef-focus-ring inline-flex items-center gap-xs rounded-control px-xs py-xxs text-label-lg text-cosmos-fg"
          >
            <OrbitIcon size={18} className="text-primary" />
            <span>Về EventFlow</span>
          </Link>
        </div>

        <div className="grid grid-cols-1 items-center gap-xl lg:grid-cols-12">
          <aside className="ef-fade-slide-up hidden flex-col gap-md text-cosmos-fg lg:col-span-6 lg:flex">
            <Link
              href="/"
              className="ef-focus-ring inline-flex w-fit items-center gap-xs rounded-control text-headline-lg font-bold text-cosmos-fg"
            >
              <OrbitIcon size={24} className="text-primary" />
              <span>EventFlow</span>
            </Link>

            <h2 className="text-headline-xl font-bold leading-tight text-cosmos-fg">
              Đặt vé quy mô lớn, công bằng theo nhịp quỹ đạo
            </h2>

            <p className="max-w-md text-body-md leading-relaxed text-cosmos-fg-muted">
              Mỗi phiên mua vé được bảo vệ bởi phòng chờ ngẫu nhiên T0 và giữ chỗ đồng bộ theo
              thời gian thực.
            </p>

            <ul className="m-0 flex list-none flex-col gap-sm p-0 pt-xs text-body-sm text-cosmos-fg-muted">
              <li className="flex items-center gap-sm">
                <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-control border border-white/15 bg-white/10 text-cosmos-fg">
                  <ShieldCheckIcon size={16} />
                </span>
                <span>Xáo trộn công bằng tại giờ mở bán T0, chống bot và chen ngang.</span>
              </li>
              <li className="flex items-center gap-sm">
                <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-control border border-white/15 bg-white/10 text-cosmos-fg">
                  <ZapIcon size={16} />
                </span>
                <span>Giữ ghế có bộ đếm từ máy chủ, minh bạch tồn kho theo từng hạng vé.</span>
              </li>
              <li className="flex items-center gap-sm">
                <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-control border border-white/15 bg-white/10 text-cosmos-fg">
                  <TicketIcon size={16} />
                </span>
                <span>Phát hành vé điện tử QR mật mã tức thì ngay sau thanh toán.</span>
              </li>
            </ul>
          </aside>

          <main id="main" tabIndex={-1} className="ef-fade-slide-up ef-stagger-1 mx-auto w-full max-w-[480px] lg:col-span-6">
            {children}
          </main>
        </div>
      </div>
    </div>
  );
}
