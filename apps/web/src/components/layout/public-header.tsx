"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useId, useRef, useState } from "react";

import { LanguageToggle } from "@/components/i18n/language-toggle";
import { useT } from "@/components/i18n/locale-provider";
import { ThemeToggle } from "@/components/theme/theme-toggle";
import { LogOutIcon, MenuIcon, OrbitIcon, UserIcon, XIcon } from "@/components/ui/icons";
import { useAuth } from "@/hooks/use-auth";
import { cn } from "@/lib/cn";

import { Container } from "./container";
import { PUBLIC_NAV, activeHref, type NavItem } from "./nav-config";
import { NavLink } from "./nav-link";

export function PublicHeader({ items = PUBLIC_NAV }: { items?: NavItem[] }) {
  const pathname = usePathname();
  const t = useT();
  const { user, loading, isAuthenticated, logout } = useAuth();
  const [open, setOpen] = useState(false);
  const toggleRef = useRef<HTMLButtonElement>(null);
  const navId = useId();

  const current = activeHref(items, pathname);

  // Dieu huong xong thi dong menu, neu khong no se che mat trang vua mo.
  useEffect(() => {
    setOpen(false);
  }, [pathname]);

  useEffect(() => {
    if (!open) return;
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setOpen(false);
        // Tra focus ve nut da mo menu, neu khong nguoi dung ban phim bi mat vi tri.
        toggleRef.current?.focus();
      }
    }
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [open]);

  const workspaceHref =
    user?.role === "organizer"
      ? "/organizer/events"
      : user?.role === "ops" || user?.role === "moderator"
        ? "/ops/events"
        : null;

  const workspaceLabel =
    user?.role === "organizer"
      ? t("header.organizerWorkspace")
      : user?.role === "ops" || user?.role === "moderator"
        ? t("header.opsWorkspace")
        : null;

  return (
    <header className="sticky top-0 z-40 border-b border-border/80 bg-surface/90 backdrop-blur-md">
      {/* flex-wrap + min-h: o 320px logo + nhom ngon ngu + theme + nut menu khong vua mot hang; cho xuong dong
          * thay vi tran ngang (WCAG 1.4.10 Reflow). Desktop md+ gom 1 hang bang CSS flex order. */}
      <Container className="flex min-h-16 flex-wrap items-center justify-between gap-x-sm gap-y-xs py-sm md:flex-nowrap md:gap-x-md">
        <Link
          href="/"
          className="ef-focus-ring inline-flex shrink-0 items-center gap-xs rounded-control text-headline-md text-fg md:order-1"
        >
          <OrbitIcon size={20} className="shrink-0 text-primary" />
          <span>EventFlow</span>
        </Link>

        <div className="flex shrink-0 items-center gap-xs sm:gap-sm md:order-3">
          {!loading && !isAuthenticated ? (
            <Link
              href="/auth/sign-in"
              className="ef-focus-ring inline-flex h-11 items-center gap-xs whitespace-nowrap rounded-control border border-border-strong bg-surface px-sm text-label-md text-fg transition-colors hover:bg-surface-subtle sm:px-md md:h-9"
            >
              <UserIcon size={15} />
              <span>{t("header.signIn")}</span>
            </Link>
          ) : null}

          {!loading && isAuthenticated && user ? (
            <div className="flex items-center gap-xs">
              {workspaceHref && workspaceLabel ? (
                <Link
                  href={workspaceHref}
                  className="ef-focus-ring inline-flex h-11 items-center gap-xs whitespace-nowrap rounded-control border border-primary/40 bg-info-soft px-sm text-label-md text-primary transition-colors hover:border-primary md:h-9"
                >
                  <UserIcon size={15} />
                  <span>{workspaceLabel}</span>
                </Link>
              ) : (
                <span className="hidden h-9 items-center gap-xs rounded-control border border-border bg-surface-subtle px-sm text-label-md text-fg xl:inline-flex">
                  <UserIcon size={14} className="text-primary" />
                  <span>{t("header.account")}</span>
                </span>
              )}
              <button
                type="button"
                onClick={() => void logout()}
                aria-label={t("header.signOut")}
                className="ef-focus-ring inline-flex h-11 items-center gap-xs whitespace-nowrap rounded-control border border-border-strong bg-surface px-sm text-label-md text-fg transition-colors hover:bg-surface-subtle md:h-9"
              >
                <LogOutIcon size={15} />
                <span className="hidden lg:inline">{t("header.signOut")}</span>
              </button>
            </div>
          ) : null}

          <LanguageToggle />
          <ThemeToggle />
          <button
            ref={toggleRef}
            type="button"
            aria-expanded={open}
            aria-controls={navId}
            onClick={() => setOpen((value) => !value)}
            className="ef-focus-ring inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-control border border-border-strong bg-surface px-0 text-label-lg text-fg md:hidden"
          >
            {open ? <XIcon size={18} /> : <MenuIcon size={18} />}
            {/* Ten giu nguyen o ca 2 trang thai — aria-expanded da truyen trang thai roi. */}
            <span className="sr-only">{t("header.menuToggle")}</span>
          </button>
        </div>

        {/* Mot <nav> duy nhat cho ca desktop va mobile: khong nhan doi danh sach link.
          * Thu tu DOM giu nguyen: nut toggle dung TRUOC <nav> (M1), desktop dung md:order-2 de xep giua. */}
        <nav
          id={navId}
          aria-label={t("header.navLabel")}
          data-state={open ? "open" : "closed"}
          // Bam vao link trung route hien tai thi pathname khong doi -> effect theo pathname
          // khong chay -> menu nam do che trang. Dong ngay tai day.
          onClick={() => setOpen(false)}
          className={cn(
            "w-full border-t border-border pt-sm md:order-2 md:w-auto md:shrink-0 md:border-t-0 md:pt-0",
            open ? "block" : "hidden md:block",
          )}
        >
          <div className="flex flex-col gap-xs md:h-11 md:flex-row md:items-center md:gap-sm">
            {items.map((item) => (
              <NavLink key={item.href} item={item} active={item.href === current} />
            ))}
          </div>
        </nav>
      </Container>
    </header>
  );
}
