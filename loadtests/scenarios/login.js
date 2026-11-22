// ================================================================
// Login: 100 RPS (load), анти-брутфорс НЕ мешает — разные пользователи
// + разные IP (k6 distributed). Проверяем и 401-путь (timing).
// ================================================================
import http from "k6/http";
import { check, sleep } from "k6";
import { tenantHeaders } from "../lib/helpers.js";

export const options = {
  scenarios: {
    login: {
      executor: "constant-arrival-rate",
      rate: __ENV.RATE || 100,
      timeUnit: "1s",
      duration: __ENV.DURATION || "2m",
      preAllocatedVUs: 50,
      maxVUs: 200,
    },
  },
  thresholds: {
    "http_req_duration{scenario:login}": ["p(95)<500"],
    "http_req_failed{scenario:login}": ["rate<0.01"],
  },
};

const EMAILS = [
  "admin@demo.erp", "storekeeper@demo.erp",
  "technologist@demo.erp", "purchaser@demo.erp",
];

export default function () {
  const email = EMAILS[__ITER % EMAILS.length];

  // 90% — корректный логин, 10% — неверный пароль (401-путь)
  const password = __ITER % 10 === 9 ? "WrongPassword1" : "Demo12345!";

  const resp = http.post(
    `${__ENV.BASE_URL || "http://localhost:8080/api"}/auth/login`,
    JSON.stringify({ email, password }),
    { headers: tenantHeaders() },
  );

  check(resp, {
    "status 200|401": (r) => r.status === 200 || r.status === 401,
    "no 5xx": (r) => r.status < 500,
  });

  sleep(0.1);
}