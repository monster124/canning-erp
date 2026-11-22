// ================================================================
// RefreshManager — single-flight refresh token flow
//
// Проблема: при 401 на нескольких параллельных запросах каждый
// попытается refresh → race condition.
// Решение: единая Promise, переиспользуемая всеми запросами.
// ================================================================

import { useAuthStore } from "@/lib/store/auth-store";
import { apiClient } from "@/lib/api/client";
import type { LoginResponse } from "@/lib/api/types";

class RefreshManager {
  private refreshPromise: Promise<boolean> | null = null;

  async refresh(): Promise<boolean> {
    // Single-flight: если refresh уже идёт — переиспользуем
    if (this.refreshPromise) {
      return this.refreshPromise;
    }

    this.refreshPromise = this.doRefresh();

    try {
      return await this.refreshPromise;
    } finally {
      this.refreshPromise = null;
    }
  }

  private async doRefresh(): Promise<boolean> {
    try {
      // Refresh-token отправляется через httpOnly cookie (credentials: include)
      // CSRF-токен читается из cookie и добавляется в заголовок
      const csrfToken = this.getCookie("csrf_token");

      const result = await apiClient.post<LoginResponse>(
        "/auth/refresh",
        undefined,
        {
          skipAuth: true,
          headers: csrfToken
            ? { "X-CSRF-Token": csrfToken }
            : undefined,
        },
      );

      useAuthStore.getState().setTokens(
        result.accessToken,
        result.refreshExp,
      );

      return true;
    } catch {
      return false;
    }
  }

  private getCookie(name: string): string | null {
    if (typeof document === "undefined") return null;
    const match = document.cookie.match(
      new RegExp(`(^| )${name}=([^;]+)`),
    );
    return match ? match[2] : null;
  }
}

export const refreshManager = new RefreshManager();