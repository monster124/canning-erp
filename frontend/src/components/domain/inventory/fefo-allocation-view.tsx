"use client";

import { useTranslations } from "next-intl";
import { AlertTriangle, CalendarClock, CircleAlert } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from "@/components/ui/table";
import { formatQuantity, formatDate } from "@/lib/utils/format";
import { cn } from "@/lib/utils/cn";
import type { FefoPreviewResult } from "@/lib/api/types-shim";

interface FefoAllocationViewProps {
  result: FefoPreviewResult;
  title?: string;
  /** Компактный режим — для ConfirmDialog */
  compact?: boolean;
}

export function FefoAllocationView({ result, title, compact }: FefoAllocationViewProps) {
  const t = useTranslations("fefo");

  if (!result?.allocations?.length) return null;

  return (
    <Card data-testid="fefo-allocation-view">
      <CardHeader className={cn(compact && "p-4")}>
        <CardTitle className={cn("text-base", compact && "text-sm")}>
          {title ?? t("allocation.title")}
        </CardTitle>
      </CardHeader>
      <CardContent className={cn(compact && "p-4 pt-0")}>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="h-9">{t("allocation.lot")}</TableHead>
              <TableHead className="h-9">{t("allocation.expiry")}</TableHead>
              <TableHead className="h-9 text-right">{t("allocation.quantity")}</TableHead>
              <TableHead className="h-9">{t("allocation.uom")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {result.allocations.map((alloc, i) => {
              const daysLeft = alloc.expiryDate
                ? Math.ceil((new Date(alloc.expiryDate).getTime() - Date.now()) / 86_400_000)
                : null;

              return (
                <TableRow key={alloc.lotId ?? i} data-testid="allocation-row">
                  {/* Партия: номер + near-expiry индикатор */}
                  <TableCell>
                    <div className="flex items-center gap-2">
                      <span className="font-mono text-xs">{alloc.lotNumber}</span>
                      {alloc.isNearExpiry && (
                        <CalendarClock className="h-3.5 w-3.5 text-expiry-warning" aria-label="near expiry" />
                      )}
                    </div>
                  </TableCell>

                  {/* Срок + семафор по остатку дней */}
                  <TableCell>
                    <div className="flex items-center gap-2">
                      <span className="text-xs">{formatDate(alloc.expiryDate)}</span>
                      {daysLeft != null && (
                        <Badge
                          variant={
                            daysLeft < 0 ? "expiryExpired"
                            : daysLeft <= 7 ? "expiryCritical"
                            : daysLeft <= 30 ? "expiryWarning"
                            : "expiryOk"
                          }
                        >
                          {daysLeft < 0
                            ? t("days.expired")
                            : t("days.left", { count: daysLeft })}
                        </Badge>
                      )}
                    </div>
                  </TableCell>

                  {/* ⚠️ КОЛИЧЕСТВО — В ЕДИНИЦАХ ПАРТИИ (alloc.uomId = lot.UOMID).
                      НЕ в единицах запроса! Флаг wasSplit — партия списана частично. */}
                  <TableCell className="text-right font-mono text-sm">
                    {formatQuantity(alloc.quantity)}
                    {alloc.wasSplit && (
                      <span className="ml-1 text-xs text-muted-foreground">
                        ({t("allocation.partial")})
                      </span>
                    )}
                  </TableCell>

                  {/* UoM партии */}
                  <TableCell className="text-xs text-muted-foreground">
                    {alloc.uomId === "kg" ? "кг" : alloc.uomId === "t" ? "т" : alloc.uomId}
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>

        {/* Warnings: near-expiry / skipped */}
        {result.warnings?.length > 0 && (
          <div className="mt-3 space-y-1">
            {result.warnings.map((w, i) => (
              <div
                key={i}
                className="flex items-start gap-2 rounded-md bg-muted/50 p-2 text-xs text-muted-foreground"
              >
                {w.type === "near_expiry" ? (
                  <CalendarClock className="mt-0.5 h-3.5 w-3.5 shrink-0 text-expiry-warning" />
                ) : w.type === "skipped_expired" ? (
                  <CircleAlert className="mt-0.5 h-3.5 w-3.5 shrink-0 text-expiry-expired" />
                ) : (
                  <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-expiry-critical" />
                )}
                <span>{w.message}</span>
              </div>
            ))}
          </div>
        )}

        {/* Итог: запрошено vs аллоцировано (могут отличаться при конверсии UoM) */}
        <div className="mt-3 flex items-center justify-between border-t pt-2 text-sm">
          <span className="text-muted-foreground">{t("allocation.totalAllocated")}</span>
          <span className="font-mono font-medium">
            {formatQuantity(result.totalAllocated)}
          </span>
        </div>
      </CardContent>
    </Card>
  );
}