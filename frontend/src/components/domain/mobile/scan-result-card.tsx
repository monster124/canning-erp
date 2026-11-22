"use client";

import { useTranslations } from "next-intl";
import { Card } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Package, AlertCircle, Loader2 } from "lucide-react";
import { format } from "@/lib/utils/format";

interface ScanResultCardProps {
  barcode: string;
  product: any;
  isLoading: boolean;
  error: any;
}

export function ScanResultCard({
  barcode,
  product,
  isLoading,
  error,
}: ScanResultCardProps) {
  const t = useTranslations();

  if (isLoading) {
    return (
      <Card className="flex items-center justify-center p-6">
        <Loader2 className="mr-2 h-5 w-5 animate-spin text-primary" />
        <span className="text-sm text-muted-foreground">
          {t("common.loading")}
        </span>
      </Card>
    );
  }

  if (error || (product && product.notFound)) {
    return (
      <Card className="border-destructive/30 bg-destructive/5 p-4">
        <div className="flex items-center gap-2">
          <AlertCircle className="h-5 w-5 text-destructive" />
          <div>
            <p className="font-medium text-destructive">
              {t("product.notFound")}
            </p>
            <p className="text-sm text-muted-foreground">
              Штрихкод: {barcode}
            </p>
          </div>
        </div>
      </Card>
    );
  }

  if (!product) return null;

  return (
    <Card className="p-4">
      <div className="flex items-start gap-3">
        <div className="flex h-12 w-12 items-center justify-center rounded-lg bg-primary/10">
          <Package className="h-6 w-6 text-primary" />
        </div>
        <div className="flex-1">
          <h3 className="font-semibold">{product.name}</h3>
          <p className="text-sm text-muted-foreground">
            SKU: {product.sku}
          </p>
          <div className="mt-2 flex flex-wrap gap-2">
            <Badge variant="secondary">
              {t(`product.type_${product.type}`)}
            </Badge>
            {product.shelfLifeDays && (
              <Badge variant="outline">
                {t("product.shelfLife")}: {product.shelfLifeDays}
              </Badge>
            )}
          </div>
        </div>
      </div>
    </Card>
  );
}