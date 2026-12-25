import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import AuthLayout from "./AuthLayout";

vi.mock("next/image", () => ({
  default: (props: React.ImgHTMLAttributes<HTMLImageElement>) => (
    // eslint-disable-next-line @next/next/no-img-element
    <img alt={props.alt ?? ""} src={typeof props.src === "string" ? props.src : ""} />
  ),
}));

vi.mock("next/link", () => ({
  default: ({ href, children, className }: { href: string; children: React.ReactNode; className?: string }) => (
    <a href={href} className={className}>
      {children}
    </a>
  ),
}));

describe("AuthLayout component", () => {
  it("renders branding, security badge, home links, and children", () => {
    render(
      <AuthLayout>
        <form data-testid="auth-child">Form Content</form>
      </AuthLayout>,
    );

    expect(screen.getByTestId("auth-child")).toBeInTheDocument();
    expect(screen.getByText("Nền tảng phân phối vé công bằng & an toàn")).toBeInTheDocument();
    expect(screen.getByText("Bảo vệ bởi EventFlow Identity Guard")).toBeInTheDocument();
    const homeLinks = screen.getAllByRole("link").filter((el) => el.getAttribute("href") === "/");
    expect(homeLinks.length).toBeGreaterThanOrEqual(2);
  });
});

