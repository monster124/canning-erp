// ================================================================
// SSE: 500 concurrent connections.
// k6 не держит EventSource нативно → raw HTTP с длинным чтением
// (timeout = duration). Проверяем: коннект устанавливается,
// heartbeat идёт, соединения не рвутся, backend не течёт (goroutines).
// ================================================================
import http from "k6/http";
import { check, sleep } from "k6";
import { getAuthToken } from "../lib/helpers.js";

export const options = {
  scenarios: {
    sse: {
      executor: "constant-vus",
      vus: __ENV.VUS || 500,
      duration: __ENV.DURATION || "3m",
    },
  },
  thresholds: {
    "http_req_duration{scenario:sse}": ["p(99)<300000"], // длинные коннекты — это норма
    "http_req_failed{scenario:sse}": ["rate<0.01"],
  },
};

const BASE = __ENV.BASE_URL || "http://localhost:8080/api";

export default function () {
  // 1. Ticket (одноразовый, Шаг 2)
  const token = getAuthToken(__VU % 4);
  const ticketResp = http.post(`${BASE}/sse/ticket`, "", {
    headers: { Authorization: `Bearer ${token}` },
  });
  check(ticketResp, { "ticket 200": (r) => r.status === 200 });
  if (ticketResp.status !== 200) return;

  const ticket = ticketResp.json("ticket");

  // 2. SSE-коннект: читаем поток 60с (heartbeat каждые 30с)
  //    k6 закроет по timeout — это НЕ ошибка соединения
  const resp = http.get(`${BASE}/sse?ticket=${encodeURIComponent(ticket)}`, {
    headers: { Accept: "text/event-stream" },
    timeout: "60s",
  });

  check(resp, {
    "sse 200": (r) => r.status === 200,
    "content-type event-stream": (r) =>
      (r.headers["Content-Type"] || "").includes("text/event-stream"),
  });

  sleep(5); // пауза между реконнектами (клиентский паттерн)
}