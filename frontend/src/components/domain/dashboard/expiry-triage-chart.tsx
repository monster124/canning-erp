"use client";

import { PieChart, Pie, Cell, ResponsiveContainer, Legend, Tooltip } from "recharts";
import { useTranslations } from "next-intl";

interface ExpiryData {
  expired: number;
  critical: number;
  urgent: number;
  warning: number;
}

export function ExpiryTriageChart({ data }: { data: ExpiryData }) {
  const t = useTranslations();

  const chartData = [
    { name: t("dashboard.expired"), value: data.expired, color: "#ef4444" },
    { name: t("dashboard.critical"), value: data.critical, color: "#f97316" },
    { name: t("dashboard.urgent"), value: data.urgent, color: "#eab308" },
    { name: t("dashboard.warning"), value: data.warning, color: "#3b82f6" },
  ].filter((d) => d.value > 0);

  if (chartData.length === 0) {
    return (
      <div className="flex h-64 items-center justify-center text-muted-foreground">
        {t("common.noData")}
      </div>
    );
  }

  return (
    <ResponsiveContainer width="100%" height={250}>
      <PieChart>
        <Pie
          data={chartData}
          cx="50%"
          cy="50%"
          innerRadius={60}
          outerRadius={90}
          paddingAngle={2}
          dataKey="value"
        >
          {chartData.map((entry, i) => (
            <Cell key={i} fill={entry.color} />
          ))}
        </Pie>
        <Tooltip />
        <Legend />
      </PieChart>
    </ResponsiveContainer>
  );
}