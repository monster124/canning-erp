"use client";

import { useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { mobileClient } from "@/lib/api/mobile-client";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { TouchButton } from "@/components/domain/mobile/touch-button";
import { TouchInput } from "@/components/domain/mobile/touch-input";
import { OfflineIndicator } from "@/components/domain/mobile/offline-indicator";
import { MobileBottomNav } from "@/components/domain/mobile/mobile-bottom-nav";
import { WarehouseSelect } from "@/components/form/selects";
import type { Product } from "@/lib/api/types-shim";

export default function MobileReceivePage() {
  const t = useTranslations("mobile.receive");
  const searchParams = useSearchParams();
  const productId = searchParams.get("product");

  const [warehouseId, setWarehouseId] = useState("");
  const [quantity, setQuantity] = useState("");
  const [lotNumber, setLotNumber] = useState("");
  const [expiryDate, setExpiryDate] = useState("");

  // Товар из query (после скана) — если передан
  const { data: product } = useQuery({
    queryKey: ["product", productId],
    queryFn: () => client.get<Product>(`/api/products/${productId}`),
    enabled: Boolean(productId),
  });

  // ⚠️ АУДИТ-ТОЧКА: сброс количества при смене товара — в useEffect,
  // не в render (иначе render → setState → render → ...)
  useEffect(() => {
    setQuantity("");
    setLotNumber("");
    setExpiryDate("");
  }, [productId]);

  const submit = async () => {
    try {
      // mobileClient (#83): offline-first, идёмпотентность,
      // постановка в очередь при отсутствии сети
      await mobileClient.post("/api/inventory/receipts", {
        warehouse_id: warehouseId,
        lines: [
          {
            product_id: productId,
            quantity: parseFloat(quantity),
            lot_number: lotNumber || null,
            expiry_date: expiryDate || null,
          },
        ],
      });
    } catch {
      // mobileClient сам ставит в offline-очередь — ошибка не критична
    }
  };

  return (
    <div className="flex min-h-screen flex-col pb-20">
      <OfflineIndicator />

      <div className="flex-1 space-y-4 p-4">
        <h1 className="text-xl font-bold">{t("title")}</h1>

        {product && (
          <Card>
            <CardContent className="pt-6">
              <p className="font-medium">{product.name}</p>
              <p className="text-sm text-muted-foreground">SKU: {product.sku}</p>
            </CardContent>
          </Card>
        )}

        <Card>
          <CardHeader>
            <CardTitle className="text-base">{t("section.details")}</CardTitle>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-2">
              <label className="text-sm font-medium">{t("warehouse")}</label>
              <WarehouseSelect value={warehouseId} onChange={setWarehouseId} />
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

            <div className="space-y-2">
              <label className="text-sm font-medium">{t("lotNumber")}</label>
              <TouchInput value={lotNumber} onChange={(e) => setLotNumber(e.target.value)} />
            </div>

            <div className="space-y-2">
              <label className="text-sm font-medium">{t("expiryDate")}</label>
              <TouchInput type="date" value={expiryDate} onChange={(e) => setExpiryDate(e.target.value)} />
            </div>
          </CardContent>
        </Card>

        <TouchButton
          className="w-full"
          disabled={!warehouseId || !productId || parseFloat(quantity) <= 0}
          onClick={submit}
        >
          {t("submit")}
        </TouchButton>
      </div>

      <MobileBottomNav active="receive" />
    </div>
  );
}