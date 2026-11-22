"use client";

import { useTranslations } from "next-intl";
import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { DataTable } from "@/components/data-table/data-table";
import { PageSkeleton } from "@/components/page-skeleton";
import { EmptyState } from "@/components/empty-state";
import { Badge } from "@/components/ui/badge";
import type { PurchaseOrder } from "@/lib/api/types-shim";

const STATUS_VARIANT: Record<string, "default" | "secondary" | "destructive" | "outline"> = {
  draft: "outline",
  sent: "secondary",
  confirmed: "default",
  received: "default",
  cancelled: "destructive",
  closed: "secondary",
};

export default function ProcurementOrdersPage() {
  const t = useTranslations("procurement.orders");

  const { data, isLoading, isError } = useQuery({
    queryKey: ["purchase-orders"],
    queryFn: () => client.get<{ items: PurchaseOrder[] }>(`/api/procurement/purchase-orders`),
  });

  const columns = [
    { key: "poNumber", header: t("table.poNumber") },
    { key: "supplier", header: t("table.supplier") },
    { key: "expectedDate", header: t("table.expectedDate"), render: (po: PurchaseOrder) => po.expectedDate ? new Date(po.expectedDate).toLocaleDateString() : "—" },
    { key: "totalValue", header: t("table.total"), render: (po: PurchaseOrder) => `${po.totalValue?.toFixed(2) ?? "—"} ${po.currency ?? ""}` },
    { key: "linesCount", header: t("table.lines") },
    {
      key: "status",
      header: t("table.status"),
      render: (po: PurchaseOrder) => (
        <Badge variant={STATUS_VARIANT[po.status] ?? "secondary"}>{t(`status.${po.status}`)}</Badge>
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