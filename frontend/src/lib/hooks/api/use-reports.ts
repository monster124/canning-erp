import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import type { TraceResult } from "@/lib/api/types-shim";

export function useReportSummary(period: "week" | "month" | "quarter") {
  return useQuery({
    queryKey: ["reports", "summary", period],
    queryFn: () => client.get(`/api/reports/summary?period=${period}`),
  });
}

export function useDashboard() {
  return useQuery({
    queryKey: ["dashboard"],
    queryFn: () => client.get("/api/dashboard"),
  });
}

export function useTraceability(params: {
  entityType: "lot" | "product";
  entityId: string | null;
  direction: "forward" | "backward";
  enabled?: boolean;
}) {
  const { entityType, entityId, direction, enabled } = params;
  return useQuery({
    queryKey: ["trace", entityType, entityId, direction],
    queryFn: () =>
      client.get<TraceResult>(
        `/api/reports/traceability/${entityType}/${entityId}?direction=${direction}`
      ),
    enabled: Boolean(enabled ?? entityId),
  });
}

/** Экспорт (Excel/PDF) — blob, не JSON */
export async function exportReport(type: string, format: "xlsx" | "pdf"): Promise<Blob> {
  const res = await fetch(`/api/reports/${type}/export?format=${format}`, {
    credentials: "include",
  });
  if (!res.ok) throw new Error(`export failed: HTTP ${res.status}`);
  return res.blob();
}