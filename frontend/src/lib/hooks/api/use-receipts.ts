import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import type { ReceiptDocument } from "@/lib/api/types-shim";

export function useReceipts() {
  return useQuery({
    queryKey: ["receipts"],
    queryFn: () => client.get<{ items: ReceiptDocument[] }>("/api/inventory/receipts"),
  });
}

export interface ReceiptLineInput {
  product_id: string;
  quantity: number;
  lot_number?: string | null;
  expiry_date?: string | null;
  unit_cost?: number | null;
}

export function useCreateReceipt() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { warehouse_id: string; supplier_id: string; lines: ReceiptLineInput[] }) =>
      client.post("/api/inventory/receipts", body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["receipts"] });
      qc.invalidateQueries({ queryKey: ["balances"] });
    },
  });
}

export function useConfirmReceipt() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => client.post(`/api/inventory/receipts/${id}/confirm`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["receipts"] });
      qc.invalidateQueries({ queryKey: ["balances"] });
    },
  });
}