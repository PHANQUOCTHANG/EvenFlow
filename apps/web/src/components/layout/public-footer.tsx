import Link from "next/link";

import { T } from "@/components/i18n/t";
import { OrbitIcon, ShieldCheckIcon } from "@/components/ui/icons";

import { Container } from "./container";

export function PublicFooter() {
  return (
    <footer className="mt-xl border-t border-border bg-surface">
      <Container className="grid grid-cols-1 gap-lg py-xl text-body-sm text-fg-muted md:grid-cols-12">
        <div className="space-y-sm md:col-span-5">
          <div className="flex items-center gap-xs text-headline-sm font-semibold text-fg">
            <OrbitIcon size={18} className="text-primary" />
            <span>EventFlow</span>
          </div>
          <p className="max-w-md leading-relaxed">
            <T k="footer.tagline" />
          </p>
          <p className="inline-flex items-center gap-xs rounded-full bg-success-soft px-sm py-xxs text-label-sm text-success">
            <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-success" />
            <T k="footer.status" />
          </p>
        </div>

        <div className="space-y-xs md:col-span-3">
          <h2 className="text-label-md font-semibold uppercase tracking-wider text-fg">
            <T k="footer.explore" />
          </h2>
          <ul className="m-0 flex list-none flex-col gap-xs p-0">
            <li>
              <Link
                href="/"
                className="ef-focus-ring inline-flex min-h-9 items-center rounded-control text-fg-muted transition-colors hover:text-fg"
              >
                <T k="nav.home" />
              </Link>
            </li>
            <li>
              <Link
                href="/events"
                className="ef-focus-ring inline-flex min-h-9 items-center rounded-control text-fg-muted transition-colors hover:text-fg"
              >
                <T k="nav.events" />
              </Link>
            </li>
            <li>
              <Link
                href="/showcase"
                className="ef-focus-ring inline-flex min-h-9 items-center rounded-control text-fg-muted transition-colors hover:text-fg"
              >
                <T k="footer.showcase" />
              </Link>
            </li>
          </ul>
        </div>

        <div className="space-y-xs md:col-span-4">
          <h2 className="text-label-md font-semibold uppercase tracking-wider text-fg">
            <T k="footer.fairQueue" />
          </h2>
          <p className="inline-flex items-center gap-xs text-fg">
            <ShieldCheckIcon size={15} className="shrink-0 text-primary" />
            <T k="footer.privacy" />
          </p>
          <p className="leading-relaxed">
            <T k="footer.disclaimer" />
          </p>
        </div>
      </Container>
    </footer>
  );
}
