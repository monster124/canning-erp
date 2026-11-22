"use client";

import { useTranslations } from "next-intl";
import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { DataTable } from "@/components/data-table/data-table";
import { PageSkeleton } from "@/components/page-skeleton";
import { EmptyState } from "@/components/empty-state";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { ReceiptDocument } from "@/lib/api/types-shim";

const STATUS_VARIANT: Record<string, "default" | "secondary" | "destructive"> = {
  draft: "secondary",
  confirmed: "default",
  cancelled: "destructive",
};

export default function ReceiptsPage() {
  const t = useTranslations("inventory.receipts");

  const { data, isLoading, isError } = useQuery({
    queryKey: ["receipts"],
    queryFn: () => client.get<{ items: ReceiptDocument[] }>(`/api/inventory/receipts`),
  });

  const columns = [
    { key: "docNumber", header: t("table.docNumber") },
    { key: "docDate", header: t("table.date"), render: (d: ReceiptDocument) => new Date(d.docDate).toLocaleDateString() },
    { key: "supplier", header: t("table.supplier") },
    { key: "warehouse", header: t("table.warehouse") },
    { key: "linesCount", header: t("table.lines") },
    {
      key: "status",
      header: t("table.status"),
      render: (d: ReceiptDocument) => (
        <Badge variant={STATUS_VARIANT[d.status] ?? "secondary"}>{t(`status.${d.status}`)}</Badge>
      ),
    },
  ];

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-4">
        <h1 className="text-2xl font-bold">{t("title")}</h1>
        <Button asChild>
          <a href="/inventory/receipts/new">{t("actions.create")}</a>
        </Button>
      </div>

      {isLoading ? (
        <PageSkeleton rows={6} />
      ) : isError || !data?.items?.length ? (
        <EmptyState title={t("empty.title")} description={t("empty.description")} />
      ) : (
        <DataTable data={data.items} columns={columns} totalCount={data.items.length} />
      )}
    </div>
  );
}