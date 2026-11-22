import { test, expect } from "@playwright/test";

test.describe("Mobile issue с FEFO", () => {
  test.beforeEach(async ({ page }) => {
    // Login как storekeeper
    await page.goto("/ru/login");
    await page.getByLabel("Email").fill("storekeeper@demo.local");
    await page.getByLabel("Password").fill("PENDING-SEED-CREDENTIALS");
    await page.getByRole("button", { name: /войти/i }).click();
    await expect(page).toHaveURL(/\/ru\/(dashboard|mobile)/);
  });

  test("скан товара → FEFO-превью → подтверждение списания с партиями", async ({ page, browserName }) => {
    test.skip(browserName !== "chromium", "Barcode API только в Chromium");

    await page.goto("/ru/mobile/scan");

    // Эмулируем скан (mock BarcodeDetector выдаёт код товара)
    await page.evaluate(() => {
      (window as any).BarcodeDetector = class {
        detect() {
          return Promise.resolve([{ rawValue: "SKU-TOMATO-001" }]);
        }
      };
    });

    // Экран списания
    await page.goto("/ru/mobile/issue");

    // Ввод количества в кг
    await page.getByLabel(/количество/i).fill("25");

    // FEFO-превью: партия с ближайшим сроком первой
    const fefoPanel = page.getByTestId("fefo-allocation-view");
    await expect(fefoPanel).toBeVisible();

    // Первая строка — критическая партия (seed: critical lot)
    await expect(fefoPanel.getByTestId("allocation-row").first()).toContainText(/critical|критич/i);

    // Диалог подтверждения содержит партии
    await page.getByRole("button", { name: /списать/i }).click();
    const confirmDialog = page.getByRole("dialog");
    await expect(confirmDialog).toContainText(/парти/i);
    await expect(confirmDialog.getByTestId("confirm-lot-count")).toHaveText(/\d+/);

    // Подтверждение
    await confirmDialog.getByRole("button", { name: /подтвердить/i }).click();

    // Toast об успехе
    await expect(page.getByTestId("toast-success")).toBeVisible({ timeout: 15_000 });
  });

  test("offline: мутация уходит в очередь, индикатор offline", async ({ page, context }) => {
    await page.goto("/ru/mobile/issue");
    await page.getByLabel(/количество/i).fill("10");

    // Рвём сеть
    await context.setOffline(true);
    await expect(page.getByTestId("offline-indicator")).toBeVisible();

    await page.getByRole("button", { name: /списать/i }).click();
    await expect(page.getByTestId("queued-mutation")).toBeVisible();

    // Восстанавливаем сеть → sync
    await context.setOffline(false);
    await expect(page.getByTestId("queued-mutation")).toBeHidden({ timeout: 15_000 });
  });
});