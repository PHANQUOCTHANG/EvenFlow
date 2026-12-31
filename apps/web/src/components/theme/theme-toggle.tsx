"use client";

import { useT } from "@/components/i18n/locale-provider";
import { MoonIcon, SunIcon } from "@/components/ui/icons";
import { useTheme } from "@/hooks/use-theme";
import { cn } from "@/lib/cn";

export function ThemeToggle({ className }: { className?: string }) {
  const { theme, toggle } = useTheme();
  const isDark = theme === "dark";
  const t = useT();

  return (
    <button
      type="button"
      onClick={toggle}
      // aria-label phai chua chu hien thi (Sang/Toi, Light/Dark) — WCAG 2.5.3 Label in Name.
      aria-label={t("theme.toggle")}
      aria-pressed={isDark}
      className={cn(
        "ef-focus-ring inline-flex h-11 shrink-0 items-center gap-xs whitespace-nowrap rounded-control border border-border-strong",
        "bg-surface px-sm text-label-md text-fg transition-colors hover:bg-surface-subtle md:h-9 lg:gap-sm lg:px-md lg:text-label-lg",
        className,
      )}
    >
      {isDark ? <MoonIcon size={16} /> : <SunIcon size={16} />}
      <span className="sr-only lg:not-sr-only">{isDark ? t("theme.dark") : t("theme.light")}</span>
    </button>
  );
}
