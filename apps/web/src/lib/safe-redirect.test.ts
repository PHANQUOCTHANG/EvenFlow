import { describe, expect, it } from "vitest";

import { getSafeRedirectTarget } from "./safe-redirect";

describe("getSafeRedirectTarget", () => {
  it("returns fallback when search is empty or has no redirect param", () => {
    expect(getSafeRedirectTarget("")).toBe("/events");
    expect(getSafeRedirectTarget("?foo=bar")).toBe("/events");
    expect(getSafeRedirectTarget("?redirect=")).toBe("/events");
    expect(getSafeRedirectTarget("", "/custom")).toBe("/custom");
  });

  it("allows safe same-origin relative paths including query and hash", () => {
    expect(getSafeRedirectTarget("?redirect=%2Fops%2Fevents")).toBe("/ops/events");
    expect(getSafeRedirectTarget("?redirect=%2Forganizer%2Fevents%2Fnew")).toBe("/organizer/events/new");
    expect(getSafeRedirectTarget("?redirect=%2Fwaiting%2Fevt-1%3Ffrom%3Dhero%23top")).toBe(
      "/waiting/evt-1?from=hero#top",
    );
  });

  it.each([
    "https://evil.example/phish",
    "http://evil.example/ops",
    "//evil.example/ops",
    "/\\evil.example",
    "javascript:alert(1)",
    "data:text/html,<h1>x</h1>",
    "relative/no-leading-slash",
    "/ops/events\r\nSet-Cookie: a=1",
    "/ops\\evil",
  ])("blocks unsafe redirect %j and falls back to /events", (unsafe) => {
    expect(getSafeRedirectTarget(`?redirect=${encodeURIComponent(unsafe)}`)).toBe("/events");
  });

  it("blocks redirect loops back into /auth routes", () => {
    expect(getSafeRedirectTarget("?redirect=%2Fauth")).toBe("/events");
    expect(getSafeRedirectTarget("?redirect=%2Fauth%2Fsign-in")).toBe("/events");
    expect(getSafeRedirectTarget("?redirect=%2Fauth%2Fsign-up")).toBe("/events");
  });
});
