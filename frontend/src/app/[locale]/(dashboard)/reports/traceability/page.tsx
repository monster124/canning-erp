"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { useQuery } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import { PageSkeleton } from "@/components/page-skeleton";
import { EmptyState } from "@/components/empty-state";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { TraceTreeView } from "@/components/domain/reports/trace-tree-view";
import type { TraceResult, TraceDirection } from "@/lib/api/types-shim";

export default function TraceabilityPage() {
  const t = useTranslations("traceability");

  const [entityType, setEntityType] = useState<"lot" | "product">("lot");
  const [entityId, setEntityId] = useState("");
  const [direction, setDirection] = useState<TraceDirection>("forward");
  const [submitted, setSubmitted] = useState<{ entityType: string; entityId: string; direction: TraceDirection } | null>(null);

  const { data, isLoading, isError } = useQuery({
    queryKey: ["trace", submitted?.entityType, submitted?.entityId, submitted?.direction],
    queryFn: () =>
      client.get<TraceResult>(
        `/api/reports/traceability/${submitted!.entityType}/${submitted!.entityId}?direction=${submitted!.direction}`
      ),
    enabled: Boolean(submitted?.entityId),
  });

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold">{t("title")}</h1>

      <Card>
        <CardHeader>
          <CardTitle>{t("search.title")}</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-3">
            <div className="space-y-2">
              <Label>{t("search.entityType")}</Label>
              <Tabs value={entityType} onValueChange={(v) => setEntityType(v as typeof entityType)}>
                <TabsList>
                  <TabsTrigger value="lot">{t("search.lot")}</TabsTrigger>
                  <TabsTrigger value="product">{t("search.product")}</TabsTrigger>
                </TabsList>
              </Tabs>
            </div>
            <div className="space-y-2">
              <Label>{t("search.entityId")}</Label>
              <Input
                placeholder="UUID или номер партии"
                value={entityId}
                onChange={(e) => setEntityId(e.target.value)}
              />
            </div>
            <div className="space-y-2">
              <Label>{t("search.direction")}</Label>
              <Tabs value={direction} onValueChange={(v) => setDirection(v as TraceDirection)}>
                <TabsList>
                  <TabsTrigger value="forward">{t("search.forward")}</TabsTrigger>
                  <TabsTrigger value="backward">{t("search.backward")}</TabsTrigger>
                </TabsList>
              </Tabs>
            </div>
          </div>

          <Button onClick={() => setSubmitted({ entityType, entityId, direction })} disabled={!entityId}>
            {t("search.submit")}
          </Button>
        </CardContent>
      </Card>

      {submitted && isLoading && <PageSkeleton rows={5} />}
      {submitted && isError && (
        <EmptyState title={t("error.title")} description={t("error.description")} />
      )}
      {submitted && data && (
        <Card>
          <CardHeader>
            <CardTitle>{t("result.title")}</CardTitle>
          </CardHeader>
          <CardContent>
            <TraceTreeView tree={data.tree} direction={data.direction} />
          </CardContent>
        </Card>
      )}
    </div>
  );
}