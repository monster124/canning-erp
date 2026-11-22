"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { Card, CardContent } from "@/components/ui/card";
import { formatQuantity, formatMoney, formatInteger } from "@/lib/utils/format";
import { cn } from "@/lib/utils/cn";

interface KpiCardProps {
  label: string;
  value: number | string | null | undefined;
  format?: "quantity" | "money" | "integer" | "text";
  currency?: string;
  variant?: "default" | "warning" | "danger";
  icon?: React.ReactNode;
}

export function KpiCard({ label, value, format = "integer", currency, variant, icon }: KpiCardProps) {
  const formatted = React.useMemo(() => {
    if (value == null) return "—";
    switch (format) {
      case "quantity": return formatQuantity(Number(value));
      case "money": return formatMoney(Number(value), currency);
      case "integer": return formatInteger(Number(value));
      default: return String(value);
    }
  }, [value, format, currency]);

  return (
    <Card className={cn(variant === "warning" && "border-expiry-warning/50", variant === "danger" && "border-expiry-expired/50")}>
      <CardContent className="flex items-start justify-between p-4">
        <div>
          <p className="text-xs font-medium text-muted-foreground">{label}</p>
          <p
            className={cn(
              "mt-1 text-2xl font-bold",
              variant === "warning" && "text-expiry-warning",
              variant === "danger" && "text-expiry-expired"
            )}
          >
            {formatted}
          </p>
        </div>
        {icon && <div className="text-muted-foreground">{icon}</div>}
      </CardContent>
    </Card>
  );
}