import type { Page } from "@playwright/test";

import {
  E2E_OPS_USER,
  E2E_ORGANIZER_USER,
  expect,
  registerOpsApi,
  registerOrganizerSalesApi,
  seedRoleSession,
  test,
} from "../fixtures/api-mock";
import { expectNoSeriousA11yViolations } from "../fixtures/axe";
import { EVENT_ID, waitForHydration } from "../fixtures/buy-flow-helpers";

/**
 * Quet WCAG 2.0/2.1 AA (axe-core) cho cac trang workspace Organizer & Ops War Room
 * tren ca 2 giao dien sang va toi (bo sung khoang trong tu a11y.spec.ts).
 */

type Theme = "light" | "dark";
const THEMES: readonly Theme[] = ["light", "dark"];

async function applyTheme(page: Page, theme: Theme): Promise<void> {
  await page.emulateMedia({ colorScheme: theme, reducedMotion: "reduce" });
  await page.addInitScript(
    ({ t }) => {
      try {
        window.localStorage.setItem("eventflow-theme", t);
      } catch {
        /* storage bi chan: bo qua */
      }
    },
    { t: theme },
  );
}

async function prepareWorkspacePage(page: Page, theme: Theme): Promise<void> {
  await expect(page).toHaveTitle(/\S/);
  await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
  await waitForHydration(page.locator("#main"));
  await page.mouse.move(0, 0);
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
}

for (const theme of THEMES) {
  test.describe(`Workspace A11y (Organizer & Ops) — theme ${theme}`, () => {
    test.beforeEach(async ({ page }) => {
      await applyTheme(page, theme);
    });

    test(`organizer workspace (/events, /events/new, /sales) | ${theme}`, async ({ page, api }) => {
      await seedRoleSession(page, E2E_ORGANIZER_USER);
      api.on("GET", "/api/v1/events", { status: 200, json: [] });
      registerOrganizerSalesApi(api, EVENT_ID);

      await page.goto("/organizer/events");
      await expect(page.getByRole("heading", { level: 1, name: "Sự kiện của tôi" })).toBeVisible();
      await prepareWorkspacePage(page, theme);
      await expectNoSeriousA11yViolations(page, `/organizer/events | ${theme}`);

      await page.goto("/organizer/events/new");
      await expect(page.getByRole("heading", { level: 2, name: "Tạo sự kiện mới" })).toBeVisible();
      await prepareWorkspacePage(page, theme);
      await expectNoSeriousA11yViolations(page, `/organizer/events/new | ${theme}`);

      await page.goto(`/organizer/events/${EVENT_ID}/sales`);
      await expect(
        page.getByRole("heading", { level: 1, name: /Vietnam Tech Summit 2026/ }),
      ).toBeVisible();
      await expect(page.getByText("Tổng doanh thu")).toBeVisible();
      await prepareWorkspacePage(page, theme);
      await expectNoSeriousA11yViolations(page, `/organizer/events/${EVENT_ID}/sales | ${theme}`);
    });

    test(`ops war room (/ops/events, /ops/events/{id}) | ${theme}`, async ({ page, api }) => {
      await seedRoleSession(page, E2E_OPS_USER);
      registerOpsApi(api, EVENT_ID);

      await page.goto("/ops/events");
      await expect(page.getByRole("heading", { level: 1, name: "War room" })).toBeVisible();
      await expect(
        page.getByRole("link", { name: /Vietnam Tech Summit 2026/ }),
      ).toBeVisible();
      await prepareWorkspacePage(page, theme);
      await expectNoSeriousA11yViolations(page, `/ops/events | ${theme}`);

      await page.goto(`/ops/events/${EVENT_ID}`);
      await expect(
        page.getByRole("heading", { level: 1, name: /Vietnam Tech Summit 2026/ }),
      ).toBeVisible();
      await expect(page.getByText("4.210").first()).toBeVisible();
      await prepareWorkspacePage(page, theme);
      await expectNoSeriousA11yViolations(page, `/ops/events/${EVENT_ID} | ${theme}`);
    });
  });
}
