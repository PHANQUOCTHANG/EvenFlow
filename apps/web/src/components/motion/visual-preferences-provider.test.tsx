import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  SOUND_STORAGE_KEY,
  VISUAL_MODE_STORAGE_KEY,
  VisualPreferencesProvider,
  useVisualPreferences,
} from "./visual-preferences-provider";

const originalMatchMedia = window.matchMedia;

function mockReducedMotion(matches: boolean): void {
  window.matchMedia = vi.fn((query: string) => ({
    matches: matches && query.includes("prefers-reduced-motion"),
    media: query,
    onchange: null,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  })) as unknown as typeof window.matchMedia;
}

function Probe() {
  const {
    visualMode,
    effectiveVisualMode,
    reducedMotion,
    soundEnabled,
    toggleVisualMode,
    toggleSound,
  } = useVisualPreferences();

  return (
    <div>
      <span data-testid="visual-mode">{visualMode}</span>
      <span data-testid="effective-mode">{effectiveVisualMode}</span>
      <span data-testid="reduced-motion">{String(reducedMotion)}</span>
      <span data-testid="sound-enabled">{String(soundEnabled)}</span>
      <button type="button" onClick={toggleVisualMode}>
        toggle-visual
      </button>
      <button type="button" onClick={toggleSound}>
        toggle-sound
      </button>
    </div>
  );
}

describe("VisualPreferencesProvider", () => {
  beforeEach(() => {
    window.localStorage.clear();
    mockReducedMotion(false);
  });

  afterEach(() => {
    window.matchMedia = originalMatchMedia;
    window.localStorage.clear();
    vi.restoreAllMocks();
  });

  it("mac dinh che do 3d va tat am thanh opt-in", () => {
    render(
      <VisualPreferencesProvider>
        <Probe />
      </VisualPreferencesProvider>,
    );

    expect(screen.getByTestId("visual-mode")).toHaveTextContent("3d");
    expect(screen.getByTestId("effective-mode")).toHaveTextContent("3d");
    expect(screen.getByTestId("sound-enabled")).toHaveTextContent("false");
  });

  it("chuyen doi 3d <-> lite va luu vao localStorage", () => {
    render(
      <VisualPreferencesProvider>
        <Probe />
      </VisualPreferencesProvider>,
    );

    act(() => {
      screen.getByRole("button", { name: "toggle-visual" }).click();
    });

    expect(screen.getByTestId("visual-mode")).toHaveTextContent("lite");
    expect(screen.getByTestId("effective-mode")).toHaveTextContent("lite");
    expect(window.localStorage.getItem(VISUAL_MODE_STORAGE_KEY)).toBe("lite");

    act(() => {
      screen.getByRole("button", { name: "toggle-sound" }).click();
    });

    expect(screen.getByTestId("sound-enabled")).toHaveTextContent("true");
    expect(window.localStorage.getItem(SOUND_STORAGE_KEY)).toBe("1");
  });

  it("ep effectiveVisualMode ve lite khi he dieu hanh bat prefers-reduced-motion", () => {
    mockReducedMotion(true);

    render(
      <VisualPreferencesProvider>
        <Probe />
      </VisualPreferencesProvider>,
    );

    expect(screen.getByTestId("reduced-motion")).toHaveTextContent("true");
    expect(screen.getByTestId("visual-mode")).toHaveTextContent("3d");
    expect(screen.getByTestId("effective-mode")).toHaveTextContent("lite");
  });

  it("khong crash khi su dung hook ngoai Provider", () => {
    render(<Probe />);
    expect(screen.getByTestId("effective-mode")).toHaveTextContent("3d");
  });
});
