import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { client } from "@/lib/api/client";

export function useMrpRuns() {
  return useQuery({
    queryKey: ["mrp-runs"],
    queryFn: () => client.get<{ items: unknown[] }>("/api/mrp/runs"),
  });
}

export function useMrpRecommendations(runId: string | null | undefined) {
  return useQuery({
    queryKey: ["mrp-recommendations", runId],
    queryFn: () =>
      client.get<{ items: unknown[] }>(`/api/mrp/runs/${runId}/recommendations`),
    enabled: Boolean(runId),
  });
}

export function useRunMrp() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { horizon_days: number }) => client.post("/api/mrp/run", body),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["mrp-runs"] }),
  });
}

/** Approve → 201 + { purchase_order_id, po_number } (Шаг 12) */
export function useApproveRecommendation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (recId: string) =>
      client.post<{ purchase_order_id: string; po_number: string }>(
        `/api/mrp/recommendations/${recId}/approve`
      ),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["mrp-recommendations"] });
      qc.invalidateQueries({ queryKey: ["purchase-orders"] });
    },
  });
}

export function useRejectRecommendation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ recId, reason }: { recId: string; reason: string }) =>
      client.post(`/api/mrp/recommendations/${recId}/reject`, { reason }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["mrp-recommendations"] }),
  });
}