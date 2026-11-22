"use client";

import { useTranslations } from "next-intl";
import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { DataTable } from "@/components/data-table/data-table";
import { PageSkeleton } from "@/components/page-skeleton";
import { EmptyState } from "@/components/empty-state";
import { Badge } from "@/components/ui/badge";
import type { ProductionOrder } from "@/lib/api/types-shim";

const STATUS_VARIANT: Record<string, "default" | "secondary" | "destructive" | "outline"> = {
  draft: "outline",
  planned: "secondary",
  in_progress: "default",
  completed: "default",
  cancelled: "destructive",
};

export default function ProductionOrdersPage() {
  const t = useTranslations("production.orders");

  const { data, isLoading, isError } = useQuery({
    queryKey: ["production-orders"],
    queryFn: () => client.get<{ items: ProductionOrder[] }>(`/api/production/orders`),
  });

  const columns = [
    { key: "orderNumber", header: t("table.orderNumber") },
    { key: "productName", header: t("table.product") },
    { key: "quantity", header: t("table.qty") },
    {
      key: "plannedStart",
      header: t("table.plannedStart"),
      render: (o: ProductionOrder) => (o.plannedStart ? new Date(o.plannedStart).toLocaleDateString() : "—"),
    },
    {
      key: "status",
      header: t("table.status"),
      render: (o: ProductionOrder) => (
        <Badge variant={STATUS_VARIANT[o.status] ?? "secondary"}>{t(`status.${o.status}`)}</Badge>
      ),
    },
  ];

  return (
    <div className="space-y-4">
      <h1 className="text-2xl font-bold">{t("title")}</h1>

      {isLoading ? (
        <PageSkeleton rows={8} />
      ) : isError || !data?.items?.length ? (
        <EmptyState title={t("empty.title")} description={t("empty.description")} />
      ) : (
        <DataTable data={data.items} columns={columns} totalCount={data.items.length} />
      )}
    </div>
  );
}