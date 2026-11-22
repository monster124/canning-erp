// ================================================================
// FULL: все сценарии вместе — профиль "пиковый день".
// Используется для load/stress (2× — через RATE_MULTIPLIER).
// ================================================================
import { group } from "k6";
import login from "./login.js";
import balances from "./balances.js";
import fefo from "./fefo_issue.js";
import mrp from "./mrp.js";

export const options = {
  scenarios: {
    login: {
      executor: "constant-arrival-rate",
      rate: 20, env: "RATE_LOGIN", // меньше — токены кэшируются
      timeUnit: "1s", duration: "5m", exec: "loginOnly",
    },
    balances: {
      executor: "constant-arrival-rate",
      rate: 200, duration: "5m", exec: "balancesOnly",
    },
    fefo: {
      executor: "constant-arrival-rate",
      rate: 50, duration: "5m", exec: "fefoOnly",
    },
    mrp: { executor: "constant-arrival-rate", rate: 1, timeUnit: "60s", duration: "5m" },
  },
  thresholds: {
    "http_req_duration{scenario:balances}": ["p(95)<500"],
    "http_req_duration{scenario:fefo}": ["p(95)<2000"],
    "http_req_failed": ["rate<0.001"],
  },
};

export default function () { /* mrp default */ }
export function loginOnly() { login.default(); }
export function balancesOnly() { balances.default(); }
export function fefoOnly() { fefo.issueDistinct(); }