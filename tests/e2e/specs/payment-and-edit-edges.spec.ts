import { E2E_ORGANIZER_USER, expect, seedRoleSession, test } from "../fixtures/api-mock";
import {
  EVENT_ID,
  HOLD_ID,
  ORDER_ID,
  TIER_ID,
  TIER_NAME,
  seedLoggedInSession,
  waitForHydration,
} from "../fixtures/buy-flow-helpers";

/**
 * E2E ca bien thanh toan, ket qua don hang & BR-E3 (EV-167, EV-198):
 * - GET /v1/payments/methods 503 -> bam "Tải lại" tai lai Sandbox.
 * - GET /v1/payments/methods rong -> canh bao khong co cong thanh toan.
 * - /checkout/{id}/result voi don FAILED & CANCELLED.
 * - Organizer sua su kien ON_SALE: khoa thong tin chung, chan giam quota (BR-E3), cho phep tang quota.
 */

const PAYMENT_URL = `/checkout/${EVENT_ID}/payment?orderId=${ORDER_ID}&holdId=${HOLD_ID}&tierId=${TIER_ID}&quantity=2`;
const RESULT_URL = `/checkout/${EVENT_ID}/result?orderId=${ORDER_ID}`;

test.describe("Payment handoff, Order result & Organizer BR-E3 edges", () => {
  test("phuong thuc thanh toan 503 -> bam Tai lai tai lai duoc Sandbox", async ({ page, api }) => {
    await seedLoggedInSession(page);

    let attempts = 0;
    api.on("GET", "/v1/payments/methods", () => {
      attempts += 1;
      if (attempts === 1) {
        return {
          status: 503,
          contentType: "application/problem+json",
          json: {
            type: "/problems/unavailable",
            title: "Service Unavailable",
            status: 503,
            detail: "payment methods temporarily unavailable",
          },
        };
      }
      return {
        status: 200,
        json: {
          methods: [
            {
              code: "sandbox",
              name: "Sandbox",
              description: "Cổng thanh toán thử nghiệm",
              enabled: true,
              icon: "sandbox",
            },
          ],
        },
      };
    });

    await page.goto(PAYMENT_URL);
    await expect(page.getByText("Không tải được cổng thanh toán")).toBeVisible();
    const retryBtn = page.getByRole("button", { name: "Tải lại" });
    await expect(retryBtn).toBeVisible();
    await waitForHydration(retryBtn);

    await retryBtn.click();
    await expect(page.getByRole("radio", { name: /Sandbox/ })).toBeVisible();
    expect(api.calls("GET", "/v1/payments/methods")).toHaveLength(2);
  });

  test("phuong thuc thanh toan rong -> hien canh bao chua co cong thanh toan", async ({
    page,
    api,
  }) => {
    await seedLoggedInSession(page);
    api.on("GET", "/v1/payments/methods", {
      status: 200,
      json: { methods: [] },
    });

    await page.goto(PAYMENT_URL);
    await expect(page.getByText("Hiện chưa có cổng thanh toán nào đang mở.")).toBeVisible();
  });

  test("ket qua don FAILED va CANCELLED hien dung thong diep khoi phuc", async ({ page, api }) => {
    await seedLoggedInSession(page);

    let state: "FAILED" | "CANCELLED" = "FAILED";
    api.on("GET", `/v1/orders/${ORDER_ID}`, () => ({
      status: 200,
      json: {
        order_id: ORDER_ID,
        event_id: EVENT_ID,
        event_title: "Vietnam Tech Summit 2026 — Kỷ Nguyên AI & Cloud Scale",
        venue: "Trung tâm Hội nghị Quốc gia, Hà Nội",
        tier_name: TIER_NAME,
        quantity: 2,
        total_amount: 5_000_000,
        currency: "VND",
        status: state,
        hold_id: HOLD_ID,
        failure_reason: state === "FAILED" ? "Thẻ không đủ số dư" : undefined,
        items: [
          {
            ticket_type_id: TIER_ID,
            tier_name: TIER_NAME,
            quantity: 2,
            unit_cents: 2_500_000,
          },
        ],
      },
    }));

    await page.goto(RESULT_URL);
    await expect(page.getByText("Thanh toán không thành công")).toBeVisible();
    await expect(page.getByText("Thẻ không đủ số dư")).toBeVisible();
    await expect(page.getByRole("link", { name: "Thử thanh toán lại" })).toBeVisible();

    state = "CANCELLED";
    await page.reload();
    await expect(page.getByText("Đơn hàng đã được huỷ")).toBeVisible();
    await expect(page.getByRole("link", { name: "Về trang chủ" })).toBeVisible();
  });

  test("organizer sua su kien ON_SALE: chan giam quota (BR-E3), cho phep tang quota", async ({
    page,
    api,
  }) => {
    await seedRoleSession(page, E2E_ORGANIZER_USER);

    const tierPutPath = `/api/v1/events/${EVENT_ID}/tiers/${TIER_ID}`;
    api.on("GET", `/api/v1/events/${EVENT_ID}`, {
      status: 200,
      json: {
        id: EVENT_ID,
        organizer_id: E2E_ORGANIZER_USER.id,
        slug: "vietnam-tech-summit-2026",
        title: "Vietnam Tech Summit 2026",
        description: "Su kien dang mo ban",
        venue: "Trung tâm Hội nghị Quốc gia, Hà Nội",
        starts_at: "2027-06-15T19:00:00.000Z",
        sale_start_at: "2026-10-01T10:00:00.000Z",
        status: "ON_SALE",
        tiers: [
          {
            id: TIER_ID,
            name: TIER_NAME,
            price_cents: 2_500_000,
            quota: 100,
          },
        ],
      },
    });

    api.on("PUT", tierPutPath, {
      status: 200,
      json: {
        id: TIER_ID,
        name: TIER_NAME,
        price_cents: 2_500_000,
        quota: 150,
      },
    });

    await page.goto(`/organizer/events/${EVENT_ID}/edit`);
    await expect(page.getByRole("heading", { level: 2, name: /Tăng số lượng vé:/ })).toBeVisible();

    const quotaInput = page.locator(`#tier-quota-${TIER_ID}`);
    await waitForHydration(quotaInput);
    await expect(page.locator(`#tier-name-${TIER_ID}`)).toBeDisabled();

    // 1. Giam quota tu 100 -> 80 bi chan ngay o client (BR-E3), khong goi PUT
    await quotaInput.fill("80");
    await page.getByRole("button", { name: "Lưu số lượng vé" }).click();
    await expect(page.getByText(/cấm giảm số lượng vé/i)).toBeVisible();
    expect(api.calls("PUT", tierPutPath)).toHaveLength(0);

    // 2. Tang quota tu 100 -> 150 thanh cong qua PUT /tiers/{tierId}
    await quotaInput.fill("150");
    await page.getByRole("button", { name: "Lưu số lượng vé" }).click();
    await page.waitForURL(`**/organizer/events/${EVENT_ID}/review-status`);

    const updates = api.calls("PUT", tierPutPath);
    expect(updates).toHaveLength(1);
    expect(updates[0].body).toEqual({ new_quota: 150 });
    expect(updates[0].headers.authorization).toMatch(/^Bearer /);
  });
});
