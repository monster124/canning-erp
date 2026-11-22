"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { useQuery } from "@tanstack/react-query";
import { useDebounce } from "use-debounce";
import { client } from "@/lib/api/client";
import { DataTable } from "@/components/data-table/data-table";
import { PageSkeleton } from "@/components/page-skeleton";
import { EmptyState } from "@/components/empty-state";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { Product } from "@/lib/api/types-shim";

export default function ProductsPage() {
  const t = useTranslations("products");
  const [search, setSearch] = useState("");
  const [debouncedSearch] = useDebounce(search, 300);

  const { data, isLoading, isError } = useQuery({
    queryKey: ["products", debouncedSearch],
    queryFn: () => client.get<{ items: Product[]; total: number }>(`/api/products?search=${encodeURIComponent(debouncedSearch)}`),
  });

  const columns = [
    { key: "sku", header: t("table.sku") },
    { key: "name", header: t("table.name") },
    { key: "productType", header: t("table.type") },
    { key: "uom", header: t("table.uom"), render: (p: Product) => p.inventoryUom?.code ?? "—" },
    {
      key: "isActive",
      header: t("table.status"),
      render: (p: Product) => (
        <Badge variant={p.isActive ? "default" : "secondary"}>
          {p.isActive ? t("status.active") : t("status.inactive")}
        </Badge>
      ),
    },
    { key: "createdAt", header: t("table.createdAt"), render: (p: Product) => new Date(p.createdAt).toLocaleDateString() },
  ];

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-4">
        <h1 className="text-2xl font-bold">{t("title")}</h1>
        <Button asChild>
          <a href="/masters/products/new">{t("actions.create")}</a>
        </Button>
      </div>

      <Input
        placeholder={t("search.placeholder")}
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        className="max-w-sm"
      />

      {isLoading ? (
        <PageSkeleton rows={5} />
      ) : isError || !data?.items?.length ? (
        <EmptyState title={t("empty.title")} description={t("empty.description")} />
      ) : (
        <DataTable
          data={data.items}
          columns={columns}
          totalCount={data.total}
        />
      )}
    </div>
  );
}