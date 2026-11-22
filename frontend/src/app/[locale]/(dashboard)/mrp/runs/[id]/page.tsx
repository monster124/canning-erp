"use client";

import { useParams } from "next/navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import { apiClient } from "@/lib/api/client";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { useToast } from "@/lib/hooks/use-toast";
import { Can } from "@/lib/auth/rbac";
import { format } from "@/lib/utils/format";
import { Check, X, Loader2 } from "lucide-react";

interface MRPRecommendation {
  id: string;
  productId: string;
  productName?: string;
  supplierName?: string;
  totalNetQty: number;
  roundedOrderQty: number;
  unitPrice: number;
  totalCost: number;
  leadTimeDays: number;
  latestOrderDate: string;
  status: "draft" | "approved" | "rejected" | "auto_approved";
}

export default function MRPRunPage() {
  const { id } = useParams<{ id: string }>();
  const t = useTranslations("mrp");
  const toast = useToast();
  const qc = useQueryClient();

  const { data: recs, isLoading } = useQuery({
    queryKey: ["mrp", id, "recommendations"],
    queryFn: () =>
      apiClient.get<{ data: MRPRecommendation[] }>(
        `/mrp/runs/${id}/recommendations?status=draft&limit=200`,
      ),
  });

  // Approve → теперь создаёт PO (не receipt)
  const approveMutation = useMutation({
    mutationFn: (recId: string) =>
      apiClient.post<{ purchase_order_id: string; po_number: string }>(
        `/mrp/recommendations/${recId}/approve`,
      ),
    onSuccess: (result) => {
      toast.success(t("poCreated", { poNumber: result.po_number }));
      qc.invalidateQueries({ queryKey: ["mrp", id] });
    },
    onError: (err: any) =>
      toast.error(err?.apiError?.error || t("approveFailed")),
  });

  const rejectMutation = useMutation({
    mutationFn: (recId: string) =>
      apiClient.post(`/mrp/recommendations/${recId}/reject`, { reason: "manual" }),
    onSuccess: () => {
      toast.success(t("rejected"));
      qc.invalidateQueries({ queryKey: ["mrp", id] });
    },
  });

  if (isLoading) {
    return (
      <Card className="flex min-h-[200px] items-center justify-center">
        <Loader2 className="h-6 w-6 animate-spin text-primary" />
      </Card>
    );
  }

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold">{t("recommendations")}</h1>

      <div className="space-y-2">
        {(recs?.data ?? []).map((rec) => (
          <Card key={rec.id} className="flex flex-wrap items-center justify-between gap-4 p-4">
            <div className="min-w-0 flex-1">
              <p className="font-medium">{rec.productName ?? rec.productId}</p>
              <p className="text-sm text-muted-foreground">
                {rec.supplierName} • {t("netQty")}: {format.number(rec.totalNetQty)} →{" "}
                {t("orderQty")}: {format.number(rec.roundedOrderQty)}
              </p>
              <p className="text-xs text-muted-foreground">
                {t("latestOrderDate")}: {format.date(rec.latestOrderDate)} •{" "}
                {t("totalCost")}: {format.currency(rec.totalCost)}
              </p>
            </div>

            {rec.status === "draft" ? (
              <div className="flex gap-2">
                <Can permission="mrp.approve">
                  <Button
                    size="sm"
                    onClick={() => approveMutation.mutate(rec.id)}
                    disabled={approveMutation.isPending}
                    data-testid={`approve-rec-${rec.id}`}
                  >
                    {approveMutation.isPending ? (
                      <Loader2 className="h-4 w-4 animate-spin" />
                    ) : (
                      <Check className="mr-1 h-4 w-4" />
                    )}
                    {t("approve")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => rejectMutation.mutate(rec.id)}
                  >
                    <X className="mr-1 h-4 w-4" />
                    {t("reject")}
                  </Button>
                </Can>
              </div>
            ) : (
              <Badge variant={rec.status === "approved" ? "default" : "destructive"}>
                {t(`status_${rec.status}`)}
              </Badge>
            )}
          </Card>
        ))}
        {(recs?.data ?? []).length === 0 && (
          <Card className="p-8 text-center text-sm text-muted-foreground">
            {t("noRecommendations")}
          </Card>
        )}
      </div>
    </div>
  );
}