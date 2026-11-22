import { test, expect } from "@playwright/test";

test.describe("Auth flow", () => {
  test("login → dashboard → logout", async ({ page }) => {
    // Login
    await page.goto("/ru/login");
    await page.getByLabel("Email").fill("admin@demo.local");
    await page.getByLabel("Password").fill("PENDING-SEED-CREDENTIALS");
    await page.getByRole("button", { name: /войти|sign in/i }).click();

    // Dashboard
    await expect(page).toHaveURL(/\/ru\/dashboard/);
    await expect(page.getByRole("heading", { name: /dashboard|панель/i })).toBeVisible();

    // Logout (в header)
    await page.getByRole("button", { name: /выйти|logout/i }).click();
    await expect(page).toHaveURL(/\/ru\/login/);
  });

  test("невалидные креды → ошибка", async ({ page }) => {
    await page.goto("/ru/login");
    await page.getByLabel("Email").fill("admin@demo.local");
    await page.getByLabel("Password").fill("wrong-password");
    await page.getByRole("button", { name: /войти|sign in/i }).click();
    await expect(page.getByText(/неверный|invalid/i)).toBeVisible();
  });

  test("защищённый роут без сессии → redirect на login", async ({ page }) => {
    await page.context().clearCookies();
    await page.goto("/ru/inventory/balances");
    await expect(page).toHaveURL(/\/ru\/login\?redirect=/);
  });
});