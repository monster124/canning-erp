"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { DataTable } from "@/components/data-table/data-table";
import { PageSkeleton } from "@/components/page-skeleton";
import { EmptyState } from "@/components/empty-state";
import { Badge } from "@/components/ui/badge";
import { WarehouseSelect } from "@/components/form/selects";
import type { StockBalance } from "@/lib/api/types-shim";

export default function BalancesPage() {
  const t = useTranslations("inventory.balances");
  const [warehouseId, setWarehouseId] = useState<string>("");

  const { data, isLoading, isError } = useQuery({
    queryKey: ["balances", warehouseId],
    queryFn: () =>
      client.get<{ items: StockBalance[] }>(`/api/inventory/balances${warehouseId ? `?warehouse_id=${warehouseId}` : ""}`),
  });

  const columns = [
    { key: "sku", header: t("table.sku") },
    { key: "productName", header: t("table.product") },
    { key: "warehouse", header: t("table.warehouse") },
    { key: "qtyAvailable", header: t("table.available") },
    { key: "qtyReserved", header: t("table.reserved") },
    {
      key: "qtyFree",
      header: t("table.free"),
      render: (b: StockBalance) => (b.qtyAvailable - b.qtyReserved).toFixed(3),
    },
    {
      key: "value",
      header: t("table.value"),
      render: (b: StockBalance) =>
        b.wacValue != null ? `${b.wacValue.toFixed(2)} €` : "—",
    },
  ];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-2xl font-bold">{t("title")}</h1>
        <div className="w-64">
          <WarehouseSelect value={warehouseId} onChange={setWarehouseId} allowClear />
        </div>
      </div>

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