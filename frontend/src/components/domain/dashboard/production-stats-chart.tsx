"use client";

import { useQuery } from "@tanstack/react-query";
import {
  BarChart, Bar, XAxis, YAxis, CartesianGrid, Tooltip,
  ResponsiveContainer, Legend,
} from "recharts";
import { apiClient } from "@/lib/api/client";
import { useTranslations } from "next-intl";
import { format } from "@/lib/utils/format";

interface DailyStats {
  stat_date: string;
  status: string;
  order_count: number;
  total_planned_qty: number;
  total_actual_qty: number;
}

export function ProductionStatsChart() {
  const t = useTranslations();
  const locale = useLocale();

  const { data } = useQuery({
    queryKey: ["production-daily-stats"],
    queryFn: () => apiClient.get<DailyStats[]>("/reports/generate", {
      // Или отдельный endpoint для дашборда
    }),
    staleTime: 5 * 60 * 1000,
  });

  if (!data || data.length === 0) {
    return (
      <div className="flex h-64 items-center justify-center text-muted-foreground">
        {t("common.noData")}
      </div>
    );
  }

  // Группируем по дате
  const grouped = data.reduce((acc, stat) => {
    const date = format.date(stat.stat_date, locale);
    if (!acc[date]) {
      acc[date] = { date, planned: 0, actual: 0 };
    }
    acc[date].planned += stat.total_planned_qty;
    acc[date].actual += stat.total_actual_qty;
    return acc;
  }, {} as Record<string, { date: string; planned: number; actual: number }>);

  const chartData = Object.values(grouped).slice(-14); // Последние 14 дней

  return (
    <ResponsiveContainer width="100%" height={250}>
      <BarChart data={chartData}>
        <CartesianGrid strokeDasharray="3 3" />
        <XAxis dataKey="date" fontSize={11} />
        <YAxis fontSize={11} />
        <Tooltip />
        <Legend />
        <Bar dataKey="planned" name={t("production.plannedQty")} fill="#94a3b8" radius={[4, 4, 0, 0]} />
        <Bar dataKey="actual" name={t("production.actualQty")} fill="#22c55e" radius={[4, 4, 0, 0]} />
      </BarChart>
    </ResponsiveContainer>
  );
}