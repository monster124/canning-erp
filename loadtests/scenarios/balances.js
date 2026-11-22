// ================================================================
// Список остатков: 200 RPS — горячий путь чтения.
// Проверка: TenantResolver-кэш (LRU+TTL, Шаг 6) держит без походов
// в Super Admin DB; keepPreviousData-паттерн фронтенда → стабильный
// паттерн limit/offset.
// ================================================================
import http from "k6/http";
import { check, sleep } from "k6";
import { authHeaders } from "../lib/helpers.js";

export const options = {
  scenarios: {
    balances: {
      executor: "constant-arrival-rate",
      rate: __ENV.RATE || 200,
      timeUnit: "1s",
      duration: __ENV.DURATION || "3m",
      preAllocatedVUs: 100,
      maxVUs: 400,
    },
  },
  thresholds: {
    "http_req_duration{scenario:balances}": ["p(95)<500"], // критерий: чтение
    "http_req_failed{scenario:balances}": ["rate<0.001"],
  },
};

export default function () {
  const userIndex = __VU % 4;
  const page = __ITER % 5; // страницы 0-4 (кэш-фронтенда)

  const resp = http.get(
    `${__ENV.BASE_URL || "http://localhost:8080/api"}/inventory/balances?limit=25&offset=${page * 25}`,
    { headers: authHeaders(userIndex) },
  );

  check(resp, {
    "status 200": (r) => r.status === 200,
    "has data": (r) => r.json("data") !== null,
    "total > 0": (r) => (r.json("total") || 0) > 0,
  });

  sleep(0.05);
}