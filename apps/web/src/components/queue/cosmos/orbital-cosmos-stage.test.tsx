import { render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  VISUAL_MODE_STORAGE_KEY,
  VisualPreferencesProvider,
} from "@/components/motion/visual-preferences-provider";

import { OrbitalCosmosStage } from "./orbital-cosmos-stage";

describe("OrbitalCosmosStage", () => {
  afterEach(() => {
    window.localStorage.clear();
    vi.restoreAllMocks();
  });

  it("tu dong fallback sang che do 2D khi moi truong khong co Canvas 2D (jsdom)", () => {
    const { container } = render(
      <OrbitalCosmosStage state="LOBBY" rank={null} initialRank={null} />,
    );

    const root = container.firstElementChild;
    expect(root).toHaveAttribute("data-cosmos-state", "LOBBY");
    expect(root).toHaveAttribute("data-cosmos-renderer", "fallback");
    expect(container.textContent).toContain("Quỹ đạo công bằng");
  });

  it("phan anh dung trang thai SHUFFLING, QUEUED_SSE, ADMITTED, RECONNECTING", () => {
    const { container, rerender } = render(
      <OrbitalCosmosStage
        state="QUEUED"
        rank={100}
        initialRank={400}
        isShuffling={true}
      />,
    );
    expect(container.firstElementChild).toHaveAttribute("data-cosmos-state", "SHUFFLING");

    rerender(
      <OrbitalCosmosStage
        state="QUEUED"
        rank={20}
        initialRank={400}
        transport="sse"
      />,
    );
    expect(container.firstElementChild).toHaveAttribute("data-cosmos-state", "QUEUED_SSE");

    rerender(
      <OrbitalCosmosStage
        state="QUEUED"
        rank={20}
        initialRank={400}
        connection="reconnecting"
      />,
    );
    expect(container.firstElementChild).toHaveAttribute("data-cosmos-state", "RECONNECTING");

    rerender(
      <OrbitalCosmosStage state="ADMITTED" rank={0} initialRank={400} />,
    );
    expect(container.firstElementChild).toHaveAttribute("data-cosmos-state", "ADMITTED");
  });

  it("tuan thu che do tiet kiem pin (lite) tu VisualPreferencesProvider", () => {
    window.localStorage.setItem(VISUAL_MODE_STORAGE_KEY, "lite");
    const { container } = render(
      <VisualPreferencesProvider>
        <OrbitalCosmosStage state="QUEUED" rank={80} initialRank={200} />
      </VisualPreferencesProvider>,
    );

    expect(container.firstElementChild).toHaveAttribute("data-cosmos-renderer", "fallback");
    expect(container.textContent).toContain("Chế độ tối giản");
  });
});
