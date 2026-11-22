/**
 * SyncManager: фоновая отправка оффлайн-очереди.
 *
 * АУДИТ-ТРЕБОВАНИЯ:
 *   - PendingMutation.idempotencyKey сохраняется в очереди и
 *     отправляется в заголовке Idempotency-Key при КАЖДОМ ретрае.
 *   - 409 (дубликат ключа) = успех, мутация удаляется из очереди.
 *   - Экспоненциальный backoff: 5с → 10с → 20с → 40с (макс).
 *   - online-событие + SW 'sync' (#11) запускают немедленный sync.
 */

import { offlineDB, subscribeToQueue, type PendingMutation } from "@/lib/db/offline-db";

const MAX_BACKOFF_MS = 40_000;
const BASE_BACKOFF_MS = 5_000;
const MAX_ATTEMPTS_BEFORE_FAILED = 5;

type SyncListener = (mutations: PendingMutation[]) => void;

class SyncManagerImpl {
  private syncing = false;
  private listeners = new Set<SyncListener>();
  private online = true;
  private currentQueue: PendingMutation[] = [];

  // ── lifecycle ──

  init(): void {
    if (typeof window === "undefined") return;

    this.online = navigator.onLine;
    window.addEventListener("online", () => {
      this.online = true;
      void this.syncNow(); // сеть вернулась → сразу
    });
    window.addEventListener("offline", () => {
      this.online = false;
    });

    // Service Worker 'sync' (#11): postMessage SYNC_NOW
    navigator.serviceWorker?.addEventListener("message", (event) => {
      if ((event as MessageEvent).data?.type === "SYNC_NOW") {
        void this.syncNow();
      }
    });

    // Подписка на очередь: обновляем подписчиков (sync-page #43)
    subscribeToQueue((mutations) => {
      this.currentQueue = mutations;
      this.listeners.forEach((l) => l(mutations));
    });

    // Первый sync при загрузке
    void this.syncNow();
  }

  // ── публичный API (для OfflineIndicator #76) ──

  subscribe(listener: SyncListener): () => void {
    this.listeners.add(listener);
    listener(this.currentQueue);
    return () => this.listeners.delete(listener);
  }

  getQueueSize(): number {
    return this.currentQueue.length;
  }

  isOnline(): boolean {
    return this.online;
  }

  async syncNow(): Promise<void> {
    if (this.syncing || !this.online) return;
    this.syncing = true;

    try {
      const queue = await offlineDB.getAll();

      for (const m of queue) {
        // Backoff: не раньше BASE * 2^attempts
        const nextRetryAt = m.createdAt + Math.min(
          BASE_BACKOFF_MS * 2 ** m.attempts,
          MAX_BACKOFF_MS
        );
        if (m.attempts > 0 && Date.now() < nextRetryAt) continue;

        try {
          const token = await this.getAccessToken();

          const res = await fetch(m.url, {
            method: m.method,
            credentials: "include",
            headers: {
              "Content-Type": "application/json",
              ...(token ? { Authorization: `Bearer ${token}` } : {}),
              // ← ТОТ ЖЕ КЛЮЧ ПРИ КАЖДОМ РЕТРАЕ (exactly-once)
              "Idempotency-Key": m.idempotencyKey,
            },
            body: m.body,
          });

          if (res.ok || res.status === 409) {
            // 409 = сервер уже обработал этот ключ — дубликат НЕ ошибка
            await offlineDB.dequeue(m.id);
          } else if (res.status >= 400 && res.status < 500) {
            // Бизнес-ошибка: ретраить бессмысленно — drop + лог
            console.warn("[sync] 4xx, дропаем мутацию:", m.url, res.status);
            await offlineDB.dequeue(m.id);
          } else {
            // 5xx → инкремент попыток
            await offlineDB.update({
              ...m,
              attempts: m.attempts + 1,
              lastError: `HTTP ${res.status}`,
            });
          }
        } catch (err: any) {
          // Сеть снова ушла → инкремент + выход из цикла
          await offlineDB.update({
            ...m,
            attempts: m.attempts + 1,
            lastError: err?.message ?? "network error",
          });
          break;
        }
      }
    } finally {
      this.syncing = false;
    }
  }

  private async getAccessToken(): Promise<string | null> {
    const { useAuthStore } = await import("@/lib/store/auth-store");
    return useAuthStore.getState().accessToken;
  }
}

// Singleton
export const syncManager = new SyncManagerImpl();
syncManager.init();

// React-hook обёртка (OfflineIndicator #76, useSyncManager)
import { useSyncExternalStore } from "react";

export function useSyncManager() {
  const queue = useSyncExternalStore(
    (cb) => syncManager.subscribe(() => cb()),
    () => syncManager.getQueueSize() // getSnapshot: число
  );

  return {
    queueSize: queue,
    online: syncManager.isOnline(),
  };
}