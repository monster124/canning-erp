import { test as base, expect } from "@playwright/test";

// Глобальная фикстура: подготовка тестовых данных через API
// (выполняется один раз перед suite)
const API = process.env.E2E_API_URL || "http://localhost:8080/api";

base.beforeAll(async () => {
  // Создание тестовых пользователей через admin-API
  // (superadmin-токен из env)
  const saToken = process.env.E2E_SUPERADMIN_TOKEN;
  // ... создание тенанта + пользователей (storekeeper, lockeduser,
  // newuser с must_change_password) — через /api/admin/users
});

export { base as test, expect };