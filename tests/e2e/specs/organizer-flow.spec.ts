import { E2E_ORGANIZER_USER, expect, seedRoleSession, test } from "../fixtures/api-mock";
import { waitForHydration } from "../fixtures/buy-flow-helpers";

/**
 * E2E luong Ban to chuc (Organizer Event Creation & Review Submission):
 * - Tao su kien qua EventWizard 4 buoc -> POST /events -> POST /tiers -> POST /submit -> review-status.
 * - Loi tao hang ve sau khi da tao ban nhap -> khoa nut luu, hien link sua ban nhap (AC-21).
 * - Danh sach su kien Organizer (/organizer/events) tai du lieu va hoat dong dung.
 */

const NEW_EVENT_ID = "7a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d";
const NEW_TIER_ID = "8b2c3d4e-5f6a-4b7c-9d8e-0f1a2b3c4d5e";

function wireEvent(
  status: string,
  overrides: Partial<{
    id: string;
    slug: string;
    title: string;
    venue: string;
    description: string;
    tiers: Array<{ id: string; name: string; price_cents: number; quota: number }>;
  }> = {},
) {
  return {
    id: overrides.id ?? NEW_EVENT_ID,
    organizer_id: E2E_ORGANIZER_USER.id,
    slug: overrides.slug ?? "eventflow-concert-2026",
    title: overrides.title ?? "EventFlow Concert 2026",
    description: overrides.description ?? "Đêm nhạc công nghệ EventFlow",
    venue: overrides.venue ?? "Nhà thi đấu Quân khu 7",
    starts_at: "2027-06-15T19:00:00.000Z",
    sale_start_at: "2027-06-01T10:00:00.000Z",
    status,
    tiers: overrides.tiers ?? [],
    created_at: "2026-12-15T10:00:00.000Z",
    updated_at: "2026-12-15T10:00:00.000Z",
  };
}

test.beforeEach(async ({ page }) => {
  await seedRoleSession(page, E2E_ORGANIZER_USER);
});

test.describe("Organizer Event Flow (EV-186, EV-198)", () => {
  test("tao su kien 4 buoc -> them hang ve -> gui kiem duyet -> trang review-status", async ({
    page,
    api,
  }) => {
    const tier = {
      id: NEW_TIER_ID,
      name: "Vé Tiêu Chuẩn (Standard)",
      price_cents: 500000,
      quota: 1000,
    };

    api.on("POST", "/api/v1/events", {
      status: 201,
      json: wireEvent("DRAFT"),
    });
    api.on("POST", `/api/v1/events/${NEW_EVENT_ID}/tiers`, {
      status: 201,
      json: tier,
    });
    api.on("POST", `/api/v1/events/${NEW_EVENT_ID}/submit`, {
      status: 200,
      json: wireEvent("PENDING_REVIEW"),
    });
    api.on("GET", `/api/v1/events/${NEW_EVENT_ID}`, {
      status: 200,
      json: wireEvent("PENDING_REVIEW", { tiers: [tier] }),
    });

    await page.goto("/organizer/events/new");
    const titleInput = page.locator("#event-title");
    await expect(titleInput).toBeVisible();
    await waitForHydration(titleInput);

    // Buoc 1: Thong tin co ban
    await titleInput.fill("EventFlow Concert 2026");
    await page.locator("#event-venue").fill("Nhà thi đấu Quân khu 7");
    await page.locator("#event-description").fill("Đêm nhạc công nghệ EventFlow");
    await page.getByRole("button", { name: "Tiếp tục →" }).click();

    // Buoc 2: Hang ve & Quota
    await expect(page.getByRole("heading", { level: 3, name: "Danh sách hạng vé" })).toBeVisible();
    await page.getByRole("button", { name: "Tiếp tục →" }).click();

    // Buoc 3: Lich mo ban
    await expect(
      page.getByRole("heading", { level: 3, name: "Thời điểm mở bán (T0)" }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Tiếp tục →" }).click();

    // Buoc 4: Xem lai & gui duyet
    await expect(
      page.getByRole("heading", { level: 3, name: "Xác nhận thông tin sự kiện" }),
    ).toBeVisible();
    await page.getByRole("button", { name: /Gửi kiểm duyệt/ }).click();

    await page.waitForURL(`**/organizer/events/${NEW_EVENT_ID}/review-status`);
    await expect(page.getByText("EventFlow Concert 2026").first()).toBeVisible();

    const createCalls = api.calls("POST", "/api/v1/events");
    const tierCalls = api.calls("POST", `/api/v1/events/${NEW_EVENT_ID}/tiers`);
    const submitCalls = api.calls("POST", `/api/v1/events/${NEW_EVENT_ID}/submit`);
    expect(createCalls).toHaveLength(1);
    expect(tierCalls).toHaveLength(1);
    expect(submitCalls).toHaveLength(1);
    for (const call of [...createCalls, ...tierCalls, ...submitCalls]) {
      expect(call.headers.authorization).toMatch(/^Bearer /);
    }
  });

  test("loi tao hang ve sau khi da tao ban nhap -> khoa submit lai va link sua ban nhap (AC-21)", async ({
    page,
    api,
  }) => {
    api.on("POST", "/api/v1/events", {
      status: 201,
      json: wireEvent("DRAFT"),
    });
    api.on("POST", `/api/v1/events/${NEW_EVENT_ID}/tiers`, {
      status: 500,
      contentType: "application/problem+json",
      json: {
        type: "/problems/internal",
        title: "Internal Server Error",
        status: 500,
        detail: "tier storage unavailable",
      },
    });

    await page.goto("/organizer/events/new");
    const titleInput = page.locator("#event-title");
    await waitForHydration(titleInput);

    await titleInput.fill("EventFlow Concert 2026");
    await page.locator("#event-venue").fill("Nhà thi đấu Quân khu 7");
    await page.getByRole("button", { name: "Tiếp tục →" }).click();
    await page.getByRole("button", { name: "Tiếp tục →" }).click();
    await page.getByRole("button", { name: "Tiếp tục →" }).click();

    await page.getByRole("button", { name: "Lưu nháp" }).click();

    await expect(page.getByText("Đã tạo bản nháp nhưng bước tạo hạng vé thất bại")).toBeVisible();
    const draftLink = page.getByRole("link", { name: "Mở bản nháp đã lưu để hoàn tất" });
    await expect(draftLink).toBeVisible();
    await expect(draftLink).toHaveAttribute("href", `/organizer/events/${NEW_EVENT_ID}/edit`);

    await expect(page.getByRole("button", { name: "Lưu nháp" })).toBeDisabled();
    expect(api.calls("POST", "/api/v1/events")).toHaveLength(1);
  });

  test("danh sach su kien organizer hien thi du lieu va mang Bearer token", async ({ page, api }) => {
    api.on("GET", "/api/v1/events", {
      status: 200,
      json: [wireEvent("DRAFT")],
    });

    await page.goto("/organizer/events");
    await expect(page.getByRole("heading", { level: 1, name: "Sự kiện của tôi" })).toBeVisible();
    await expect(page.getByText("EventFlow Concert 2026").first()).toBeVisible();

    const listCalls = api.calls("GET", "/api/v1/events");
    expect(listCalls.length).toBeGreaterThanOrEqual(1);
    expect(listCalls[0].headers.authorization).toMatch(/^Bearer /);
  });
});
