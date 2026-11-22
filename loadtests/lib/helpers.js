// ================================================================
// Общие хелперы k6-сценариев.
//
// Аутентификация: пул токенов (N пользователей) — НЕ логин на
// каждую итерацию (иначе rate limiter login 10/мин/IP|email
// забьётся и исказит метрики). Токены обновляются при 401.
// ================================================================

import http from "k6/http";
import { check, sleep } from "k6";

const BASE_URL = __ENV.BASE_URL || "http://localhost:8080/api";
const TENANT_HOST = __ENV.TENANT_HOST || "demo.localhost:8080"; // поддомен тенанта

// Пул пользователей (demo-seed, Шаг 13)
const USERS = [
  { email: "admin@demo.erp", password: __ENV.ADMIN_PASSWORD || "Demo12345!" },
  { email: "storekeeper@demo.erp", password: __ENV.SK_PASSWORD || "Demo12345!" },
  { email: "technologist@demo.erp", password: __ENV.TECH_PASSWORD || "Demo12345!" },
  { email: "purchaser@demo.erp", password: __ENV.PURCH_PASSWORD || "Demo12345!" },
];

// Кэш токенов: userIndex → token
const tokenCache = {};

export function getAuthToken(userIndex) {
  if (tokenCache[userIndex]) {
    return tokenCache[userIndex];
  }

  const resp = http.post(
    `${BASE_URL}/auth/login`,
    JSON.stringify(USERS[userIndex % USERS.length]),
    {
      headers: { "Content-Type": "application/json", Host: TENANT_HOST },
    },
  );

  check(resp, { "login ok": (r) => r.status === 200 });
  if (resp.status === 200) {
    tokenCache[userIndex] = resp.json("access_token");
  }
  return tokenCache[userIndex];
}

// Стандартные заголовки авторизованного запроса
export function authHeaders(userIndex) {
  return {
    Authorization: `Bearer ${getAuthToken(userIndex)}`,
    "Content-Type": "application/json",
    Host: TENANT_HOST,
  };
}

// Заголовок тенанта (для сценариев без логина)
export function tenantHeaders() {
  return { Host: TENANT_HOST, "Content-Type": "application/json" };
}

// Идемпотентность: уникальный ключ на итерацию
export function idemKey() {
  return `k6-${__VU}-${__ITER}-${Date.now()}`;
}

export { sleep, check };