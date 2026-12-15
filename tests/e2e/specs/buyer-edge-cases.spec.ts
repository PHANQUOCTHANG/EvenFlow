import type { Page } from "@playwright/test";

import { expect, test } from "../fixtures/api-mock";
import {
  EVENT_ID,
  HOLD_ID,
  P,
  QUEUE_TOKEN,
  holdSelectedTickets,
  mockHoldCreated,
  seedLoggedInSession,
  selectAllAccessTimesTwo,
  waitForHydration,
} from "../fixtures/buy-flow-helpers";

/**
 * E2E cac tinh huong bien cua nguoi mua (BR-Q6, BR-Q7, BR-T5, AC-11):
 * - SOLD_OUT khi join hang doi -> hien man hinh het ve, khong poll status/SSE.
 * - EXPIRED trong hang doi -> hien thong bao het han + nut "Xếp hàng lại".
 * - Giu ve tra 422 /problems/per-identity-limit -> hien alert canh bao va chan thanh toan.
 * - Huy giu ve tu nguyen -> bam "Giữ lại" giu nguyen hold, bam xac nhan goi DELETE kem Idempotency-Key.
 */

async function seedQueueToken(page: Page, eventId: string = EVENT_ID, token: string = QUEUE_TOKEN) {
  await page.addInitScript(
    ({ id, value }) => {
      window.sessionStorage.setItem(`ef:queue:token:${id}`, value);
    },
    { id: eventId, value: token },
  );
}

test.beforeEach(async ({ page }) => {
  await seedLoggedInSession(page);
});

test.describe("Buyer edge cases (EV-198)", () => {
  test("join tra SOLD_OUT -> hien thong bao het ve, khong poll status", async ({ page, api }) => {
    api.on("POST", P.join, {
      status: 200,
      json: {
        state: "SOLD_OUT",
        queue_token: "",
        is_new: false,
        poll_after_ms: 30_000,
      },
    });
    api.forbid("GET", P.status, "SOLD_OUT on join must not poll /queue/status");
    api.forbid("GET", P.stream, "SOLD_OUT on join must not open SSE stream");

    await page.goto(`/waiting/${EVENT_ID}`);

    await expect(page.getByRole("heading", { level: 2, name: "Đã hết vé" })).toBeVisible();
    await expect(
      page.getByText("Không còn ai được đưa vào thanh toán cho đợt mở bán này."),
    ).toBeVisible();
    expect(page.url()).toContain(`/waiting/${EVENT_ID}`);
    expect(api.calls("POST", P.join)).toHaveLength(1);
  });

  test("status tra EXPIRED -> hien panel het han va nut Xếp hàng lại", async ({ page, api }) => {
    api.on("POST", P.join, {
      status: 200,
      json: {
        state: "QUEUED",
        queue_token: QUEUE_TOKEN,
        rank: 15,
        is_new: true,
        poll_after_ms: 30_000,
      },
    });
    api.on("GET", P.status, {
      status: 200,
      json: {
        state: "EXPIRED",
        poll_after_ms: 30_000,
      },
    });
    api.forbid("GET", P.stream, "polling mode must not open SSE stream");

    await page.goto(`/waiting/${EVENT_ID}`);

    await expect(page.getByRole("heading", { level: 2, name: "Suất mua đã hết hạn" })).toBeVisible();
    await expect(
      page.getByText("Bạn cần xếp hàng lại và sẽ không được ưu tiên so với người mới vào."),
    ).toBeVisible();
    await expect(page.getByRole("button", { name: "Xếp hàng lại" })).toBeVisible();
  });

  test("tao hold tra 422 /problems/per-identity-limit -> hien alert va chan thanh toan", async ({
    page,
    api,
  }) => {
    await seedQueueToken(page);
    api.on("POST", P.holds, {
      status: 422,
      contentType: "application/problem+json",
      json: {
        type: "/problems/per-identity-limit",
        title: "Unprocessable Entity",
        status: 422,
        detail: "Per-identity ticket limit exceeded",
      },
    });

    await page.goto(`/checkout/${EVENT_ID}`);
    await expect(page.getByRole("heading", { level: 1, name: /Chọn vé/ })).toBeVisible();
    await waitForHydration(page.getByRole("button", { name: /Tăng số lượng/ }).first());

    await selectAllAccessTimesTwo(page);
    await page.getByRole("button", { name: "Giữ vé và thanh toán" }).click();

    await expect(
      page.getByRole("alert").getByText("Bạn đã đạt giới hạn số vé cho sự kiện này."),
    ).toBeVisible();
    expect(api.calls("POST", P.holds)).toHaveLength(1);
    expect(page.url()).toContain(`/checkout/${EVENT_ID}`);
    await expect(page.getByRole("button", { name: "Tiếp tục thanh toán" })).toHaveCount(0);
  });

  test("huy giu ve tu nguyen: Giu lai giu hold, xac nhan goi DELETE kem Idempotency-Key", async ({
    page,
    api,
  }) => {
    await seedQueueToken(page);
    mockHoldCreated(api);
    const deletePath = `/v1/holds/${HOLD_ID}`;
    api.on("DELETE", deletePath, { status: 204, body: "" });

    await page.goto(`/checkout/${EVENT_ID}`);
    await expect(page.getByRole("heading", { level: 1, name: /Chọn vé/ })).toBeVisible();
    await waitForHydration(page.getByRole("button", { name: /Tăng số lượng/ }).first());

    await selectAllAccessTimesTwo(page);
    await holdSelectedTickets(page);

    // 1. Mo hop thoai va chon "Giu lai" -> khong goi DELETE
    await page.getByRole("button", { name: "Huỷ giữ vé" }).click();
    const dialog = page.getByRole("alertdialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("heading", { level: 2, name: "Huỷ giữ vé?" })).toBeVisible();

    await dialog.getByRole("button", { name: "Giữ lại" }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("button", { name: "Tiếp tục thanh toán" })).toBeVisible();
    expect(api.calls("DELETE", deletePath)).toHaveLength(0);

    // 2. Mo lai hop thoai va xac nhan huy -> DELETE /v1/holds/{HOLD_ID} + Idempotency-Key
    await page.getByRole("button", { name: "Huỷ giữ vé" }).click();
    await expect(dialog).toBeVisible();
    await dialog.getByRole("button", { name: "Huỷ giữ vé" }).click();

    await expect(dialog).toBeHidden();
    await expect(page.getByRole("button", { name: "Tiếp tục thanh toán" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Giữ vé và thanh toán" })).toBeVisible();

    const deletes = api.calls("DELETE", deletePath);
    expect(deletes).toHaveLength(1);
    expect(deletes[0].headers["idempotency-key"] ?? "").not.toBe("");
  });
});
