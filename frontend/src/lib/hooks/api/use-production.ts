import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import type { ProductionOrder } from "@/lib/api/types-shim";

export function useProductionOrders() {
  return useQuery({
    queryKey: ["production-orders"],
    queryFn: () => client.get<{ items: ProductionOrder[] }>("/api/production/orders"),
  });
}

export function useOrderEvents(orderId: string | null | undefined) {
  return useQuery({
    queryKey: ["production-events", orderId],
    queryFn: () =>
      client.get<{ events: unknown[] }>(`/api/production/orders/${orderId}/events`),
    enabled: Boolean(orderId),
  });
}

export function useOrderLifecycle() {
  const qc = useQueryClient();
  const invalidate = () => qc.invalidateQueries({ queryKey: ["production-orders"] });

  return {
    start: useMutation({
      mutationFn: (id: string) => client.post(`/api/production/orders/${id}/start`),
      onSuccess: invalidate,
    }),
    complete: useMutation({
      mutationFn: (id: string) => client.post(`/api/production/orders/${id}/complete`),
      onSuccess: invalidate,
    }),
    cancel: useMutation({
      mutationFn: ({ id, reason }: { id: string; reason: string }) =>
        client.post(`/api/production/orders/${id}/cancel`, { reason }),
      onSuccess: invalidate,
    }),
  };
}