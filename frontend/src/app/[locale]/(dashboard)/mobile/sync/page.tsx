"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { syncManager } from "@/lib/sync/sync-manager";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { TouchButton } from "@/components/domain/mobile/touch-button";
import { OfflineIndicator } from "@/components/domain/mobile/offline-indicator";
import { MobileBottomNav } from "@/components/domain/mobile/mobile-bottom-nav";
import { Badge } from "@/components/ui/badge";

interface PendingMutationView {
  id: string;
  url: string;
  method: string;
  createdAt: number;
  attempts: number;
  status: "pending" | "failed";
}

export default function MobileSyncPage() {
  const t = useTranslations("mobile.sync");
  const [queue, setQueue] = useState<PendingMutationView[]>([]);
  const [syncing, setSyncing] = useState(false);

  // Подписка на очередь: обновляем при каждом изменении
  useEffect(() => {
    const unsubscribe = syncManager.subscribe((mutations) => {
      setQueue(
        mutations.map((m) => ({
          id: m.id,
          url: m.url,
          method: m.method,
          createdAt: m.createdAt,
          attempts: m.attempts,
          status: m.attempts > 0 && m.lastError ? "failed" : "pending",
        }))
      );
    });
    return unsubscribe;
  }, []);

  const syncNow = async () => {
    setSyncing(true);
    try {
      await syncManager.syncNow();
    } finally {
      setSyncing(false);
    }
  };

  return (
    <div className="flex min-h-screen flex-col pb-20">
      <OfflineIndicator />

      <div className="flex-1 space-y-4 p-4">
        <div className="flex items-center justify-between">
          <h1 className="text-xl font-bold">{t("title")}</h1>
          <Badge variant={queue.length > 0 ? "destructive" : "default"}>
            {t("queueSize", { count: queue.length })}
          </Badge>
        </div>

        <TouchButton className="w-full" onClick={syncNow} disabled={syncing}>
          {syncing ? t("syncing") : t("syncNow")}
        </TouchButton>

        {queue.length === 0 && (
          <Card>
            <CardContent className="pt-6 text-center text-sm text-muted-foreground">
              {t("empty")}
            </CardContent>
          </Card>
        )}

        {queue.map((m) => (
          <Card key={m.id} data-testid="queued-mutation">
            <CardContent className="space-y-1 pt-6 text-sm">
              <div className="flex items-center justify-between">
                <span className="font-mono text-xs">{m.method} {m.url}</span>
                <Badge variant={m.status === "failed" ? "destructive" : "secondary"}>
                  {m.status === "failed" ? t("status.failed") : t("status.pending")}
                </Badge>
              </div>
              <div className="text-xs text-muted-foreground">
                {t("createdAt", {
                  time: new Date(m.createdAt).toLocaleTimeString(),
                })}
                {m.attempts > 0 && ` · ${t("attempts", { count: m.attempts })}`}
              </div>
            </CardContent>
          </Card>
        ))}
      </div>

      <MobileBottomNav active="sync" />
    </div>
  );
}