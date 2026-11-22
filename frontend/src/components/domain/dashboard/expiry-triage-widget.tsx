"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { client } from "@/lib/api/client";
import { formatQuantity, formatDate } from "@/lib/utils/format";
import { cn } from "@/lib/utils/cn";
import type { ExpiryTriageRow } from "@/lib/api/types-shim";

interface ExpiryTriageWidgetProps {
  /** Сводка (dashboard-эндпоинт) или подробные строки (v_fefo_expiry_triage) */
  data?: { expired: number; critical: number; warning: number; ok: number };
  /** Загрузить топ-N строк триажа отдельным запросом */
  loadRows?: boolean;
}

export function ExpiryTriageWidget({ data, loadRows = true }: ExpiryTriageWidgetProps) {
  const t = useTranslations("dashboard.expiryTriage");

  const { data: rows } = useQuery({
    queryKey: ["expiry-triage", "top"],
    queryFn: () => client.get<{ items: ExpiryTriageRow[] }>("/api/inventory/expiry-triage?limit=5"),
    enabled: loadRows,
  });

  const summary = data ?? { expired: 0, critical: 0, warning: 0, ok: 0 };
  const hasRisk = summary.expired > 0 || summary.critical > 0;

  return (
    <Card className={cn(hasRisk && "border-destructive/40")}>
      <CardHeader className="flex flex-row items-center justify-between">
        <CardTitle className="text-base">{t("title")}</CardTitle>
        <Link href="/reports" className="text-xs text-primary underline-offset-2 hover:underline">
          {t("all")}
        </Link>
      </CardHeader>
      <CardContent className="space-y-3">
        {/* Сводка-семафор */}
        <div className="grid grid-cols-4 gap-2">
          {(
            [
              ["expired", summary.expired, "bg-expiry-expired/10 text-expiry-expired"],
              ["critical", summary.critical, "bg-expiry-critical/10 text-expiry-critical"],
              ["warning", summary.warning, "bg-expiry-warning/10 text-expiry-warning"],
              ["ok", summary.ok, "bg-expiry-ok/10 text-expiry-ok"],
            ] as const
          ).map(([key, value, cls]) => (
            <div key={key} className={cn("rounded-md p-2 text-center", cls)}>
              <div className="text-xl font-bold">{value}</div>
              <div className="text-[10px] font-medium">{t(key)}</div>
            </div>
          ))}
        </div>

        {/* Топ-строки: value_at_risk из v_fefo_expiry_triage (JOIN product_costs) */}
        {rows?.items?.length > 0 && (
          <div className="space-y-1">
            {rows.items.map((row) => (
              <div
                key={row.lotId}
                className="flex items-center justify-between gap-2 rounded-md border px-2 py-1.5 text-sm"
              >
                <div className="min-w-0">
                  <span className="truncate font-medium">{row.productName ?? row.sku}</span>
                  <span className="ml-2 font-mono text-xs text-muted-foreground">
                    {row.lotNumber}
                  </span>
                </div>
                <div className="flex shrink-0 items-center gap-2">
                  <span className="font-mono text-xs">{formatQuantity(row.qtyAvailable)}</span>
                  <span className="text-xs text-muted-foreground">{formatDate(row.expiryDate)}</span>
                  <Badge
                    variant={
                      row.triageLevel === "expired" ? "expiryExpired"
                      : row.triageLevel === "critical" ? "expiryCritical"
                      : row.triageLevel === "warning" ? "expiryWarning"
                      : "expiryOk"
                    }
                  >
                    {t(`level.${row.triageLevel}`)}
                  </Badge>
                </div>
              </div>
            ))}
          </div>
        )}
      </CardContent>
    </Card>
  );
}