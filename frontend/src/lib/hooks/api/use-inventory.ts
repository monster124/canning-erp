import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import type { StockBalance, ExpiryTriageRow } from "@/lib/api/types-shim";

export function useBalances(warehouseId?: string) {
  return useQuery({
    queryKey: ["balances", warehouseId ?? "all"],
    queryFn: () =>
      client.get<{ items: StockBalance[] }>(
        `/api/inventory/balances${warehouseId ? `?warehouse_id=${warehouseId}` : ""}`
      ),
  });
}

export function useExpiryTriage(limit = 5) {
  return useQuery({
    queryKey: ["expiry-triage", limit],
    queryFn: () =>
      client.get<{ items: ExpiryTriageRow[] }>(
        `/api/inventory/expiry-triage?limit=${limit}`
      ),
  });
}