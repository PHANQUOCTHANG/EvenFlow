import { expect, test } from "../fixtures/api-mock";
import { expectNoSeriousA11yViolations } from "../fixtures/axe";
import { EVENT_SLUG, installDeterministicJitter, waitForHydration } from "../fixtures/buy-flow-helpers";

/**
 * UI/UX & Accessibility E2E suite:
 * - Theme toggle persistence (light <-> dark) without console errors
 * - Keyboard skip-link & mobile drawer UX
 * - Auth form inline validation UX (no backend call on invalid client input)
 * - Responsive reflow (320px / 1280px) & axe-core checks on public/error routes
 */

const BLOCKED_THIRD_PARTY = ["https://accounts.google.com/**", "https://grainy-gradients.vercel.app/**"];

let consoleErrors: string[] = [];

test.beforeEach(async ({ page }) => {
  consoleErrors = [];
  page.on("console", (msg) => {
    if (msg.type() !== "error") return;
    const src = msg.location().url ?? "";
    if (src.startsWith("https://accounts.google.com/") || src.startsWith("https://grainy-gradients.vercel.app/")) {
      return;
    }
    consoleErrors.push(`${page.url()} :: ${msg.text()}`);
  });
  page.on("pageerror", (err) => consoleErrors.push(`pageerror ${page.url()} :: ${err.message}`));
  await installDeterministicJitter(page);
});

test.afterEach(() => {
  expect(consoleErrors, `Unexpected console/page errors:\n${consoleErrors.join("\n")}`).toEqual([]);
});

test.describe("UI/UX — Theme switching & persistence", () => {
  test("toggles light <-> dark on / and persists across reload", async ({ page, api: _api }) => {
    await page.goto("/");
    const toggle = page.getByRole("banner").getByRole("button", { name: "Chuyển giao diện sáng/tối" });
    await expect(toggle).toBeVisible();
    await waitForHydration(toggle);

    const initialTheme = await page.locator("html").getAttribute("data-theme");
    const nextTheme = initialTheme === "dark" ? "light" : "dark";

    await toggle.click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", nextTheme);
    await expect(toggle).toHaveAttribute("aria-pressed", String(nextTheme === "dark"));

    const stored = await page.evaluate(() => window.localStorage.getItem("eventflow-theme"));
    expect(stored).toBe(nextTheme);

    await page.reload();
    await expect(page.locator("html")).toHaveAttribute("data-theme", nextTheme);
  });
});

test.describe("UI/UX — Keyboard navigation & mobile menu", () => {
  test("skip link is reachable by Tab and targets #main", async ({ page, api: _api }) => {
    await page.goto("/");
    const skipLink = page.getByRole("link", { name: "Bỏ qua điều hướng, tới nội dung chính" });
    await waitForHydration(page.locator("#main"));

    await page.keyboard.press("Tab");
    await expect(skipLink).toBeFocused();
    expect(await skipLink.getAttribute("href")).toBe("#main");
  });

  test("mobile drawer opens and closes cleanly at 390x844 without overflow", async ({ page, api: _api }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto("/");
    const menuBtn = page.getByRole("banner").locator("button[aria-expanded]");
    await expect(menuBtn).toBeVisible();
    await waitForHydration(menuBtn);

    await menuBtn.click();
    await expect(menuBtn).toHaveAttribute("aria-expanded", "true");

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
    expect(overflow).toBe(false);

    await menuBtn.click();
    await expect(menuBtn).toHaveAttribute("aria-expanded", "false");
  });
});

test.describe("UI/UX — Auth forms inline validation & navigation", () => {
  test.beforeEach(async ({ page }) => {
    for (const pattern of BLOCKED_THIRD_PARTY) {
      await page.route(pattern, (route) => route.abort());
    }
  });

  test("/auth/sign-in validates empty submit client-side without calling API", async ({ page, api }) => {
    api.forbid("POST", "/api/v1/auth/login", "client validation must block empty submit");
    await page.goto("/auth/sign-in");

    const submit = page.locator('button[type="submit"]');
    await expect(submit).toBeVisible();
    await waitForHydration(submit);

    await submit.click();
    await expect(page.locator("form")).toContainText(/Email|Số điện thoại|mật khẩu/i);
    await expectNoSeriousA11yViolations(page, "/auth/sign-in validation state");
  });

  test("/auth/forgot-password validates invalid identifier client-side", async ({ page, api }) => {
    api.forbid("POST", "/api/v1/auth/forgot-password/request-otp", "client validation must block invalid identifier");
    await page.goto("/auth/forgot-password");

    const input = page.getByLabel("Email hoặc Số điện thoại");
    await waitForHydration(input);
    await input.fill("not-valid");
    await page.locator('button[type="submit"]').click();

    await expect(page.getByText("Định dạng Email hoặc Số điện thoại (VN) không hợp lệ")).toBeVisible();
    await expectNoSeriousA11yViolations(page, "/auth/forgot-password validation state");
  });
});

test.describe("UI/UX — Responsive reflow & error pages", () => {
  for (const vp of [
    { width: 320, height: 640, name: "320px" },
    { width: 1280, height: 800, name: "1280px" },
  ]) {
    test(`/events, /events/${EVENT_SLUG}, and /unauthorized have no horizontal scroll at ${vp.name}`, async ({
      page,
      api: _api,
    }) => {
      await page.setViewportSize({ width: vp.width, height: vp.height });

      for (const path of ["/events", `/events/${EVENT_SLUG}`, "/unauthorized"]) {
        await page.goto(path);
        await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
        await waitForHydration(page.locator("#main"));

        const dims = await page.evaluate(() => ({
          scrollWidth: document.documentElement.scrollWidth,
          innerWidth: window.innerWidth,
        }));
        expect(dims.scrollWidth, `${path} overflows horizontally at ${vp.name}`).toBeLessThanOrEqual(dims.innerWidth);
        await expectNoSeriousA11yViolations(page, `${path} @ ${vp.name}`);
      }
    });
  }
});
