"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { PageSkeleton } from "@/components/page-skeleton";
import { EmptyState } from "@/components/empty-state";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Charts } from "@/components/domain/dashboard/charts";
import { formatQuantity, formatMoney } from "@/lib/utils/format";
import type { ExpiryTriage } from "@/lib/api/types-shim";

export default function ReportsPage() {
  const t = useTranslations("reports");
  const [period, setPeriod] = useState<"week" | "month" | "quarter">("month");

  const { data, isLoading, isError } = useQuery({
    queryKey: ["reports", period],
    queryFn: () => client.get(`/api/reports/summary?period=${period}`),
  });

  if (isLoading) return <PageSkeleton rows={6} />;
  if (isError || !data) {
    return <EmptyState title={t("error.title")} description={t("error.description")} />;
  }

  const triage: ExpiryTriage = data.expiry_triage ?? { expired: 0, critical: 0, warning: 0, ok: 0 };

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold">{t("title")}</h1>

      <Tabs value={period} onValueChange={(v) => setPeriod(v as typeof period)}>
        <TabsList>
          <TabsTrigger value="week">{t("period.week")}</TabsTrigger>
          <TabsTrigger value="month">{t("period.month")}</TabsTrigger>
          <TabsTrigger value="quarter">{t("period.quarter")}</TabsTrigger>
        </TabsList>
      </Tabs>

      <div className="grid gap-4 md:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t("production.title")}</CardTitle>
          </CardHeader>
          <CardContent>
            <Charts productionSeries={data.production_series} issuesSeries={data.issues_series} />
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t("valuation.title")}</CardTitle>
          </CardHeader>
          <CardContent className="space-y-2">
            {data.stock_valuation?.map((row: any) => (
              <div key={row.sku} className="flex justify-between border-b py-1 text-sm">
                <span>{row.sku} — {row.name}</span>
                <span className="font-medium">
                  {formatQuantity(row.qty_on_hand)} · {formatMoney(row.total_value, row.currency)}
                </span>
              </div>
            ))}
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>{t("expiry.title")}</CardTitle>
        </CardHeader>
        <CardContent className="grid grid-cols-2 gap-4 md:grid-cols-4">
          <div className="rounded-md bg-expiry-expired/10 p-4">
            <div className="text-2xl font-bold text-expiry-expired">{triage.expired}</div>
            <div className="text-sm text-muted-foreground">{t("expiry.expired")}</div>
          </div>
          <div className="rounded-md bg-expiry-critical/10 p-4">
            <div className="text-2xl font-bold text-expiry-critical">{triage.critical}</div>
            <div className="text-sm text-muted-foreground">{t("expiry.critical")}</div>
          </div>
          <div className="rounded-md bg-expiry-warning/10 p-4">
            <div className="text-2xl font-bold text-expiry-warning">{triage.warning}</div>
            <div className="text-sm text-muted-foreground">{t("expiry.warning")}</div>
          </div>
          <div className="rounded-md bg-expiry-ok/10 p-4">
            <div className="text-2xl font-bold text-expiry-ok">{triage.ok}</div>
            <div className="text-sm text-muted-foreground">{t("expiry.ok")}</div>
          </div>
        </CardContent>
      </Card>
    </div>
  );
}