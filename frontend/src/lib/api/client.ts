/**
 * Desktop API-клиент: Bearer access-token + авто-refresh при 401.
 *
 * Access-token живёт в памяти (Zustand, НЕ localStorage — XSS-защита).
 * Refresh — httpOnly cookie, обновляется через BFF /api/auth/refresh.
 */

const REFRESH_ENDPOINT = "/api/auth/refresh";
const MAX_REFRESH_ATTEMPTS = 1;

export class ApiError extends Error {
  status: number;
  code?: string;
  requestId?: string;

  constructor(status: number, message: string, code?: string, requestId?: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.requestId = requestId;
  }
}

// ── Access-token хранилище (геттер/сеттер пробрасывается из auth-store #92) ──
let getAccessToken: () => string | null = () => null;
export function bindTokenAccessor(fn: () => string | null) {
  getAccessToken = fn;
}

// ── Одиночный refresh-lock: параллельные 401 → один refresh ──
let refreshPromise: Promise<void> | null = null;

async function refreshAccessToken(): Promise<void> {
  if (!refreshPromise) {
    refreshPromise = (async () => {
      const res = await fetch(REFRESH_ENDPOINT, {
        method: "POST",
        credentials: "include", // httpOnly erp_refresh cookie
        headers: { "X-CSRF-Token": getCsrfToken() },
      });

      if (!res.ok) {
        // Refresh невалиден → полная переавторизация
        window.location.assign("/login?reason=session-expired");
        throw new ApiError(401, "session expired");
      }

      const data = await res.json();
      // Публикуем новый access-token в auth-store
      window.dispatchEvent(new CustomEvent("erp:token", { detail: data.access_token }));
    })().finally(() => {
      refreshPromise = null;
    });
  }
  return refreshPromise;
}

// CSRF-double-submit: публичный токен из не-httpOnly cookie
function getCsrfToken(): string {
  const match = document.cookie.match(/(?:^|;\s*)erp_csrf=([^;]+)/);
  return match?.[1] ?? "";
}

async function request<T>(
  method: string,
  url: string,
  body?: unknown,
  opts?: { retryOn401?: boolean }
): Promise<T> {
  const doFetch = () =>
    fetch(url, {
      method,
      credentials: "include",
      headers: {
        ...(body != null ? { "Content-Type": "application/json" } : {}),
        ...(getAccessToken() ? { Authorization: `Bearer ${getAccessToken()}` } : {}),
        "X-CSRF-Token": getCsrfToken(),
      },
      body: body != null ? JSON.stringify(body) : undefined,
    });

  let res = await doFetch();

  // 401 → один refresh → ретрай
  if (res.status === 401 && opts?.retryOn401 !== false) {
    await refreshAccessToken();
    res = await doFetch();
  }

  if (res.status === 204) return undefined as T;

  const data = await res.json().catch(() => null);

  if (!res.ok) {
    throw new ApiError(
      res.status,
      data?.error ?? `HTTP ${res.status}`,
      data?.code,
      data?.request_id
    );
  }

  return data as T;
}

export const client = {
  get: <T>(url: string) => request<T>("GET", url),
  post: <T = void>(url: string, body?: unknown) => request<T>("POST", url, body),
  put: <T = void>(url: string, body?: unknown) => request<T>("PUT", url, body),
  delete: <T = void>(url: string) => request<T>("DELETE", url),
};