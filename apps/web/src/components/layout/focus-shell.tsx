import Link from "next/link";
import type { ReactNode } from "react";

import { ThemeToggle } from "@/components/theme/theme-toggle";
import { OrbitIcon } from "@/components/ui/icons";

import { Container } from "./container";
import { SkipLink } from "./skip-link";

/** Shell cho (queue) va (checkout).
 *
 * CO Y khong co nav va khong co footer. Handoff muc 6: "Queue/checkout: binh tinh, co trat tu,
 * thong tin uu tien hon trang tri"; muc 5 nguyen tac 2: "One primary action". Them menu dieu
 * huong vao hai khu vuc nay la moi nguoi dung roi luong ngay luc ho dang giu ve co han.
 *
 * Ngoai le duy nhat: logo la link ve trang chu (quy uoc quen thuoc de thoat luong). Van khong
 * them nav hay menu nao khac. */
export function FocusShell({ children }: { children: ReactNode }) {
  return (
    <>
      <SkipLink />
      <header className="sticky top-0 z-40 border-b border-border/80 bg-surface/90 backdrop-blur-md print:hidden">
        <Container className="flex h-16 items-center justify-between gap-md">
          <Link
            href="/"
            className="ef-focus-ring inline-flex items-center gap-xs rounded-sm text-headline-md text-fg"
          >
            <OrbitIcon size={20} className="shrink-0 text-primary" />
            <span>EventFlow</span>
          </Link>
          <ThemeToggle />
        </Container>
      </header>
      {/* lang="vi": noi dung chua dich la tieng Viet du <html lang> la en (WCAG 3.1.2). */}
      <Container as="main" id="main" lang="vi" tabIndex={-1} className="py-lg pb-24 md:pb-xl">
        {children}
      </Container>
    </>
  );
}
