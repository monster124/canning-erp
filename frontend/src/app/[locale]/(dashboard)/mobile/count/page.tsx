"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { mobileClient } from "@/lib/api/mobile-client";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { TouchButton } from "@/components/domain/mobile/touch-button";
import { TouchInput } from "@/components/domain/mobile/touch-input";
import { OfflineIndicator } from "@/components/domain/mobile/offline-indicator";
import { MobileBottomNav } from "@/components/domain/mobile/mobile-bottom-nav";

export default function MobileCountPage() {
  const t = useTranslations("mobile.count");
  const [warehouseId, setWarehouseId] = useState("");
  const [counts, setCounts] = useState<Record<string, string>>({});

  // Остатки по складу для сверки (system vs fact)
  const { data: balances } = useQuery({
    queryKey: ["balances", warehouseId],
    queryFn: () => client.get<{ items: any[] }>(`/api/inventory/balances?warehouse_id=${warehouseId}`),
    enabled: Boolean(warehouseId),
  });

  const submit = async () => {
    const lines = Object.entries(counts)
      .filter(([, qty]) => qty !== "")
      .map(([productId, qty]) => ({
        product_id: productId,
        counted_qty: parseFloat(qty),
      }));

    if (lines.length === 0) return;

    try {
      await mobileClient.post("/api/inventory/counts", {
        warehouse_id: warehouseId,
        lines,
      });
      setCounts({});
    } catch {
      // offline-очередь
    }
  };

  return (
    <div className="flex min-h-screen flex-col pb-20">
      <OfflineIndicator />

      <div className="flex-1 space-y-4 p-4">
        <h1 className="text-xl font-bold">{t("title")}</h1>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("section.warehouse")}</CardTitle>
          </CardHeader>
          <CardContent>
            <TouchInput
              placeholder="Warehouse ID"
              value={warehouseId}
              onChange={(e) => setWarehouseId(e.target.value)}
            />
          </CardContent>
        </Card>

        {balances?.items?.map((b) => (
          <Card key={b.product_id}>
            <CardContent className="space-y-2 pt-6">
              <div className="flex justify-between">
                <span className="font-medium">{b.sku ?? b.product_name}</span>
                <span className="text-muted-foreground">
                  {t("systemQty")}: {b.qty_available?.toFixed(3)}
                </span>
              </div>
              <TouchInput
                type="number"
                inputMode="decimal"
                step="0.001"
                placeholder={t("factQty")}
                value={counts[b.product_id] ?? ""}
                onChange={(e) =>
                  setCounts((prev) => ({ ...prev, [b.product_id]: e.target.value }))
                }
              />
            </CardContent>
          </Card>
        ))}

        <TouchButton
          className="w-full"
          disabled={!warehouseId || Object.values(counts).every((q) => q === "")}
          onClick={submit}
        >
          {t("submit")}
        </TouchButton>
      </div>

      <MobileBottomNav active="count" />
    </div>
  );
}