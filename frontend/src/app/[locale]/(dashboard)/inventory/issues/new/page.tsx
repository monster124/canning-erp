"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { WarehouseSelect, LocationSelect } from "@/components/form/selects";
import { ProductAsyncSelect } from "@/components/form/async-select";
import { FefoAllocationView } from "@/components/domain/inventory/fefo-allocation-view";
import { ConfirmDialog } from "@/components/domain/inventory/confirm-dialog";
import { useToast } from "@/lib/hooks/use-toast";
import type { FefoPreviewResult } from "@/lib/api/types-shim";

interface IssueLineDraft {
  productId: string;
  quantity: string;
  uomId: string;
}

export default function NewIssuePage() {
  const t = useTranslations("inventory.issues.form");
  const router = useRouter();
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [warehouseId, setWarehouseId] = useState("");
  const [locationId, setLocationId] = useState("");
  const [lines, setLines] = useState<IssueLineDraft[]>([{ productId: "", quantity: "", uomId: "" }]);
  const [fefoPreview, setFefoPreview] = useState<FefoPreviewResult | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);

  const firstLine = lines[0];

  // ── FEFO-превью: эффект по productId+qty (НЕ setState в render!) ──
  const { data: preview } = useQuery({
    queryKey: ["fefo-preview", firstLine?.productId, firstLine?.quantity, warehouseId, locationId],
    queryFn: () =>
      client.post<FefoPreviewResult>("/api/inventory/fefo/preview", {
        product_id: firstLine.productId,
        warehouse_id: warehouseId,
        location_id: locationId || null,
        quantity: parseFloat(firstLine.quantity),
        uom_id: firstLine.uomId || null,
      }),
    enabled:
      Boolean(firstLine?.productId && warehouseId && parseFloat(firstLine?.quantity) > 0),
  });

  // Синхронизируем preview в state ТОЛЬКО через useEffect
  useEffect(() => {
    setFefoPreview(preview ?? null);
  }, [preview]);

  const createMutation = useMutation({
    mutationFn: () =>
      client.post("/api/inventory/issues", {
        warehouse_id: warehouseId,
        location_id: locationId || null,
        lines: lines.map((l) => ({
          product_id: l.productId,
          quantity: parseFloat(l.quantity),
          uom_id: l.uomId || null,
        })),
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["issues"] });
      toast({ title: t("success") });
      router.push("/inventory/issues");
    },
    onError: (err: any) => toast({ title: t("error"), description: err?.message, variant: "destructive" }),
  });

  const updateLine = (idx: number, patch: Partial<IssueLineDraft>) =>
    setLines((prev) => prev.map((l, i) => (i === idx ? { ...l, ...patch } : l)));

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
            <Label>{t("location")}</Label>
            <LocationSelect warehouseId={warehouseId} value={locationId} onChange={setLocationId} allowClear />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t("section.lines")}</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          {lines.map((line, idx) => (
            <div key={idx} className="grid gap-3 rounded-md border p-3 sm:grid-cols-3">
              <div>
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
                <Label>{t("uom")}</Label>
                <Input value={line.uomId} onChange={(e) => updateLine(idx, { uomId: e.target.value })} />
              </div>
            </div>
          ))}

          <Button
            type="button"
            variant="outline"
            onClick={() => setLines((prev) => [...prev, { productId: "", quantity: "", uomId: "" }])}
          >
            {t("addLine")}
          </Button>
        </CardContent>
      </Card>

      {/* FEFO-превью: какие партии будут списаны */}
      {fefoPreview && (
        <FefoAllocationView
          result={fefoPreview}
          title={t("fefo.previewTitle")}
        />
      )}

      <div className="flex gap-2">
        <Button
          onClick={() => setConfirmOpen(true)}
          disabled={
            !warehouseId ||
            !lines.every((l) => l.productId && parseFloat(l.quantity) > 0) ||
            createMutation.isPending
          }
        >
          {createMutation.isPending ? t("saving") : t("issue")}
        </Button>
        <Button variant="outline" onClick={() => router.back()}>
          {t("cancel")}
        </Button>
      </div>

      {/* Подтверждение с партиями (confirmIssueWithLots) */}
      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={t("confirm.title")}
        onConfirm={() => {
          setConfirmOpen(false);
          createMutation.mutate();
        }}
      >
        {fefoPreview && <FefoAllocationView result={fefoPreview} compact />}
      </ConfirmDialog>
    </div>
  );
}