"use client";

import { useEffect, useRef, useState, type PointerEvent } from "react";

import { TicketQr } from "@/components/checkout/ticket-qr";
import { useVisualPreferences } from "@/components/motion/visual-preferences-provider";
import {
  CheckIcon,
  CopyIcon,
  MapPinIcon,
  OrbitIcon,
  RotateCwIcon,
  ShieldCheckIcon,
  TicketIcon,
} from "@/components/ui/icons";

export interface HolographicTicketPassProps {
  code: string;
  tierName: string;
  eventTitle: string;
  venue: string;
  qrPayload: string;
  qrLabel: string;
  qrHint: string;
  /** Chi truyen khi hien thi tren trang /showcase; ve that KHONG co nhan mau. */
  sampleLabel?: string;
  className?: string;
}

/** The ve dien tu 3D Holographic (nghieng theo con tro chuot + lat mat sau + sao chep ma ve, phang khi in). */
export function HolographicTicketPass({
  code,
  tierName,
  eventTitle,
  venue,
  qrPayload,
  qrLabel,
  qrHint,
  sampleLabel,
  className,
}: HolographicTicketPassProps) {
  const { effectiveVisualMode } = useVisualPreferences();
  const [tilt, setTilt] = useState({ rx: 0, ry: 0, gx: 50, gy: 50, active: false });
  const [flipped, setFlipped] = useState(false);
  const [copied, setCopied] = useState(false);
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const canTilt = effectiveVisualMode === "3d";

  useEffect(() => {
    return () => {
      if (copyTimerRef.current) clearTimeout(copyTimerRef.current);
    };
  }, []);

  const handleCopyCode = async () => {
    try {
      await navigator.clipboard?.writeText(code);
      setCopied(true);
      if (copyTimerRef.current) clearTimeout(copyTimerRef.current);
      copyTimerRef.current = setTimeout(() => setCopied(false), 1800);
    } catch {
      /* Trinh duyet chan clipboard hoac thieu HTTPS */
    }
  };

  const handlePointerMove = (e: PointerEvent<HTMLDivElement>) => {
    if (!canTilt) return;
    const rect = e.currentTarget.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) return;

    const nx = (e.clientX - rect.left) / rect.width;
    const ny = (e.clientY - rect.top) / rect.height;

    const ry = (nx - 0.5) * 14;
    const rx = (0.5 - ny) * 12;

    setTilt({
      rx: Math.max(-7, Math.min(7, rx)),
      ry: Math.max(-7, Math.min(7, ry)),
      gx: Math.round(nx * 100),
      gy: Math.round(ny * 100),
      active: true,
    });
  };

  const handlePointerLeave = () => {
    setTilt({ rx: 0, ry: 0, gx: 50, gy: 50, active: false });
  };

  return (
    <div style={{ perspective: "920px" }} className={className}>
      <article
        data-tilt-active={tilt.active ? "true" : "false"}
        data-flipped={flipped ? "true" : "false"}
        onPointerMove={handlePointerMove}
        onPointerLeave={handlePointerLeave}
        style={{
          transform: canTilt
            ? `rotateX(${tilt.rx}deg) rotateY(${tilt.ry}deg)`
            : undefined,
          transition: tilt.active
            ? "transform 80ms ease-out"
            : "transform 360ms cubic-bezier(0.22, 1, 0.36, 1)",
        }}
        className="ef-ticket-pass relative overflow-hidden rounded-panel border border-border-strong bg-surface shadow-float"
      >
        {/* Lop anh kim Hologram theo vi tri con tro (tat khi reduced-motion / in an) */}
        {canTilt ? (
          <div
            aria-hidden="true"
            className="ef-ticket-sheen pointer-events-none absolute inset-0 z-10 transition-opacity duration-200"
            style={{
              opacity: tilt.active ? 0.85 : 0.35,
              background: `radial-gradient(circle at ${tilt.gx}% ${tilt.gy}%, rgba(124, 118, 255, 0.16), rgba(69, 199, 138, 0.1) 35%, rgba(240, 179, 85, 0.06) 58%, transparent 74%)`,
            }}
          />
        ) : null}

        {/* Phan dau ve phong cach Orbital */}
        <div
          className="relative flex flex-wrap items-center justify-between gap-x-sm gap-y-xs border-b border-border bg-cosmos-bg px-md py-md text-cosmos-fg sm:px-lg"
          style={{
            backgroundImage:
              "radial-gradient(circle at 85% 20%, rgba(124, 118, 255, 0.25), transparent 55%)",
          }}
        >
          <div className="flex min-w-0 items-center gap-xs">
            <TicketIcon size={16} className="shrink-0 text-primary" />
            <span className="text-label-md font-semibold">{tierName}</span>
          </div>
          <div className="flex shrink-0 items-center gap-xs">
            <OrbitIcon size={14} className="shrink-0 text-cosmos-fg-muted" />
            <span className="whitespace-nowrap font-mono text-label-md text-cosmos-fg tabular-nums">{code}</span>
            <button
              type="button"
              onClick={() => void handleCopyCode()}
              aria-label="Sao chép mã vé"
              className="ef-no-print ef-focus-ring inline-flex h-7 items-center gap-xxs rounded-control border border-white/20 bg-white/10 px-xs text-label-sm text-cosmos-fg transition-colors hover:bg-white/20"
            >
              {copied ? <CheckIcon size={12} className="text-success" /> : <CopyIcon size={12} />}
              <span className="sr-only">{copied ? "Đã chép mã vé" : "Sao chép mã vé"}</span>
            </button>
          </div>
        </div>

        {/* Mat truoc: thong tin su kien + rang cua + ma QR that */}
        {!flipped ? (
          <div key="front" className="ef-tab-enter">
            {/* Noi dung su kien */}
            <div className="relative space-y-xs px-lg py-md">
              {sampleLabel ? (
                <span className="inline-block rounded-full bg-info-soft px-sm py-xxs text-label-sm text-primary">
                  {sampleLabel}
                </span>
              ) : null}
              <h4 className="text-headline-sm text-fg">{eventTitle}</h4>
              <p className="flex items-center gap-xs text-body-sm text-fg-muted">
                <MapPinIcon size={14} className="shrink-0" />
                <span>{venue}</span>
              </p>
            </div>

            {/* Duong rang cua chia cuong ve */}
            <div aria-hidden="true" className="relative flex items-center px-sm">
              <span className="-ml-4 h-5 w-5 rounded-full border border-border-strong bg-bg" />
              <div className="flex-1 border-t border-dashed border-border-strong" />
              <span className="-mr-4 h-5 w-5 rounded-full border border-border-strong bg-bg" />
            </div>

            {/* Khung ma QR */}
            <div className="relative flex flex-col items-center justify-center px-lg py-md text-center">
              <TicketQr
                payload={qrPayload}
                label={qrLabel}
                className="mb-xs flex w-full items-center justify-center overflow-hidden rounded-card border border-border bg-surface p-sm"
              />
              <span className="text-body-sm text-fg-muted">{qrHint}</span>
            </div>
          </div>
        ) : (
          /* Mat sau: xac thuc mat ma & huong dan check-in */
          <div key="back" className="ef-tab-enter space-y-md px-lg py-lg">
            <div className="flex items-center gap-xs rounded-control border border-success/30 bg-success-soft px-sm py-xs text-label-md text-success">
              <ShieldCheckIcon size={16} className="shrink-0" />
              <span>Vé điện tử ký số HMAC · Dùng một lần</span>
            </div>

            <div className="space-y-xs text-body-sm text-fg-muted">
              <p className="font-semibold text-fg">Hướng dẫn vào cổng sự kiện:</p>
              <ul className="list-disc list-inside space-y-xxs">
                <li>Giữ nguyên độ sáng màn hình khi quét mã QR tại cổng kiểm soát.</li>
                <li>Không chia sẻ ảnh chụp mã QR lên mạng xã hội trước giờ check-in.</li>
                <li>Mỗi mã vé chỉ có hiệu lực quét hợp lệ một lần duy nhất.</li>
              </ul>
            </div>

            <div className="rounded-control border border-border bg-surface-subtle p-sm text-body-sm">
              <p className="font-medium text-fg">{eventTitle}</p>
              <p className="text-fg-muted">
                {tierName} · Mã vé <span className="font-mono text-fg">{code}</span>
              </p>
            </div>
          </div>
        )}

        {/* Thanh lat mat ve (an khi in) */}
        <div className="ef-no-print flex flex-wrap items-center justify-between gap-xs border-t border-border bg-surface-subtle/60 px-md py-xs sm:px-lg">
          <span className="text-label-sm text-fg-muted">
            {flipped ? "Thông tin & quy định check-in" : "Chạm để xoay xem quy định"}
          </span>
          <button
            type="button"
            onClick={() => setFlipped((prev) => !prev)}
            className="ef-focus-ring inline-flex h-8 shrink-0 items-center gap-xs whitespace-nowrap rounded-control px-sm text-label-sm font-semibold text-primary transition-colors hover:bg-info-soft"
          >
            <RotateCwIcon size={13} className="shrink-0" />
            <span>{flipped ? "Xem mã QR" : "Mặt sau vé"}</span>
          </button>
        </div>
      </article>
    </div>
  );
}
