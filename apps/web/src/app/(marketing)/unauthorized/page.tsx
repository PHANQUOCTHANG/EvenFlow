"use client";

import Link from "next/link";
import { useAuth } from "@/hooks/use-auth";

// Nam trong (marketing) de co PublicShell: header, skip link va landmark <main id="main">.
// lang="vi" o goc: trang chua dich, tranh bi doc nhu tieng Anh khi <html lang> la en (WCAG 3.1.2).
// Mau lay tu design token (bg-surface/text-fg...) de dat tuong phan o ca theme sang lan toi.
export default function UnauthorizedPage() {
  const { user, logout } = useAuth();

  return (
    <div lang="vi" className="flex min-h-[60vh] flex-col items-center justify-center text-center">
      <div className="mx-auto w-full max-w-md rounded-card border border-border bg-surface p-xl shadow-card">
        <div className="mx-auto mb-lg flex h-16 w-16 items-center justify-center rounded-full bg-danger-soft text-danger">
          <svg
            aria-hidden="true"
            className="h-8 w-8"
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
            strokeWidth={2}
          >
            <path
              strokeLinecap="round"
              strokeLinejoin="round"
              d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"
            />
          </svg>
        </div>

        <h1 className="mb-sm text-headline-md text-fg">
          403 - Quyền truy cập bị từ chối
        </h1>

        <p className="mb-lg text-body-md text-fg-muted">
          Tài khoản của bạn{" "}
          {user ? (
            <span className="font-semibold text-fg">
              (vai trò: {user.role})
            </span>
          ) : (
            ""
          )}{" "}
          không có đủ đặc quyền để truy cập vào tài nguyên hoặc thực hiện hành động này theo quy định phân quyền của EventFlow.
        </p>

        <div className="flex flex-col gap-sm sm:flex-row sm:justify-center">
          <Link
            href="/events"
            className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-transparent bg-primary px-md py-sm text-label-md text-primary-fg hover:bg-primary-hover"
          >
            Khám phá sự kiện
          </Link>

          <button
            type="button"
            onClick={() => void logout()}
            className="ef-focus-ring inline-flex items-center justify-center rounded-control border border-border bg-surface px-md py-sm text-label-md text-fg hover:bg-surface-subtle"
          >
            Đổi tài khoản khác
          </button>
        </div>
      </div>
    </div>
  );
}
