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
 * Logo la <span>, KHONG phai link ve trang chu — cung ly do tren. */
export function FocusShell({ children }: { children: ReactNode }) {
  return (
    <>
      <SkipLink />
      <header className="sticky top-0 z-40 border-b border-border/80 bg-surface/90 backdrop-blur-md">
        <Container className="flex h-16 items-center justify-between gap-md">
          <span className="inline-flex items-center gap-xs text-headline-md text-fg">
            <OrbitIcon size={20} className="shrink-0 text-primary" />
            <span>EventFlow</span>
          </span>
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
