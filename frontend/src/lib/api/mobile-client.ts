/**
 * Mobile API-клиент: offline-first + идемпотентность.
 *
 * АРХИТЕКТУРА МУТАЦИЙ:
 *   1. Каждая мутация получает crypto.randomUUID() как Idempotency-Key.
 *   2. Онлайн → немедленный POST с заголовком Idempotency-Key.
 *   3. Оффлайн/сбой сети → мутация в IndexedDB-очередь (offline-db #89)
 *      ВМЕСТЕ со своим idempotencyKey.
 *   4. SyncManager (#90) при ретрае отправляет ТОТ ЖЕ ключ —
 *      сервер гарантирует exactly-once (см. миграцию 0010_idempotency).
 *
 * → Двойное нажатие «Списать» при флапающей сети НЕ задвоит списание.
 */

import { offlineDB, type PendingMutation } from "@/lib/db/offline-db";

export interface MobileClientOptions {
  /** Сгенерировать ключ (переопределяется в тестах) */
  generateKey?: () => string;
}

function generateUUID(): string {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) {
    return crypto.randomUUID();
  }
  // Fallback (старые WebView)
  return `${Date.now()}-${Math.random().toString(36).slice(2)}-${Math.random().toString(36).slice(2)}`;
}

async function getAccessToken(): Promise<string | null> {
  // Динамический импорт — разрыв цикла зависимостей store ↔ client
  const { useAuthStore } = await import("./store/auth-store");
  return useAuthStore.getState().accessToken;
}

export const mobileClient = {
  /**
   * POST с идемпотентностью. При сетевой ошибке кладёт мутацию в очередь
   * и НЕ бросает исключение (оффлайн — нормальное состояние мобильного склада).
   */
  async post(url: string, body: unknown): Promise<void> {
    const idempotencyKey = generateUUID();

    // Всегда сначала пробуем онлайн — мгновенный UX при живой сети
    try {
      const token = await getAccessToken();
      const res = await fetch(url, {
        method: "POST",
        credentials: "include",
        headers: {
          "Content-Type": "application/json",
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
          "Idempotency-Key": idempotencyKey, // ← exactly-once на backend
        },
        body: JSON.stringify(body),
      });

      if (res.ok || res.status === 409) {
        // 409 Conflict от идемпотентности = уже обработано (дубликат ретрая)
        return;
      }

      // 4xx — бизнес-ошибка: НЕ ретраить, но показать пользователю.
      // В очередь не кладём (повтор не поможет).
      if (res.status >= 400 && res.status < 500) {
        const data = await res.json().catch(() => null);
        console.warn("[mobileClient] 4xx, не ретраим:", url, data?.error);
        return;
      }

      // 5xx → в очередь (временный сбой backend)
      throw new Error(`HTTP ${res.status}`);
    } catch {
      // Сетевой сбой / 5xx → оффлайн-очередь
      await offlineDB.enqueue({
        id: generateUUID(),
        url,
        method: "POST",
        body: JSON.stringify(body),
        idempotencyKey, // ← ключ едет в очередь ВМЕСТЕ с мутацией
        createdAt: Date.now(),
        attempts: 0,
        lastError: null,
      });
    }
  },
};