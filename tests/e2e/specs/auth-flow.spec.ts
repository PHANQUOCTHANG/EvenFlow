import { expect, test } from "../fixtures/api-mock";
import { seedLoggedInSession, waitForHydration } from "../fixtures/buy-flow-helpers";

/**
 * E2E luong xac thuc & phan quyen (Auth + RBAC):
 * - Dang nhap thanh cong -> luu phien + dieu huong /events.
 * - Dang nhap bi rate-limit 429 -> thong bao canh bao + khoa form.
 * - Dang ky email 2 buoc (request OTP -> verify OTP -> auto-login -> man hinh thanh cong).
 * - Quen mat khau 2 buoc (request OTP -> reset password -> man hinh thanh cong).
 * - RoleGuard chan truy cap /ops/events khi chua dang nhap (/auth/sign-in) hoac sai role (/unauthorized).
 */

test.beforeEach(async ({ page }) => {
  await page.route("https://accounts.google.com/**", async (route) => {
    if (route.request().url().includes("/gsi/client")) {
      await route.fulfill({ status: 200, contentType: "application/javascript", body: "" });
      return;
    }
    await route.abort();
  });
});

test.describe("Auth flow & RBAC guards (EV-198)", () => {
  test("dang nhap thanh cong luu token va chuyen toi /events", async ({ page, api }) => {
    await page.goto("/auth/sign-in");
    const identifierInput = page.locator("#login-identifier");
    await expect(identifierInput).toBeVisible();
    await waitForHydration(identifierInput);

    await identifierInput.fill("e2e@example.com");
    await page.locator("#login-password").fill("SecurePass123!");
    await page.getByRole("button", { name: "Đăng nhập" }).click();

    await page.waitForURL((url) => url.pathname === "/events");

    const loginCalls = api.calls("POST", "/api/v1/auth/login");
    expect(loginCalls).toHaveLength(1);
    const body = loginCalls[0].body as Record<string, unknown>;
    expect(body.identifier).toBe("e2e@example.com");
    expect(body.password).toBe("SecurePass123!");
    expect(typeof body.device_fingerprint).toBe("string");
    expect((body.device_fingerprint as string).length).toBeGreaterThan(0);

    const token = await page.evaluate(() => window.localStorage.getItem("ef_token"));
    expect(token).toBeTruthy();
  });

  test("dang nhap tra 429 rate-limit -> hien canh bao va khoa form", async ({ page, api }) => {
    api.on("POST", "/api/v1/auth/login", {
      status: 429,
      contentType: "application/problem+json",
      json: {
        type: "/problems/rate-limited",
        title: "Too Many Requests",
        status: 429,
        detail: "Too many login attempts",
      },
    });

    await page.goto("/auth/sign-in");
    const identifierInput = page.locator("#login-identifier");
    await waitForHydration(identifierInput);

    await identifierInput.fill("e2e@example.com");
    await page.locator("#login-password").fill("WrongPass123!");
    await page.getByRole("button", { name: "Đăng nhập" }).click();

    await expect(page.getByText("Giới hạn đăng nhập")).toBeVisible();
    await expect(identifierInput).toBeDisabled();
    await expect(page.locator("#login-password")).toBeDisabled();
    await expect(page.locator('button[type="submit"]')).toBeDisabled();
  });

  test("dang ky email 2 buoc (request OTP -> verify OTP -> thanh cong)", async ({ page, api }) => {
    api.on("POST", "/api/v1/auth/register/request-otp", {
      status: 200,
      json: { message: "OTP sent" },
    });
    api.on("POST", "/api/v1/auth/register/verify", {
      status: 201,
      json: { id: "new-buyer-id" },
    });

    await page.goto("/auth/sign-up");
    const identifierInput = page.locator("#register-identifier");
    await expect(identifierInput).toBeVisible();
    await waitForHydration(identifierInput);

    await identifierInput.fill("newbuyer@example.com");
    await page.locator("#register-password").fill("StrongPass123!");
    await page.locator("#register-confirm").fill("StrongPass123!");
    await page.locator("#register-terms").check();
    await page.getByRole("button", { name: "Tiếp tục" }).click();

    await expect(page.getByRole("heading", { level: 1, name: "Xác thực OTP" })).toBeVisible();

    const otpInputs = page.locator('input[inputmode="numeric"]');
    await expect(otpInputs).toHaveCount(6);
    const digits = ["1", "2", "3", "4", "5", "6"];
    for (let i = 0; i < digits.length; i += 1) {
      await otpInputs.nth(i).fill(digits[i]);
    }

    await page.getByRole("button", { name: "Xác nhận tài khoản" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Xác thực thành công!" })).toBeVisible();

    expect(api.calls("POST", "/api/v1/auth/register/request-otp")).toHaveLength(1);
    const verifyCalls = api.calls("POST", "/api/v1/auth/register/verify");
    expect(verifyCalls).toHaveLength(1);
    expect(verifyCalls[0].body).toEqual({
      identifier: "newbuyer@example.com",
      password: "StrongPass123!",
      otp: "123456",
    });
    expect(api.calls("POST", "/api/v1/auth/login")).toHaveLength(1);
  });

  test("quen mat khau 2 buoc (request OTP -> reset -> thanh cong)", async ({ page, api }) => {
    api.on("POST", "/api/v1/auth/forgot-password/request-otp", {
      status: 200,
      json: { message: "OTP sent" },
    });
    api.on("POST", "/api/v1/auth/forgot-password/reset", {
      status: 200,
      json: { message: "Password updated" },
    });

    await page.goto("/auth/forgot-password");
    const identifierInput = page.locator("#req-identifier");
    await expect(identifierInput).toBeVisible();
    await waitForHydration(identifierInput);

    await identifierInput.fill("buyer@example.com");
    await page.getByRole("button", { name: "Gửi mã OTP" }).click();

    await expect(page.getByRole("heading", { level: 1, name: "Tạo mật khẩu mới" })).toBeVisible();

    const otpInputs = page.locator('input[inputmode="numeric"]');
    await expect(otpInputs).toHaveCount(6);
    const digits = ["6", "5", "4", "3", "2", "1"];
    for (let i = 0; i < digits.length; i += 1) {
      await otpInputs.nth(i).fill(digits[i]);
    }

    await page.locator("#reset-password").fill("NewSecret123!");
    await page.locator("#reset-confirm").fill("NewSecret123!");
    await page.getByRole("button", { name: "Cập nhật mật khẩu" }).click();

    await expect(page.getByRole("heading", { level: 1, name: "Thành công!" })).toBeVisible();

    expect(api.calls("POST", "/api/v1/auth/forgot-password/request-otp")).toHaveLength(1);
    const resetCalls = api.calls("POST", "/api/v1/auth/forgot-password/reset");
    expect(resetCalls).toHaveLength(1);
    expect(resetCalls[0].body).toEqual({
      identifier: "buyer@example.com",
      otp: "654321",
      newPassword: "NewSecret123!",
    });
  });

  test("chua dang nhap vao /ops/events bi chuyen ve /auth/sign-in", async ({ page }) => {
    await page.goto("/ops/events");
    await page.waitForURL(/\/auth\/sign-in\?redirect=%2Fops%2Fevents/);
    await expect(page.getByRole("heading", { level: 1, name: "Đăng nhập" })).toBeVisible();
  });

  test("tai khoan buyer vao /ops/events bi chuyen ve /unauthorized 403", async ({ page }) => {
    await seedLoggedInSession(page);
    await page.goto("/ops/events");
    await page.waitForURL("**/unauthorized");
    await expect(
      page.getByRole("heading", { level: 1, name: "403 - Quyền truy cập bị từ chối" }),
    ).toBeVisible();
    await expect(page.getByText("(vai trò: buyer)")).toBeVisible();
  });
});
