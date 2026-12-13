import type { Page } from "@playwright/test";

import { createGate, expect, test, type ApiMock } from "../fixtures/api-mock";
import {
  EVENT_ID,
  HOLD_ID,
  ORDER_ID,
  P,
  QUANTITY,
  QUEUE_TOKEN,
  RANK,
  TICKET_CODES,
  TIER_ID,
  TIER_NAME,
  TOTAL_TEXT,
  admitToCheckout,
  continueToPayment,
  fillRecipientAndPay,
  holdSelectedTickets,
  installDeterministicJitter,
  joinQueueFromEvent,
  mockHoldCreated,
  mockPaidOrder,
  mockPaymentRedirect,
  mockQueue,
  seedLoggedInSession,
  selectAllAccessTimesTwo,
  waitForHydration,
} from "../fixtures/buy-flow-helpers";

/**
 * EV-198 — cac tinh huong loi cua luong mua ve (G-1 .. G-8 trong docs/kiem-thu/test-cases-buy-flow.md §6),
 * tren web build production, backend gia lap theo hop dong HTTP that (fixtures/api-mock.ts).
 *
 * Ma loi gia lap theo dung backend: ticketing tra 403 kem /problems/queue-token-* (token het han / sai) hoac
 * 403 khong kem type (chua duoc admit); 422 kem /problems/per-identity-limit | /problems/quantity-not-allowed;
 * GET /v1/orders/{id} tra status da dich cho web (orderStatusForClient: PENDING|PAID|FAILED|EXPIRED|CANCELLED).
 *
 * Bang test case: TC-BF-16 .. TC-BF-29.
 */

test.beforeEach(async ({ page }) => {
  await installDeterministicJitter(page);
  await seedLoggedInSession(page);
});

const problem = (status: number, type: string | undefined, detail: string) => ({
  status,
  contentType: "application/problem+json",
  json: { ...(type ? { type } : {}), title: "Error", status, detail },
});

/** Hold 200 voi expires_at = luc nhan request + ttlMs. */
function mockHoldWithTtl(api: ApiMock, ttlMs: number) {
  api.on("POST", P.holds, () => ({
    status: 200,
    json: { order_id: ORDER_ID, hold_id: HOLD_ID, expires_at: new Date(Date.now() + ttlMs).toISOString() },
  }));
}

/** Xep hang -> duoc goi -> chon All-Access x2 (chua bam giu ve). */
async function reachCheckout(page: Page, api: ApiMock) {
  const admit = mockQueue(api);
  await joinQueueFromEvent(page, api);
  await admitToCheckout(page, admit);
  await selectAllAccessTimesTwo(page);
}

const summary = (page: Page) => page.getByRole("region", { name: "Tóm tắt đơn hàng" });
const holdButton = (page: Page) => page.getByRole("button", { name: "Giữ vé và thanh toán" });

/** Don tra ve tu GET /v1/orders/{id} voi status da dich cho web. */
function orderReply(status: string, extra: Record<string, unknown> = {}) {
  return {
    status: 200,
    json: {
      order_id: ORDER_ID,
      event_id: EVENT_ID,
      event_title: "Vietnam Tech Summit 2026 — Kỷ Nguyên AI & Cloud Scale",
      venue: "Trung tâm Hội nghị Quốc gia, Hà Nội",
      tier_name: TIER_NAME,
      quantity: QUANTITY,
      total_amount: 5_000_000,
      total_cents: 5_000_000,
      currency: "VND",
      status,
      hold_id: HOLD_ID,
      expires_at: "2026-10-13T03:10:00Z",
      created_at: "2026-10-13T02:55:00Z",
      items: [{ ticket_type_id: TIER_ID, tier_name: TIER_NAME, quantity: QUANTITY, unit_cents: 2_500_000 }],
      issued_tickets: [],
      ...extra,
    },
  };
}

