import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import type { PurchaseOrder } from "@/lib/api/types-shim";

export function usePurchaseOrders() {
  return useQuery({
    queryKey: ["purchase-orders"],
    queryFn: () =>
      client.get<{ items: PurchaseOrder[] }>("/api/procurement/purchase-orders"),
  });
}

export function usePurchaseOrder(id: string | null | undefined) {
  return useQuery({
    queryKey: ["purchase-order", id],
    queryFn: () => client.get<PurchaseOrder>(`/api/procurement/purchase-orders/${id}`),
    enabled: Boolean(id),
  });
}

export function useSendPO() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => client.post(`/api/procurement/purchase-orders/${id}/send`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["purchase-orders"] }),
  });
}

/** Приёмка по PO (UoM-нормализация procurement → inventory — на backend) */
export function useReceivePO() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: {
      purchase_order_id: string;
      receipt_warehouse_id: string;
      lines: { po_line_id: string; qty_received: number }[];
    }) => client.post("/api/procurement/receive", body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["purchase-orders"] });
      qc.invalidateQueries({ queryKey: ["balances"] });
      qc.invalidateQueries({ queryKey: ["receipts"] });
    },
  });
}