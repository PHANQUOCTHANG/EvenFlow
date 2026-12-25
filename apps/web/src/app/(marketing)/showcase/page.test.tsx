import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import ShowcasePage, { metadata } from "./page";

vi.mock("next/link", () => ({
  default: ({ href, children, className }: { href: string; children: React.ReactNode; className?: string }) => (
    <a href={href} className={className}>
      {children}
    </a>
  ),
}));

vi.mock("@/components/showcase/token-gallery", () => ({
  TokenGallery: () => <section data-testid="token-gallery" />,
}));
vi.mock("@/components/showcase/primitive-gallery", () => ({
  PrimitiveGallery: () => <section data-testid="primitive-gallery" />,
}));
vi.mock("@/components/showcase/domain-gallery", () => ({
  DomainGallery: () => <section data-testid="domain-gallery" />,
}));

describe("ShowcasePage", () => {
  it("renders design system heading, sample data warning alert, galleries, and home link", () => {
    expect(metadata.title).toContain("Design system");
    render(<ShowcasePage />);

    expect(screen.getByRole("heading", { level: 1, name: "Design system" })).toBeInTheDocument();
    expect(screen.getByText("Toàn bộ số liệu trên trang này là dữ liệu mẫu")).toBeInTheDocument();
    expect(screen.getByTestId("token-gallery")).toBeInTheDocument();
    expect(screen.getByTestId("primitive-gallery")).toBeInTheDocument();
    expect(screen.getByTestId("domain-gallery")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "← Về trang chủ" })).toHaveAttribute("href", "/");
  });
});