/* ------------------------------------------------------------------ G-1 */
test.describe("G-1: het thoi gian giu ve truoc khi thanh toan", () => {
  test("TC-BF-16: het han tren trang chon ve -> bao het han, nut Chon lai ve dua ve trang thai ban dau", async ({ page, api }) => {
    mockHoldWithTtl(api, 3_000);
    api.forbid("POST", P.payments, "khong duoc thanh toan khi hold da het han");

    await reachCheckout(page, api);
    await holdSelectedTickets(page);

    const notice = summary(page).getByRole("alert").filter({ hasText: "Đã hết thời gian giữ vé" });
    await expect(notice).toBeVisible({ timeout: 15_000 });
    await expect(page.getByRole("button", { name: "Tiếp tục thanh toán" })).toHaveCount(0);

    await page.getByRole("button", { name: "Chọn lại vé" }).click();
    await expect(holdButton(page)).toBeEnabled();
    await expect(notice).toHaveCount(0);
  });

  test("TC-BF-17: het han khi dang o trang thanh toan -> khoa form, khong gui thanh toan", async ({ page, api }) => {
    mockHoldWithTtl(api, 8_000);
    api.forbid("POST", P.payments, "khong duoc thanh toan khi hold da het han");

    await reachCheckout(page, api);
    await holdSelectedTickets(page);
    await continueToPayment(page);

    const expired = page.getByRole("alert").filter({ hasText: "Đã hết thời gian giữ vé (BR-O2)" });
    await expect(expired).toBeVisible({ timeout: 15_000 });
    await expect(page.getByRole("button", { name: "Hết hạn giữ vé" })).toBeDisabled();
    await expect(page.getByLabel("Họ và tên người nhận")).toBeDisabled();
    await expect(expired.getByRole("link", { name: "Quay lại chọn vé" })).toHaveAttribute("href", `/checkout/${EVENT_ID}`);
  });

  test("TC-BF-18: server bao hold het han khi bam thanh toan (409) -> bao het han, o lai trang thanh toan", async ({ page, api }) => {
    mockHoldCreated(api);
    api.on("POST", P.payments, problem(409, "/problems/hold-expired", "hold da het han"));

    await reachCheckout(page, api);
    await holdSelectedTickets(page);
    await continueToPayment(page);

    await waitForHydration(page.locator("#payment-form"));
    await page.getByLabel("Họ và tên người nhận").fill("Nguyễn Văn E2E");
    await page.getByLabel("Email nhận vé điện tử").fill("e2e@example.com");
    await page.getByLabel("Số điện thoại liên hệ").fill("0901234567");
    await page.getByRole("button", { name: `Thanh toán ${TOTAL_TEXT}` }).click();

    await expect(page.getByRole("alert").filter({ hasText: "Đã hết thời gian giữ vé (BR-O2)" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Hết hạn giữ vé" })).toBeDisabled();
    expect(new URL(page.url()).pathname).toBe(`/checkout/${EVENT_ID}/payment`);
    expect(api.calls("POST", P.payments)).toHaveLength(1);
  });
});

/* ------------------------------------------------------------------ G-2 */
test.describe("G-2: thanh toan that bai / don bi huy", () => {
  async function payAndLand(page: Page, api: ApiMock) {
    mockHoldCreated(api);
    mockPaymentRedirect(api);
    api.forbid("POST", `/v1/orders/${ORDER_ID}/issue-tickets`, "khong duoc phat ve cho don chua thanh toan");
    await reachCheckout(page, api);
    await holdSelectedTickets(page);
    await continueToPayment(page);
    await fillRecipientAndPay(page);
  }

  test("TC-BF-19: cong bao that bai -> trang ket qua bao that bai, kem ly do, thu lai dung don, khong co ve", async ({ page, api }) => {
    api.on("GET", P.order, orderReply("FAILED", { failure_reason: "Ngân hàng từ chối giao dịch (mã 51)." }));
    await payAndLand(page, api);

    const failed = page.getByRole("alert").filter({ hasText: "Thanh toán không thành công" });
    await expect(failed).toBeVisible();
    await expect(failed).toContainText("Ngân hàng từ chối giao dịch (mã 51).");
    await expect(page.getByText("Đã thanh toán thành công")).toHaveCount(0);
    await expect(page.getByRole("region", { name: "Danh sách vé điện tử" })).toHaveCount(0);

    const retry = page.getByRole("link", { name: "Thử thanh toán lại" });
    const href = new URL((await retry.getAttribute("href")) ?? "", "http://x");
    expect(href.pathname).toBe(`/checkout/${EVENT_ID}/payment`);
    expect(Object.fromEntries(href.searchParams)).toEqual({
      orderId: ORDER_ID,
      holdId: HOLD_ID,
      tierId: TIER_ID,
      quantity: String(QUANTITY),
    });
  });

  for (const [status, title, link] of [
    ["EXPIRED", "Phiên giữ vé đã hết hạn (BR-O2)", "Quay lại chọn vé"],
    ["CANCELLED", "Đơn hàng đã được huỷ", "Về trang chủ"],
  ] as const) {
    test(`TC-BF-20 (${status}): don ${status} -> thong bao rieng, khong bao da thanh toan, khong co ve`, async ({ page, api }) => {
      api.on("GET", P.order, orderReply(status));
      await payAndLand(page, api);

      await expect(page.getByRole("alert").filter({ hasText: title })).toBeVisible();
      await expect(page.getByRole("link", { name: link })).toBeVisible();
      await expect(page.getByText("Đã thanh toán thành công")).toHaveCount(0);
      await expect(page.getByRole("region", { name: "Danh sách vé điện tử" })).toHaveCount(0);
    });
  }
});

/* ------------------------------------------------------------------ G-3 */
test.describe("G-3: giu ve khi chua duoc goi luot", () => {
  test("TC-BF-21: vao thang trang chon ve khi chua xep hang -> chan ngay o trinh duyet, khong goi giu ve", async ({ page, api }) => {
    api.forbid("POST", P.holds, "khong co queue token thi khong duoc goi giu ve");

    await page.goto(`/checkout/${EVENT_ID}`);
    const increase = page.getByRole("button", { name: `Tăng số lượng ${TIER_NAME}` });
    await waitForHydration(increase);
    await selectAllAccessTimesTwo(page);
    await holdButton(page).click();

    const banner = page.getByRole("alert").filter({ hasText: "Chưa được cấp quyền mua vé" });
    await expect(banner).toBeVisible();
    await expect(banner.getByRole("link", { name: "Quay lại phòng chờ" })).toHaveAttribute("href", `/waiting/${EVENT_ID}`);
    await expect(page.getByRole("button", { name: "Tiếp tục thanh toán" })).toHaveCount(0);
  });

  test("TC-BF-22: server tra 403 (chua duoc admit) -> banner quay lai phong cho", async ({ page, api }) => {
    api.on("POST", P.holds, problem(403, undefined, "ban chua duoc vao mua ve, vui long quay lai phong cho"));
    api.forbid("POST", P.payments, "khong duoc thanh toan khi hold that bai");

    await reachCheckout(page, api);
    await holdButton(page).click();

    const banner = page.getByRole("alert").filter({ hasText: "Chưa được cấp quyền mua vé" });
    await expect(banner).toBeVisible();
    await expect(banner.getByRole("link", { name: "Quay lại phòng chờ" })).toHaveAttribute("href", `/waiting/${EVENT_ID}`);
    expect(api.calls("POST", P.holds)).toHaveLength(1);
  });

  test("TC-BF-23: queue token het han (403 /problems/queue-token-expired) -> xoa token, dua ve phong cho", async ({ page, api }) => {
    api.on("POST", P.holds, problem(403, "/problems/queue-token-expired", "queue token da het han"));

    await reachCheckout(page, api);
    expect(await page.evaluate(() => JSON.stringify(sessionStorage))).toContain(QUEUE_TOKEN);
    await holdButton(page).click();

    const link = page.getByRole("link", { name: /phòng chờ/i }).first();
    await expect(link).toHaveAttribute("href", `/waiting/${EVENT_ID}`);
    // Token cu phai bi xoa de phong cho cap token moi (khong dung lai token het han).
    await expect.poll(() => page.evaluate(() => JSON.stringify(sessionStorage))).not.toContain(QUEUE_TOKEN);
  });
});

/* ------------------------------------------------------------------ G-4 */
test.describe("G-4: vuot gioi han so ve (422)", () => {
  for (const [type, message] of [
    ["/problems/per-identity-limit", "Bạn đã đạt giới hạn số vé cho sự kiện này."],
    ["/problems/quantity-not-allowed", "Số lượng vé bạn chọn vượt quá giới hạn cho một đơn."],
  ] as const) {
    test(`TC-BF-24 (${type.split("/").pop()}): bao dung ly do, cho chon lai, khong sang thanh toan`, async ({ page, api }) => {
      api.on("POST", P.holds, problem(422, type, "vuot gioi han"));
      api.forbid("POST", P.payments, "khong duoc thanh toan khi hold that bai");

      await reachCheckout(page, api);
      await holdButton(page).click();

      await expect(page.getByText(message)).toBeVisible();
      await expect(holdButton(page)).toBeEnabled();
      await expect(page.getByRole("button", { name: "Tiếp tục thanh toán" })).toHaveCount(0);
    });
  }

  test("TC-BF-25: khong chon duoc qua max_per_order (4) tren giao dien", async ({ page, api }) => {
    await reachCheckout(page, api);
    const increase = page.getByRole("button", { name: `Tăng số lượng ${TIER_NAME}` });
    await increase.click();
    await increase.click();
    await expect(page.getByRole("status", { name: `Số lượng ${TIER_NAME}` })).toHaveText("4");
    await expect(increase).toBeDisabled();
  });
});

/* ------------------------------------------------------------------ G-5, G-6 */
test.describe("G-5, G-6: ket qua khong ro va bam nhieu lan (BR-O5)", () => {
  test("TC-BF-26: giu ve tra 503 -> trang thai chua xac dinh; tai lai trang, giu lai dung CUNG Idempotency-Key", async ({ page, api }) => {
    let holdCalls = 0;
    api.on("POST", P.holds, () => {
      holdCalls += 1;
      if (holdCalls === 1) return problem(503, undefined, "he thong ban");
      return {
        status: 200,
        json: { order_id: ORDER_ID, hold_id: HOLD_ID, expires_at: new Date(Date.now() + 10 * 60_000).toISOString() },
      };
    });

    await reachCheckout(page, api);
    await holdButton(page).click();

    await expect(summary(page).getByRole("alert").filter({ hasText: "Chưa xác định được kết quả" })).toBeVisible();
    // Khong moi bam lai (co the tao hold trung).
    await expect(holdButton(page)).toHaveCount(0);

    await page.reload();
    await waitForHydration(page.getByRole("button", { name: `Tăng số lượng ${TIER_NAME}` }));
    await selectAllAccessTimesTwo(page);
    await holdSelectedTickets(page);

    const holds = api.calls("POST", P.holds);
    expect(holds).toHaveLength(2);
    expect(holds[0].headers["idempotency-key"]).toBeTruthy();
    expect(holds[1].headers["idempotency-key"], "gui lai sau ket qua khong ro phai dung lai khoa cu").toBe(
      holds[0].headers["idempotency-key"],
    );
  });

  test("TC-BF-27: bam dup nut giu ve va nut thanh toan -> moi loai chi mot request", async ({ page, api }) => {
    const holdGate = createGate();
    api.on("POST", P.holds, async () => {
      await holdGate.wait();
      return {
        status: 200,
        json: { order_id: ORDER_ID, hold_id: HOLD_ID, expires_at: new Date(Date.now() + 10 * 60_000).toISOString() },
      };
    });
    const payGate = createGate();
    api.on("POST", P.payments, async (req) => {
      await payGate.wait();
      const body = (req.body ?? {}) as { return_url?: string };
      return {
        status: 200,
        json: {
          payment_id: "pay-e2e-0001",
          order_id: ORDER_ID,
          status: "PENDING",
          redirect_url: `${body.return_url}${body.return_url?.includes("?") ? "&" : "?"}e2e=paid-ok`,
        },
      };
    });
    mockPaidOrder(api);

    await reachCheckout(page, api);
    await holdButton(page).dblclick();
    holdGate.open();
    await expect(page.getByRole("button", { name: "Tiếp tục thanh toán" })).toBeVisible();
    expect(api.calls("POST", P.holds)).toHaveLength(1);

    await continueToPayment(page);
    await waitForHydration(page.locator("#payment-form"));
    await page.getByLabel("Họ và tên người nhận").fill("Nguyễn Văn E2E");
    await page.getByLabel("Email nhận vé điện tử").fill("e2e@example.com");
    await page.getByLabel("Số điện thoại liên hệ").fill("0901234567");
    await page.getByRole("button", { name: `Thanh toán ${TOTAL_TEXT}` }).dblclick();
    payGate.open();
    await page.waitForURL(`**/checkout/${EVENT_ID}/result?**`);
    // Cho trang ket qua tai xong (don PAID -> dung poll) truoc khi ket thuc test: neu khong, request cua
    // trang con dang bay luc teardown go route se roi vao stub :8080 (khong co CORS) va bi ghi vi pham.
    await expect(page.getByText("Đã thanh toán thành công")).toBeVisible();
    const tickets = page.getByRole("region", { name: "Danh sách vé điện tử" });
    for (const code of TICKET_CODES) {
      await expect(tickets.locator(`[data-qr-payload="QR-${code}"][data-qr-state="ready"] svg`)).toBeVisible();
    }
    expect(api.calls("POST", P.payments)).toHaveLength(1);
  });
});

/* ------------------------------------------------------------------ G-7 */
test.describe("G-7: hang doi ket thuc khong vao duoc checkout", () => {
  for (const [state, title] of [
    ["EXPIRED", "Suất mua đã hết hạn"],
    ["DROPPED", "Chỗ của bạn đã được trả lại"],
  ] as const) {
    test(`TC-BF-28 (${state}): thong diep rieng, khong vao checkout, Xep hang lai vao lai hang tu dau`, async ({ page, api }) => {
      // Nhu waitingroom that: sau khi roi vao trang thai ket thuc, status tra mai trang thai do cho toi khi
      // khach vao lai hang (join moi).
      let joins = 0;
      let statusSinceJoin = 0;
      api.on("POST", P.join, () => {
        joins += 1;
        statusSinceJoin = 0;
        return {
          status: 200,
          json: { state: "QUEUED", queue_token: `${QUEUE_TOKEN}-${joins}`, rank: RANK, is_new: true, poll_after_ms: 3500 },
        };
      });
      api.on("GET", P.status, () => {
        statusSinceJoin += 1;
        const s = joins === 1 && statusSinceJoin > 1 ? state : "QUEUED";
        return { status: 200, json: { state: s, rank: s === "QUEUED" ? RANK : -1, eta_seconds: 90, poll_after_ms: 3500 } };
      });
      api.forbid("GET", P.stream, "test chon polling");
      api.forbid("POST", P.holds, "khong duoc giu ve khi suat mua da ket thuc");

      await joinQueueFromEvent(page, api);
      await expect(page.getByRole("heading", { name: title })).toBeVisible({ timeout: 15_000 });
      expect(new URL(page.url()).pathname).toBe(`/waiting/${EVENT_ID}`);

      await page.getByRole("button", { name: "Xếp hàng lại" }).click();
      await expect(page.getByText("Số thứ tự của bạn")).toBeVisible();
      expect(api.calls("POST", P.join)).toHaveLength(2);
    });
  }

  test("TC-BF-28 (SOLD_OUT): join bao het ve -> thong diep het ve, khong poll, khong vao checkout", async ({ page, api }) => {
    api.on("POST", P.join, {
      status: 200,
      json: { state: "SOLD_OUT", queue_token: "", rank: -1, is_new: false, poll_after_ms: 30000 },
    });
    api.forbid("GET", P.status, "het ve thi khong poll");
    api.forbid("GET", P.stream, "het ve thi khong mo stream");

    await page.goto(`/events/vietnam-tech-summit-2026`);
    const join = page.getByRole("button", { name: "Vào phòng chờ mua vé" });
    await waitForHydration(join);
    await join.click();
    await page.waitForURL(`**/waiting/${EVENT_ID}`);

    await expect(page.getByText("Không còn ai được đưa vào thanh toán cho đợt mở bán này.")).toBeVisible();
    expect(new URL(page.url()).pathname).toBe(`/waiting/${EVENT_ID}`);
  });
});

/* ------------------------------------------------------------------ G-8 */
test.describe("G-8: doi gio may khach khong keo dai duoc thoi gian giu", () => {
  /** So giay con lai tren dong ho giu ve (mm:ss) trong tom tat don hang. */
  async function holdSecondsLeft(page: Page): Promise<number> {
    const text = await summary(page).getByText(/^\d{1,2}:\d{2}$/).first().innerText();
    const [m, s] = text.split(":").map(Number);
    return m * 60 + s;
  }

  test("TC-BF-29: may khach lech gio luc mo trang, roi bi chinh lui 5 phut khi dang giu -> dong ho van theo gio server", async ({ page, api }) => {
    // May khach cham 30 phut so voi server ngay tu dau.
    await page.clock.install({ time: new Date(Date.now() - 30 * 60_000) });
    mockHoldCreated(api); // expires_at = gio server + 10 phut

    await reachCheckout(page, api);
    await holdSelectedTickets(page);

    // (a) Lech san luc mo trang: offset tu /api/time bu lai -> ~10:00, khong phai ~40:00.
    await expect.poll(() => holdSecondsLeft(page)).toBeLessThanOrEqual(600);
    expect(await holdSecondsLeft(page)).toBeGreaterThan(540);

    // (b) Khach chinh lui gio may 5 phut khi dang giu ve: dong ho khong duoc tang len.
    const before = await holdSecondsLeft(page);
    await page.clock.setSystemTime(new Date(Date.now() - 35 * 60_000));
    // Cho dong ho tren trang dem them vai nhip (TICK 250 ms) roi moi doc lai.
    await page.evaluate(() => new Promise((r) => setTimeout(r, 1_500)));
    const after = await holdSecondsLeft(page);
    expect(after, `dong ho giu ve tang tu ${before}s len ${after}s sau khi chinh lui gio may`).toBeLessThanOrEqual(before);
  });
});
