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
import { FefoAllocationView } from "@/components/domain/inventory/fefo-allocation-view";
import { ConfirmDialog } from "@/components/domain/inventory/confirm-dialog";
import type { Product, FefoPreviewResult } from "@/lib/api/types-shim";

export default function MobileIssuePage() {
  const t = useTranslations("mobile.issue");
  const searchParams = useSearchParams();
  const productId = searchParams.get("product");

  const [warehouseId, setWarehouseId] = useState("");
  const [quantity, setQuantity] = useState("");
  const [fefoPreview, setFefoPreview] = useState<FefoPreviewResult | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);

  // Товар
  const { data: product } = useQuery({
    queryKey: ["product", productId],
    queryFn: () => client.get<Product>(`/api/products/${productId}`),
    enabled: Boolean(productId),
  });

  // FEFO-превью
  const { data: preview } = useQuery({
    queryKey: ["fefo-preview-mobile", productId, quantity, warehouseId],
    queryFn: () =>
      client.post<FefoPreviewResult>("/api/inventory/fefo/preview", {
        product_id: productId,
        warehouse_id: warehouseId,
        quantity: parseFloat(quantity),
      }),
    enabled: Boolean(productId && warehouseId && parseFloat(quantity) > 0),
  });

  // ⚠️ АУДИТ-ТОЧКА: производное состояние — ТОЛЬКО через useEffect по product?.id
  useEffect(() => {
    setQuantity("");
    setFefoPreview(null);
  }, [productId]);

  useEffect(() => {
    setFefoPreview(preview ?? null);
  }, [preview]);

  const submit = async () => {
    try {
      await mobileClient.post("/api/inventory/issues", {
        warehouse_id: warehouseId,
        lines: [
          {
            product_id: productId,
            quantity: parseFloat(quantity),
          },
        ],
      });
      setQuantity("");
      setFefoPreview(null);
    } catch {
      // offline-очередь уже позаботилась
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
              <TouchInput
                type="text"
                value={warehouseId}
                onChange={(e) => setWarehouseId(e.target.value)}
              />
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
          </CardContent>
        </Card>

        {fefoPreview && (
          <FefoAllocationView result={fefoPreview} title={t("fefo.previewTitle")} />
        )}

        <TouchButton
          className="w-full"
          disabled={!warehouseId || !productId || parseFloat(quantity) <= 0}
          onClick={() => setConfirmOpen(true)}
        >
          {t("submit")}
        </TouchButton>
      </div>

      {/* Подтверждение списания с партиями */}
      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={t("confirm.title")}
        onConfirm={() => {
          setConfirmOpen(false);
          void submit();
        }}
      >
        {fefoPreview && (
          <>
            <FefoAllocationView result={fefoPreview} compact />
            <p data-testid="confirm-lot-count" className="text-center text-sm text-muted-foreground">
              {t("confirm.lotsCount", { count: fefoPreview.allocations?.length ?? 0 })}
            </p>
          </>
        )}
      </ConfirmDialog>

      <MobileBottomNav active="issue" />
    </div>
  );
}