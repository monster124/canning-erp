"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { BarcodeScanner } from "@/components/domain/mobile/barcode-scanner";
import { TouchButton } from "@/components/domain/mobile/touch-button";
import { OfflineIndicator } from "@/components/domain/mobile/offline-indicator";
import { MobileBottomNav } from "@/components/domain/mobile/mobile-bottom-nav";
import type { Product } from "@/lib/api/types-shim";

export default function MobileScanPage() {
  const t = useTranslations("mobile.scan");
  const router = useRouter();

  const [scannedCode, setScannedCode] = useState<string | null>(null);
  const [product, setProduct] = useState<Product | null>(null);

  // Поиск товара по SKU/баркоду — через useQuery по scannedCode
  const { data: foundProduct } = useQuery({
    queryKey: ["product-by-code", scannedCode],
    queryFn: () => client.get<Product>(`/api/products/by-code/${encodeURIComponent(scannedCode!)}`),
    enabled: Boolean(scannedCode),
    retry: false,
  });

  // ⚠️ АУДИТ-ТОЧКА: НИКАКОГО setState в render!
  // Производное состояние — только через useEffect по product?.id
  useEffect(() => {
    setProduct(foundProduct ?? null);
  }, [foundProduct]);

  return (
    <div className="flex min-h-screen flex-col pb-20">
      <OfflineIndicator />

      <div className="flex-1 space-y-4 p-4">
        <h1 className="text-xl font-bold">{t("title")}</h1>

        <BarcodeScanner
          onScan={(code) => setScannedCode(code)}
          label={t("scanner.label")}
        />

        {scannedCode && (
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("scanned")}</CardTitle>
            </CardHeader>
            <CardContent>
              <p className="font-mono">{scannedCode}</p>
            </CardContent>
          </Card>
        )}

        {product && (
          <Card data-testid="scanned-product">
            <CardHeader>
              <CardTitle className="text-base">{product.name}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-1 text-sm">
              <p className="text-muted-foreground">SKU: {product.sku}</p>
              <p>{t("product.found")}</p>

              <div className="grid grid-cols-2 gap-2 pt-2">
                <TouchButton
                  onClick={() => router.push(`/mobile/receive?product=${product.id}`)}
                >
                  {t("actions.receive")}
                </TouchButton>
                <TouchButton
                  onClick={() => router.push(`/mobile/issue?product=${product.id}`)}
                >
                  {t("actions.issue")}
                </TouchButton>
              </div>
            </CardContent>
          </Card>
        )}

        {scannedCode && !product && (
          <Card className="border-destructive">
            <CardContent className="pt-6 text-center text-sm text-destructive">
              {t("notFound")}
            </CardContent>
          </Card>
        )}
      </div>

      <MobileBottomNav active="scan" />
    </div>
  );
}