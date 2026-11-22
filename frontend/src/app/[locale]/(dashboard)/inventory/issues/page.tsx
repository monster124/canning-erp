"use client";

import { useTranslations } from "next-intl";
import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { DataTable } from "@/components/data-table/data-table";
import { PageSkeleton } from "@/components/page-skeleton";
import { EmptyState } from "@/components/empty-state";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { IssueDocument } from "@/lib/api/types-shim";

const STATUS_VARIANT: Record<string, "default" | "secondary" | "destructive"> = {
  draft: "secondary",
  confirmed: "default",
  cancelled: "destructive",
};

export default function IssuesPage() {
  const t = useTranslations("inventory.issues");

  const { data, isLoading, isError } = useQuery({
    queryKey: ["issues"],
    queryFn: () => client.get<{ items: IssueDocument[] }>(`/api/inventory/issues`),
  });

  const columns = [
    { key: "docNumber", header: t("table.docNumber") },
    { key: "docDate", header: t("table.date"), render: (d: IssueDocument) => new Date(d.docDate).toLocaleDateString() },
    { key: "warehouse", header: t("table.warehouse") },
    { key: "linesCount", header: t("table.lines") },
    {
      key: "status",
      header: t("table.status"),
      render: (d: IssueDocument) => (
        <Badge variant={STATUS_VARIANT[d.status] ?? "secondary"}>{t(`status.${d.status}`)}</Badge>
      ),
    },
  ];

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-4">
        <h1 className="text-2xl font-bold">{t("title")}</h1>
        <Button asChild>
          <a href="/inventory/issues/new">{t("actions.create")}</a>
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