"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

/**
 * Лёгкие SVG-чарты без внешних библиотек (recharts тянуть не стали —
 * бандл мобильного склада важнее). При желании заменить на recharts.
 */
interface SeriesPoint {
  date: string;
  value: number;
}

interface ChartsProps {
  productionSeries?: SeriesPoint[];
  issuesSeries?: SeriesPoint[];
}

export function Charts({ productionSeries = [], issuesSeries = [] }: ChartsProps) {
  const t = useTranslations("dashboard.charts");

  return (
    <div className="grid gap-4 md:grid-cols-2">
      <Card>
        <CardHeader>
          <CardTitle className="text-sm">{t("production")}</CardTitle>
        </CardHeader>
        <CardContent>
          <LineChart series={productionSeries} className="text-primary" />
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle className="text-sm">{t("issues")}</CardTitle>
        </CardHeader>
        <CardContent>
          <LineChart series={issuesSeries} className="text-expiry-critical" />
        </CardContent>
      </Card>
    </div>
  );
}

function LineChart({ series, className }: { series: SeriesPoint[]; className?: string }) {
  if (series.length === 0) {
    return <div className="flex h-40 items-center justify-center text-sm text-muted-foreground">—</div>;
  }

  const W = 400, H = 120, PAD = 8;
  const max = Math.max(...series.map((p) => p.value), 1);
  const points = series.map((p, i) => {
    const x = PAD + (i / Math.max(series.length - 1, 1)) * (W - PAD * 2);
    const y = H - PAD - (p.value / max) * (H - PAD * 2);
    return { x, y, ...p };
  });
  const path = points.map((p, i) => `${i === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" ");

  return (
    <svg viewBox={`0 0 ${W} ${H}`} className="h-40 w-full" role="img">
      {/* сетка */}
      {[0.25, 0.5, 0.75].map((f) => (
        <line
          key={f}
          x1={PAD} x2={W - PAD}
          y1={H - PAD - f * (H - PAD * 2)} y2={H - PAD - f * (H - PAD * 2)}
          className="stroke-muted"
          strokeWidth={0.5}
        />
      ))}
      <path d={path} fill="none" strokeWidth={2} className={className} />
      {points.map((p, i) => (
        <circle key={i} cx={p.x} cy={p.y} r={2.5} className={className}>
          <title>{`${p.date}: ${p.value}`}</title>
        </circle>
      ))}
    </svg>
  );
}