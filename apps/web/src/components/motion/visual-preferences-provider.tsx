"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";

export type VisualMode = "3d" | "lite";

export const VISUAL_MODE_STORAGE_KEY = "eventflow-visual-mode";
export const SOUND_STORAGE_KEY = "eventflow-sound-enabled";

export interface VisualPreferencesContextValue {
  /** Che do nguoi dung chon ("3d" mac dinh, "lite" tiet kiem pin). */
  visualMode: VisualMode;
  /** He dieu hanh bat prefers-reduced-motion. */
  reducedMotion: boolean;
  /** Che do hieu luc thuc te: "lite" neu reducedMotion = true, nguoc lai theo visualMode. */
  effectiveVisualMode: VisualMode;
  /** Am thanh chuong bao tuy chon (mac dinh tat). */
  soundEnabled: boolean;
  setVisualMode: (mode: VisualMode) => void;
  toggleVisualMode: () => void;
  setSoundEnabled: (enabled: boolean) => void;
  toggleSound: () => void;
}

const noop = () => {};

/** Gia tri du phong an toan khi component duoc render doc lap trong unit test khong boc Provider. */
const DEFAULT_CONTEXT: VisualPreferencesContextValue = {
  visualMode: "3d",
  reducedMotion: false,
  effectiveVisualMode: "3d",
  soundEnabled: false,
  setVisualMode: noop,
  toggleVisualMode: noop,
  setSoundEnabled: noop,
  toggleSound: noop,
};

const VisualPreferencesContext =
  createContext<VisualPreferencesContextValue>(DEFAULT_CONTEXT);

function readStoredVisualMode(): VisualMode {
  try {
    const raw = window.localStorage.getItem(VISUAL_MODE_STORAGE_KEY);
    return raw === "lite" ? "lite" : "3d";
  } catch {
    return "3d";
  }
}

function writeStoredVisualMode(mode: VisualMode): void {
  try {
    window.localStorage.setItem(VISUAL_MODE_STORAGE_KEY, mode);
  } catch {
    // Private mode / quota: bo qua im lang, khong chan UI.
  }
}

function readStoredSound(): boolean {
  try {
    return window.localStorage.getItem(SOUND_STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

function writeStoredSound(enabled: boolean): void {
  try {
    window.localStorage.setItem(SOUND_STORAGE_KEY, enabled ? "1" : "0");
  } catch {
    // Private mode / quota: bo qua im lang.
  }
}

function queryReducedMotion(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return false;
  }
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

/** Provider quan ly che do do hoa 3D / Tiet kiem pin va am thanh thong bao (EVF Premium).
 *  Khoi tao gia tri tinh o SSR de tranh hydration mismatch, doc localStorage sau mount. */
export function VisualPreferencesProvider({ children }: { children: ReactNode }) {
  const [visualMode, setVisualModeState] = useState<VisualMode>("3d");
  const [reducedMotion, setReducedMotion] = useState<boolean>(false);
  const [soundEnabled, setSoundEnabledState] = useState<boolean>(false);

  useEffect(() => {
    setVisualModeState(readStoredVisualMode());
    setSoundEnabledState(readStoredSound());
    setReducedMotion(queryReducedMotion());

    if (typeof window.matchMedia !== "function") return;
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const onChange = (event: MediaQueryListEvent) => {
      setReducedMotion(event.matches);
    };
    if (typeof mq.addEventListener === "function") {
      mq.addEventListener("change", onChange);
      return () => mq.removeEventListener("change", onChange);
    }
    return undefined;
  }, []);

  const setVisualMode = useCallback((mode: VisualMode) => {
    setVisualModeState(mode);
    writeStoredVisualMode(mode);
  }, []);

  const toggleVisualMode = useCallback(() => {
    setVisualModeState((prev) => {
      const next: VisualMode = prev === "3d" ? "lite" : "3d";
      writeStoredVisualMode(next);
      return next;
    });
  }, []);

  const setSoundEnabled = useCallback((enabled: boolean) => {
    setSoundEnabledState(enabled);
    writeStoredSound(enabled);
  }, []);

  const toggleSound = useCallback(() => {
    setSoundEnabledState((prev) => {
      const next = !prev;
      writeStoredSound(next);
      return next;
    });
  }, []);

  const effectiveVisualMode: VisualMode = reducedMotion ? "lite" : visualMode;

  const value = useMemo<VisualPreferencesContextValue>(
    () => ({
      visualMode,
      reducedMotion,
      effectiveVisualMode,
      soundEnabled,
      setVisualMode,
      toggleVisualMode,
      setSoundEnabled,
      toggleSound,
    }),
    [
      visualMode,
      reducedMotion,
      effectiveVisualMode,
      soundEnabled,
      setVisualMode,
      toggleVisualMode,
      setSoundEnabled,
      toggleSound,
    ],
  );

  return (
    <VisualPreferencesContext.Provider value={value}>
      {children}
    </VisualPreferencesContext.Provider>
  );
}

export function useVisualPreferences(): VisualPreferencesContextValue {
  return useContext(VisualPreferencesContext);
}
