// ================================================================
// FEFO-списание: 50 RPS с FOR UPDATE — проверка contention.
//
// Цель: убедиться, что Repeatable Read + FOR UPDATE на партиях
// НЕ создают деградацию при конкурентных списаниях ОДНОГО продукта
// (сериализация на hot-lot) и НЕ дают 5xx при таймаутах.
//
// Паттерн: create draft → fefe-preview → confirm.
// Идемпотентность: ключ на итерацию (Шаг 6).
//
// Ожидаемое поведение:
//   - списания РАЗНЫХ продуктов — параллельны (нет contention)
//   - списания ОДНОГО продукта — сериализуются на hot-lot:
//     p95 растёт, но 0 5xx (транзакции ждут, не падают)
//   - 422 insufficient — НЕ ошибка (бизнес-ответ)
// ================================================================
import http from "k6/http";
import { check, sleep } from "k6";
import { authHeaders, idemKey } from "../lib/helpers.js";

export const options = {
  scenarios: {
    // A: разные продукты — базовый профиль
    fefo_distinct: {
      executor: "constant-arrival-rate",
      rate: __ENV.RATE || 50,
      timeUnit: "1s",
      duration: __ENV.DURATION || "3m",
      preAllocatedVUs: 50,
      maxVUs: 200,
      exec: "issueDistinct",
    },
    // B: HOT-LOT — все на один продукт (стресс блокировок)
    fefo_hotlot: {
      executor: "constant-arrival-rate",
      rate: __ENV.HOT_RATE || 20,
      timeUnit: "1s",
      duration: __ENV.DURATION || "3m",
      preAllocatedVUs: 20,
      maxVUs: 100,
      exec: "issueHotLot",
      startTime: "30s", // после прогрева A
    },
  },
  thresholds: {
    // Критерий: запись p95 < 2s (в т.ч. hot-lot — ожидание блокировки)
    "http_req_duration{scenario:fefo_distinct}": ["p(95)<2000"],
    "http_req_duration{scenario:fefo_hotlot}": ["p(95)<2000"],
    // 5xx — ноль; 422 (insufficient) — допустим (бизнес)
    "http_req_failed{scenario:fefo_distinct}": ["rate<0.001"],
    "http_req_failed{scenario:fefo_hotlot}": ["rate<0.001"],
  },
};

const BASE = __ENV.BASE_URL || "http://localhost:8080/api";
const WAREHOUSE_ID = __ENV.WAREHOUSE_ID; // из env (demo-seed: WH-RAW UUID)

// Продукты с остатками (demo-seed): томаты/огурцы/соль/уксус
const PRODUCTS = __ENV.PRODUCT_IDS
  ? __ENV.PRODUCT_IDS.split(",")
  : []; // заполняется env: UUID'ы из demo

const HOT_PRODUCT = __ENV.HOT_PRODUCT_ID; // один продукт для hot-lot

function doIssue(userIndex, productId, qty) {
  const headers = { ...authHeaders(userIndex), "Idempotency-Key": idemKey() };

  // 1. Create draft
  const createResp = http.post(
    `${BASE}/inventory/issues`,
    JSON.stringify({
      warehouse_id: WAREHOUSE_ID,
      issue_reason: "production",
      lines: [{ product_id: productId, quantity: qty, uom_id: __ENV.UOM_ID }],
    }),
    { headers },
  );
  if (createResp.status !== 201) {
    check(createResp, { "create no 5xx": (r) => r.status < 500 });
    return;
  }
  const docId = createResp.json("id");

  // 2. Confirm (FEFO + FOR UPDATE)
  const confirmResp = http.post(
    `${BASE}/inventory/issues/${docId}/confirm`,
    "",
    { headers: { ...headers, "Idempotency-Key": idemKey() } },
  );

  check(confirmResp, {
    "confirm 204|422": (r) => r.status === 204 || r.status === 422, // 422 = insufficient (бизнес)
    "no 5xx": (r) => r.status < 500,
  });
}

export function issueDistinct() {
  if (PRODUCTS.length === 0) return sleep(1);
  const product = PRODUCTS[__VU % PRODUCTS.length];
  doIssue(__VU % 4, product, 1); // маленькие qty — много итераций
  sleep(0.2);
}

export function issueHotLot() {
  if (!HOT_PRODUCT) return sleep(1);
  doIssue(__VU % 4, HOT_PRODUCT, 1);
  sleep(0.1);
}