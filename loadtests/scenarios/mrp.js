// ================================================================
// MRP run: 1/мин — тяжёлый batch (BOM explosion + net calc).
// Проверка: не деградирует ли API при параллельном MRP
// (Repeatable Read транзакции MRP vs OLTP-запросы).
// ================================================================
import http from "k6/http";
import { check, sleep } from "k6";
import { authHeaders, idemKey } from "../lib/helpers.js";

export const options = {
  scenarios: {
    mrp: {
      executor: "constant-arrival-rate",
      rate: 1,
      timeUnit: "60s", // 1/мин
      duration: __ENV.DURATION || "10m",
      preAllocatedVUs: 1,
      maxVUs: 2,
    },
    // Фоновая OLTP-нагрузка — проверяем влияние MRP
    background_read: {
      executor: "constant-arrival-rate",
      rate: 100,
      timeUnit: "1s",
      duration: __ENV.DURATION || "10m",
      preAllocatedVUs: 50,
      maxVUs: 200,
      exec: "backgroundRead",
    },
  },
  thresholds: {
    "http_req_duration{scenario:mrp}": ["p(95)<60000"], // MRP сам ≤ 60s
    "http_req_duration{scenario:background_read}": ["p(95)<500"], // OLTP не пострадал
  },
};

const BASE = __ENV.BASE_URL || "http://localhost:8080/api";

export default function () {
  const resp = http.post(
    `${BASE}/mrp/runs`,
    JSON.stringify({ planning_horizon_days: 30 }),
    { headers: { ...authHeaders(0), "Idempotency-Key": idemKey() } }, // purchaser
  );

  check(resp, {
    "mrp 201|422": (r) => r.status === 201 || r.status === 422,
    "no 5xx": (r) => r.status < 500,
  });
}

export function backgroundRead() {
  const resp = http.get(`${BASE}/inventory/balances?limit=25`, {
    headers: authHeaders(__VU % 4),
  });
  check(resp, { "read 200": (r) => r.status === 200 });
  sleep(0.1);
}