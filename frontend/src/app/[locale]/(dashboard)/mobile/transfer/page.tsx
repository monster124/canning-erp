"use client";

import { useState } from "react";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { mobileClient } from "@/lib/api/mobile-client";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { TouchButton } from "@/components/domain/mobile/touch-button";
import { TouchInput } from "@/components/domain/mobile/touch-input";
import { OfflineIndicator } from "@/components/domain/mobile/offline-indicator";
import { MobileBottomNav } from "@/components/domain/mobile/mobile-bottom-nav";

export default function MobileTransferPage() {
  const t = useTranslations("mobile.transfer");
  const searchParams = useSearchParams();
  const productId = searchParams.get("product");

  const [fromWarehouse, setFromWarehouse] = useState("");
  const [toWarehouse, setToWarehouse] = useState("");
  const [quantity, setQuantity] = useState("");

  const submit = async () => {
    try {
      await mobileClient.post("/api/inventory/transfers", {
        from_warehouse_id: fromWarehouse,
        to_warehouse_id: toWarehouse,
        lines: [{ product_id: productId, quantity: parseFloat(quantity) }],
      });
      setQuantity("");
    } catch {
      // offline-очередь
    }
  };

  const sameWarehouse = fromWarehouse && fromWarehouse === toWarehouse;

  return (
    <div className="flex min-h-screen flex-col pb-20">
      <OfflineIndicator />

      <div className="flex-1 space-y-4 p-4">
        <h1 className="text-xl font-bold">{t("title")}</h1>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("section.details")}</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-2">
              <label className="text-sm font-medium">{t("from")}</label>
              <TouchInput value={fromWarehouse} onChange={(e) => setFromWarehouse(e.target.value)} />
            </div>
            <div className="space-y-2">
              <label className="text-sm font-medium">{t("to")}</label>
              <TouchInput value={toWarehouse} onChange={(e) => setToWarehouse(e.target.value)} />
            </div>
            <div className="space-y-2">
              <label className="text-sm font-medium">{t("quantity")}</label>
              <TouchInput
                type="number"
                inputMode="decimal"
                step="0.001"
                value={quantity}
                onChange={(e) => setQuantity(e.target.value)}
              />
            </div>

            {sameWarehouse && (
              <p className="text-sm text-destructive" role="alert">
                {t("sameWarehouseError")}
              </p>
            )}
          </CardContent>
        </Card>

        <TouchButton
          className="w-full"
          disabled={
            !productId ||
            !fromWarehouse ||
            !toWarehouse ||
            sameWarehouse ||
            parseFloat(quantity) <= 0
          }
          onClick={submit}
        >
          {t("submit")}
        </TouchButton>
      </div>

      <MobileBottomNav active="transfer" />
    </div>
  );
}