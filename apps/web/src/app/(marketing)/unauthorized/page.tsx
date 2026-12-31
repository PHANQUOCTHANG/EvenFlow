"use client";

import Link from "next/link";

import { AlertCircleIcon } from "@/components/ui/icons";
import { useAuth } from "@/hooks/use-auth";

// Nam trong (marketing) de co PublicShell: header, skip link va landmark <main id="main">.
// lang="vi" o goc: trang chua dich, tranh bi doc nhu tieng Anh khi <html lang> la en (WCAG 3.1.2).
// Mau lay tu design token (bg-surface/text-fg...) de dat tuong phan o ca theme sang lan toi.
export default function UnauthorizedPage() {
  const { user, logout } = useAuth();

  const workspaceShortcut =
    user?.role === "organizer"
      ? { href: "/organizer/events", label: "Về không gian Organizer" }
      : user?.role === "ops" || user?.role === "moderator"
        ? { href: "/ops/events", label: "Về trung tâm Ops" }
        : null;

  return (
    <div lang="vi" className="flex min-h-[60vh] flex-col items-center justify-center text-center">
      <div className="mx-auto w-full max-w-md rounded-panel border border-border bg-surface p-xl shadow-float">
        <div className="mx-auto mb-md flex h-14 w-14 items-center justify-center rounded-full border border-danger/30 bg-danger-soft text-danger">
          <AlertCircleIcon size={28} />
        </div>

        <h1 className="mb-sm text-headline-lg font-bold tracking-tight text-fg">
          403 - Quyền truy cập bị từ chối
        </h1>

        <p className="mb-lg text-body-md leading-relaxed text-fg-muted">
          Tài khoản của bạn{" "}
          {user ? (
            <span className="font-semibold text-primary">(vai trò: {user.role})</span>
          ) : null}{" "}
          không có đủ đặc quyền để truy cập vào tài nguyên hoặc thực hiện hành động này theo quy
          định phân quyền của EventFlow.
        </p>

        <div className="flex flex-col gap-sm sm:flex-row sm:flex-wrap sm:justify-center">
          <Link
            href="/events"
            className="ef-focus-ring inline-flex min-h-11 items-center justify-center rounded-control bg-primary px-lg py-sm text-label-lg text-primary-fg shadow-card transition-colors hover:bg-primary-hover"
          >
            Khám phá sự kiện
          </Link>

          {workspaceShortcut ? (
            <Link
              href={workspaceShortcut.href}
              className="ef-focus-ring inline-flex min-h-11 items-center justify-center rounded-control border border-border-strong bg-surface px-lg py-sm text-label-lg text-fg transition-colors hover:bg-surface-subtle"
            >
              {workspaceShortcut.label}
            </Link>
          ) : null}

          <button
            type="button"
            onClick={() => void logout()}
            className="ef-focus-ring inline-flex min-h-11 items-center justify-center rounded-control border border-border-strong bg-surface px-lg py-sm text-label-lg text-fg transition-colors hover:bg-surface-subtle"
          >
            Đổi tài khoản khác
          </button>
        </div>
      </div>
    </div>
  );
}
