"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { WarehouseSelect, SupplierSelect } from "@/components/form/selects";
import { ProductAsyncSelect } from "@/components/form/async-select";
import { useToast } from "@/lib/hooks/use-toast";

interface ReceiptLineDraft {
  productId: string;
  quantity: string;
  lotNumber: string;
  expiryDate: string;
  unitCost: string;
}

export default function NewReceiptPage() {
  const t = useTranslations("inventory.receipts.form");
  const router = useRouter();
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [warehouseId, setWarehouseId] = useState("");
  const [supplierId, setSupplierId] = useState("");
  const [lines, setLines] = useState<ReceiptLineDraft[]>([
    { productId: "", quantity: "", lotNumber: "", expiryDate: "", unitCost: "" },
  ]);

  const createMutation = useMutation({
    mutationFn: () =>
      client.post("/api/inventory/receipts", {
        warehouse_id: warehouseId,
        supplier_id: supplierId,
        lines: lines.map((l) => ({
          product_id: l.productId,
          quantity: parseFloat(l.quantity) || 0,
          lot_number: l.lotNumber || null,
          expiry_date: l.expiryDate || null,
          unit_cost: parseFloat(l.unitCost) || null,
        })),
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["receipts"] });
      toast({ title: t("success") });
      router.push("/inventory/receipts");
    },
    onError: (err: any) => toast({ title: t("error"), description: err?.message, variant: "destructive" }),
  });

  const updateLine = (idx: number, patch: Partial<ReceiptLineDraft>) =>
    setLines((prev) => prev.map((l, i) => (i === idx ? { ...l, ...patch } : l)));

  const isValid =
    warehouseId &&
    supplierId &&
    lines.every((l) => l.productId && parseFloat(l.quantity) > 0);

  return (
    <div className="mx-auto max-w-4xl space-y-4">
      <h1 className="text-2xl font-bold">{t("title")}</h1>

      <Card>
        <CardHeader>
          <CardTitle>{t("section.header")}</CardTitle>
        </CardHeader>
        <CardContent className="grid gap-4 sm:grid-cols-2">
          <div className="space-y-2">
            <Label>{t("warehouse")}</Label>
            <WarehouseSelect value={warehouseId} onChange={setWarehouseId} />
          </div>
          <div className="space-y-2">
            <Label>{t("supplier")}</Label>
            <SupplierSelect value={supplierId} onChange={setSupplierId} />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t("section.lines")}</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          {lines.map((line, idx) => (
            <div key={idx} className="grid gap-3 rounded-md border p-3 sm:grid-cols-6">
              <div className="sm:col-span-2">
                <Label>{t("product")}</Label>
                <ProductAsyncSelect
                  value={line.productId}
                  onChange={(v) => updateLine(idx, { productId: v })}
                />
              </div>
              <div>
                <Label>{t("quantity")}</Label>
                <Input
                  type="number"
                  step="0.001"
                  min="0"
                  value={line.quantity}
                  onChange={(e) => updateLine(idx, { quantity: e.target.value })}
                />
              </div>
              <div>
                <Label>{t("lotNumber")}</Label>
                <Input value={line.lotNumber} onChange={(e) => updateLine(idx, { lotNumber: e.target.value })} />
              </div>
              <div>
                <Label>{t("expiryDate")}</Label>
                <Input
                  type="date"
                  value={line.expiryDate}
                  onChange={(e) => updateLine(idx, { expiryDate: e.target.value })}
                />
              </div>
              <div>
                <Label>{t("unitCost")}</Label>
                <Input
                  type="number"
                  step="0.01"
                  min="0"
                  value={line.unitCost}
                  onChange={(e) => updateLine(idx, { unitCost: e.target.value })}
                />
              </div>
            </div>
          ))}

          <div className="flex gap-2">
            <Button
              type="button"
              variant="outline"
              onClick={() => setLines((prev) => [...prev, { productId: "", quantity: "", lotNumber: "", expiryDate: "", unitCost: "" }])}
            >
              {t("addLine")}
            </Button>
            <Button
              type="button"
              variant="ghost"
              onClick={() => setLines((prev) => (prev.length > 1 ? prev.slice(0, -1) : prev))}
            >
              {t("removeLastLine")}
            </Button>
          </div>
        </CardContent>
      </Card>

      <div className="flex gap-2">
        <Button onClick={() => createMutation.mutate()} disabled={!isValid || createMutation.isPending}>
          {createMutation.isPending ? t("saving") : t("save")}
        </Button>
        <Button variant="outline" onClick={() => router.back()}>
          {t("cancel")}
        </Button>
      </div>
    </div>
  );
}