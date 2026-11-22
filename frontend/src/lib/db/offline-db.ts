/**
 * IndexedDB-очередь оффлайн-мутаций (idb-обёртка).
 *
 * Хранилище "pending-mutations": записи PendingMutation с
 * idempotencyKey. SyncManager (#90) читает очередь, отправляет,
 * удаляет при успехе.
 */

import { openDB, type IDBPDatabase } from "idb";

const DB_NAME = "canning-erp";
const DB_VERSION = 1;
const STORE = "pending-mutations";

export interface PendingMutation {
  id: string;
  url: string;
  method: "POST" | "PUT" | "DELETE";
  body: string; // JSON.stringify
  /** ← ЕДЕТ В ОЧЕРЕДЬ: ретрай шлёт тот же Idempotency-Key */
  idempotencyKey: string;
  createdAt: number;
  attempts: number;
  lastError: string | null;
}

let dbPromise: Promise<IDBPDatabase> | null = null;

function getDB(): Promise<IDBPDatabase> {
  if (!dbPromise) {
    dbPromise = openDB(DB_NAME, DB_VERSION, {
      upgrade(db) {
        if (!db.objectStoreNames.contains(STORE)) {
          const store = db.createObjectStore(STORE, { keyPath: "id" });
          store.createIndex("createdAt", "createdAt");
          store.createIndex("attempts", "attempts");
        }
      },
    });
  }
  return dbPromise;
}

export const offlineDB = {
  async enqueue(m: PendingMutation): Promise<void> {
    const db = await getDB();
    await db.put(STORE, m);
    notify();
  },

  async dequeue(id: string): Promise<void> {
    const db = await getDB();
    await db.delete(STORE, id);
    notify();
  },

  async getAll(): Promise<PendingMutation[]> {
    const db = await getDB();
    return db.getAll(STORE);
  },

  async size(): Promise<number> {
    const db = await getDB();
    return db.count(STORE);
  },

  async update(m: PendingMutation): Promise<void> {
    const db = await getDB();
    await db.put(STORE, m);
    notify();
  },
};

// ── Подписка на изменения очереди (OfflineIndicator #76, sync-page #43) ──
type Listener = (mutations: PendingMutation[]) => void;
const listeners = new Set<Listener>();

function notify(): void {
  // Асинхронная рассылка — не блокируем транзакцию
  void offlineDB.getAll().then((all) => listeners.forEach((l) => l(all)));
}

export function subscribeToQueue(listener: Listener): () => void {
  listeners.add(listener);
  // Немедленная первая выдача
  void offlineDB.getAll().then((all) => listener(all));
  return () => listeners.delete(listener);
}