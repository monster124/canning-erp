import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import type { IssueDocument, FefoPreviewResult } from "@/lib/api/types-shim";

export function useIssues() {
  return useQuery({
    queryKey: ["issues"],
    queryFn: () => client.get<{ items: IssueDocument[] }>("/api/inventory/issues"),
  });
}

export interface IssueLineInput {
  product_id: string;
  quantity: number;
  uom_id?: string | null;
  lot_id?: string | null;
}

export function useCreateIssue() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: {
      warehouse_id: string;
      location_id?: string | null;
      lines: IssueLineInput[];
    }) => client.post("/api/inventory/issues", body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["issues"] });
      qc.invalidateQueries({ queryKey: ["balances"] });
    },
  });
}

export function useConfirmIssue() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => client.post(`/api/inventory/issues/${id}/confirm`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["issues"] });
      qc.invalidateQueries({ queryKey: ["balances"] });
    },
  });
}

/** FEFO-превью (без списания, Read Committed) */
export function useFefoPreview(params: {
  productId: string | null;
  warehouseId: string | null;
  quantity: number;
  uomId?: string | null;
  locationId?: string | null;
  enabled?: boolean;
}) {
  const { productId, warehouseId, quantity, uomId, locationId, enabled } = params;
  return useQuery({
    queryKey: ["fefo-preview", productId, warehouseId, quantity, uomId, locationId],
    queryFn: () =>
      client.post<FefoPreviewResult>("/api/inventory/fefo/preview", {
        product_id: productId,
        warehouse_id: warehouseId,
        location_id: locationId ?? null,
        quantity,
        uom_id: uomId ?? null,
      }),
    enabled: Boolean(enabled ?? (productId && warehouseId && quantity > 0)),
  });
}