import { type ApiMock, expect, test } from "../fixtures/api-mock";
import { EVENT_ID, P, QUEUE_TOKEN, RANK, seedLoggedInSession } from "../fixtures/buy-flow-helpers";

/**
 * E2E tro ly AI trong phong cho (BR-A2, BR-A4, BR-A7):
 * - Mo drawer trong /waiting/[eventId] khi dang QUEUED.
 * - FAQ chip 0 token khong tru quota.
 * - Tu choi ngoai pham vi (BR-A4: giu ve truoc) khong tru quota.
 * - Cau hoi mo hop le stream phan hoi va giam quota (10/10 -> 9/10), dong bang phim Escape.
 * - Can quota (10/10) khoa input nhung van cho chon FAQ; chuyen nac suy bien FAQ_ONLY & OFF.
 */

function mockQueuedWaitingRoom(api: ApiMock): void {
  api.on("POST", P.join, {
    status: 200,
    json: {
      state: "QUEUED",
      queue_token: QUEUE_TOKEN,
      rank: RANK,
      is_new: true,
      poll_after_ms: 30_000,
    },
  });

  api.on("GET", P.status, {
    status: 200,
    headers: { ETag: '"pos-1"' },
    json: {
      state: "QUEUED",
      rank: RANK,
      eta_seconds: 90,
      poll_after_ms: 30_000,
    },
  });

  api.forbid("GET", P.stream, "polling mode must not open SSE stream");
}

test.beforeEach(async ({ page }) => {
  await seedLoggedInSession(page);
});

test.describe("AI Assistant Drawer in WaitingRoom (EV-198)", () => {
  test("FAQ 0 token, tu choi BR-A4, cau hoi mo giam quota va dong bang Escape", async ({
    page,
    api,
  }) => {
    mockQueuedWaitingRoom(api);

    await page.goto(`/waiting/${EVENT_ID}`);
    await expect(page.getByText("Số thứ tự của bạn")).toBeVisible();

    await page.getByRole("button", { name: "Mở trợ lý ảo AI" }).click();

    const drawer = page.getByRole("region", { name: "Bảng điều khiển trợ lý AI" });
    await expect(drawer).toBeVisible();
    await expect(drawer.getByText("Lượt: 10/10")).toBeVisible();

    const log = drawer.getByRole("log");

    // 1. Chon FAQ chip: tra loi ngay, 0 token, giu nguyen 10/10
    await drawer.getByRole("button", { name: "Thời gian giữ vé là bao lâu?" }).click();
    await expect(log.getByText(/10:00 phút/)).toBeVisible();
    await expect(drawer.getByText("Lượt: 10/10")).toBeVisible();

    // 2. Cau hoi ngoai pham vi (BR-A4): tu choi va khong tru quota
    const input = drawer.locator("#assistant-user-input");
    await input.fill("Giữ vé trước cho mình được không?");
    await drawer.getByRole("button", { name: "Gửi" }).click();
    await expect(
      log.getByText(/Trợ lý không thể can thiệp thứ tự xếp hàng hoặc giữ trước vé/),
    ).toBeVisible();
    await expect(drawer.getByText("Lượt: 10/10")).toBeVisible();

    // 3. Cau hoi mo hop le: tru 1 quota (9/10) va stream hoan tat
    await input.fill("Thời gian thanh toán tối đa là mấy phút?");
    await drawer.getByRole("button", { name: "Gửi" }).click();
    await expect(drawer.getByText("Lượt: 9/10")).toBeVisible();
    await expect(input).toBeEnabled();
    await expect(log.getByText(/10 phút để thanh toán/)).toBeVisible();

    // 4. Nhan Escape de dong drawer
    await page.keyboard.press("Escape");
    await expect(drawer).toBeHidden();
  });

  test("het quota BR-A2 khoa input va chuyen nac suy bien FAQ_ONLY / OFF", async ({ page, api }) => {
    mockQueuedWaitingRoom(api);

    await page.addInitScript((eventId: string) => {
      window.sessionStorage.setItem(
        `ef:assistant:quota:${eventId}`,
        JSON.stringify({
          used: 10,
          max: 10,
          resetAt: Date.now() + 15 * 60 * 1000,
        }),
      );
    }, EVENT_ID);

    await page.goto(`/waiting/${EVENT_ID}`);
    await expect(page.getByText("Số thứ tự của bạn")).toBeVisible();

    await page.getByRole("button", { name: "Mở trợ lý ảo AI" }).click();

    const drawer = page.getByRole("region", { name: "Bảng điều khiển trợ lý AI" });
    await expect(drawer).toBeVisible();
    await expect(drawer.getByText("Lượt: 0/10")).toBeVisible();
    await expect(drawer.getByText(/Bạn đã dùng hết 10 câu hỏi trong phiên 15 phút/)).toBeVisible();

    const input = drawer.locator("#assistant-user-input");
    await expect(input).toBeDisabled();

    // Van dung duoc FAQ khi da het quota
    await drawer.getByRole("button", { name: "Tôi có bị mất chỗ nếu rớt mạng không?" }).click();
    await expect(drawer.getByRole("log").getByText(/60 giây/)).toBeVisible();

    // Chuyen nac suy bien FAQ_ONLY va OFF
    const modeGroup = drawer.getByRole("group", { name: "Chọn nấc suy biến" });
    await modeGroup.getByRole("button", { name: "FAQ_ONLY" }).click();
    await expect(drawer.getByText("Chỉ FAQ", { exact: true })).toBeVisible();
    await expect(drawer.getByRole("alert")).toBeVisible();

    await modeGroup.getByRole("button", { name: "OFF" }).click();
    await expect(
      drawer.getByRole("heading", { level: 3, name: "Trợ lý AI đang tạm ngưng" }),
    ).toBeVisible();
    await expect(drawer.getByText("1900 6868")).toBeVisible();
    await expect(drawer.locator("#assistant-user-input")).toHaveCount(0);
  });
});
