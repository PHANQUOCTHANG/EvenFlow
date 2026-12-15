import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { TokenGallery } from "./token-gallery";

describe("TokenGallery", () => {
  it("renders surface, semantic, typography, and radius design tokens", () => {
    render(<TokenGallery />);

    expect(screen.getByText("Design token")).toBeInTheDocument();
    expect(screen.getByText("surface-subtle")).toBeInTheDocument();
    expect(screen.getByText("danger-soft")).toBeInTheDocument();
    expect(screen.getByText("text-headline-xl")).toBeInTheDocument();
    expect(screen.getByText("09:30")).toBeInTheDocument();
    expect(screen.getByText("1.248")).toBeInTheDocument();
    expect(screen.getByText("card (16px)")).toBeInTheDocument();
  });
});

