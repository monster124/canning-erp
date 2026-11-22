"use client";

import { useEffect, useState } from "react";
import { syncManager, type SyncStatus } from "@/lib/sync/sync-manager";
import { useTranslations } from "next-intl";
import { CloudOff, RefreshCw, CheckCircle } from "lucide-react";

export function OfflineIndicator() {
  const t = useTranslations();
  const [isOnline, setIsOnline] = useState(true);
  const [syncStatus, setSyncStatus] = useState<SyncStatus>({
    syncing: false,
    pending: 0,
  });

  useEffect(() => {
    const updateOnline = () => setIsOnline(navigator.onLine);
    window.addEventListener("online", updateOnline);
    window.addEventListener("offline", updateOnline);
    updateOnline();

    const unsub = syncManager.subscribe(setSyncStatus);
    syncManager.getPendingCount().then((count) => {
      setSyncStatus((prev) => ({ ...prev, pending: count }));
    });

    return () => {
      window.removeEventListener("online", updateOnline);
      window.removeEventListener("offline", updateOnline);
      unsub();
    };
  }, []);

  // Online, нет pending
  if (isOnline && syncStatus.pending === 0 && !syncStatus.syncing) {
    return null;
  }

  // Offline
  if (!isOnline) {
    return (
      <div className="fixed bottom-0 left-0 right-0 z-50 flex items-center justify-center gap-2 bg-yellow-500 px-4 py-2 text-sm font-medium text-yellow-950">
        <CloudOff className="h-4 w-4" />
        <span>Нет связи. Данные сохраняются локально.</span>
        {syncStatus.pending > 0 && (
          <span className="ml-2 rounded-full bg-yellow-900/20 px-2 py-0.5 text-xs">
            {syncStatus.pending} в очереди
          </span>
        )}
      </div>
    );
  }

  // Syncing
  if (syncStatus.syncing) {
    return (
      <div className="fixed bottom-0 left-0 right-0 z-50 flex items-center justify-center gap-2 bg-blue-500 px-4 py-2 text-sm font-medium text-white">
        <RefreshCw className="h-4 w-4 animate-spin" />
        <span>Синхронизация... ({syncStatus.pending} осталось)</span>
      </div>
    );
  }

  // Online с pending
  if (syncStatus.pending > 0) {
    return (
      <div className="fixed bottom-0 left-0 right-0 z-50 flex items-center justify-between bg-orange-500 px-4 py-2 text-sm font-medium text-white">
        <div className="flex items-center gap-2">
          <CloudOff className="h-4 w-4" />
          <span>{syncStatus.pending} в очереди</span>
        </div>
        <button
          onClick={() => syncManager.sync()}
          className="rounded bg-white/20 px-3 py-1 text-xs font-semibold"
        >
          Синхронизировать
        </button>
      </div>
    );
  }

  return null;
}