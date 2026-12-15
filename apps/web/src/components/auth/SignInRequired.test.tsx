import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { LocaleProvider } from "@/components/i18n/locale-provider";
import { SignInRequired } from "./SignInRequired";

vi.mock("next/link", () => ({
  default: ({ href, children, className }: { href: string; children: React.ReactNode; className?: string }) => (
    <a href={href} className={className}>
      {children}
    </a>
  ),
}));

describe("SignInRequired", () => {
  it("renders alert role and sign-in link in Vietnamese by default", () => {
    render(
      <LocaleProvider>
        <SignInRequired className="custom-gap" />
      </LocaleProvider>,
    );

    const alert = screen.getByRole("alert");
    expect(alert).toHaveClass("custom-gap");
    const link = screen.getByRole("link");
    expect(link).toHaveAttribute("href", "/auth/sign-in");
  });
});
