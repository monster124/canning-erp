"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { CloudOff, Cloud } from "lucide-react";
import { useSyncManager } from "@/lib/sync/sync-manager";
import { cn } from "@/lib/utils/cn";

/**
 * Полоска статуса сети + очереди мутаций.
 * Показывается на всех mobile-страницах.
 */
export function OfflineIndicator() {
  const t = useTranslations("mobile.offline");
  const { online, queueSize } = useSyncManager();

  return (
    <div
      role="status"
      aria-live="polite"
      className={cn(
        "flex items-center justify-between gap-2 px-4 py-1.5 text-xs font-medium",
        online ? "bg-transparent text-muted-foreground" : "bg-destructive text-destructive-foreground"
      )}
    >
      <span className="flex items-center gap-1.5" data-testid={online ? undefined : "offline-indicator"}>
        {online ? <Cloud className="h-3.5 w-3.5" /> : <CloudOff className="h-3.5 w-3.5" />}
        {online ? t("online") : t("offline")}
      </span>

      {queueSize > 0 && (
        <span className="rounded-full bg-black/10 px-2 py-0.5" data-testid="queue-badge">
          {t("queued", { count: queueSize })}
        </span>
      )}
    </div>
  );
}