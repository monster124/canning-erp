"use client";

import { useQuery } from "@tanstack/react-query";
import { apiClient } from "@/lib/api/client";
import { useTranslations } from "next-intl";
import { Card } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { AlertTriangle, Factory, Package, TrendingDown, AlertCircle } from "lucide-react";
import { format } from "@/lib/utils/format";
import { ExpiryTriageChart } from "@/components/domain/dashboard/expiry-triage-chart";
import { ProductionStatsChart } from "@/components/domain/dashboard/production-stats-chart";
import { useSSE } from "@/lib/hooks/use-sse";

interface DashboardData {
  expiry_triage: {
    expired: number;
    critical: number;
    urgent: number;
    warning: number;
    total_value_at_risk: number;
  };
  production: {
    in_progress: number;
    planned: number;
    completed_today: number;
    avg_yield_pct: number;
    total_scrap_today: number;
  };
  mrp_deficit: {
    total_deficit_items: number;
    total_order_value: number;
    urgent_orders: number;
  };
  stock_value: {
    total_stock_value: number;
    raw_materials_value: number;
    finished_goods_value: number;
    packaging_value: number;
  };
  recent_alerts: Array<{
    type: string;
    message: string;
    severity: string;
    timestamp: string;
  }>;
}

export default function DashboardPage() {
  const t = useTranslations("dashboard");

  const { data, isLoading, isError } = useQuery({
    queryKey: ["dashboard"],
    queryFn: () => client.get("/api/dashboard"),
  });

  if (isLoading) return <PageSkeleton rows={4} />;
  if (isError || !data) {
    return (
      <EmptyState
        title={t("error.title")}
        description={t("error.description")}
      />
    );
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold">{t("title")}</h1>
        <p className="text-muted-foreground">{t("subtitle")}</p>
      </div>

      {/* KPI: выработка, списания, критические партии, открытые заказы */}
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard
          label={t("kpi.productionToday")}
          value={data.production_today}
          format="quantity"
        />
        <KpiCard
          label={t("kpi.issuesToday")}
          value={data.issues_today}
          format="quantity"
        />
        <KpiCard
          label={t("kpi.criticalLots")}
          value={data.critical_lots}
          format="integer"
          variant={data.critical_lots > 0 ? "warning" : "default"}
        />
        <KpiCard
          label={t("kpi.openOrders")}
          value={data.open_orders}
          format="integer"
        />
      </div>

      {/* FEFO-триаж: expired/critical/warning */}
      <ExpiryTriageWidget data={data.expiry_triage} />

      {/* Графики */}
      <Charts productionSeries={data.production_series} issuesSeries={data.issues_series} />
    </div>
  );
}

function KPICard({ title, value, subtitle, icon: Icon, variant }: {
  title: string;
  value: number | string;
  subtitle?: string;
  icon: React.ComponentType<{ className?: string }>;
  variant?: "default" | "primary" | "warning" | "destructive";
}) {
  const variantClass = {
    default: "border-border",
    primary: "border-primary/30 bg-primary/5",
    warning: "border-yellow-500/30 bg-yellow-500/5",
    destructive: "border-destructive/30 bg-destructive/5",
  }[variant || "default"];

  return (
    <Card className={`p-4 ${variantClass}`}>
      <div className="flex items-center justify-between">
        <div>
          <p className="text-sm text-muted-foreground">{title}</p>
          <p className="text-2xl font-bold">{value}</p>
          {subtitle && <p className="text-xs text-muted-foreground">{subtitle}</p>}
        </div>
        <Icon className="h-8 w-8 text-muted-foreground" />
      </div>
    </Card>
  );
}

function DashboardSkeleton() {
  return (
    <div className="space-y-6">
      <div className="h-8 w-48 animate-pulse rounded bg-muted" />
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        {[...Array(4)].map((_, i) => (
          <Card key={i} className="h-32 animate-pulse bg-muted" />
        ))}
      </div>
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <Card className="h-64 animate-pulse bg-muted" />
        <Card className="h-64 animate-pulse bg-muted" />
      </div>
    </div>
  );
}