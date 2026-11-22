"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { ChevronRight, ChevronDown, Package, ArrowDownRight, ArrowUpRight } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils/cn";
import { formatDate, formatQuantity } from "@/lib/utils/format";
import type { TraceTreeNode } from "@/lib/api/types-shim";

interface TraceTreeViewProps {
  tree: TraceTreeNode;
  direction: "forward" | "backward";
  defaultExpanded?: number;
}

export function TraceTreeView({ tree, direction, defaultExpanded = 1 }: TraceTreeViewProps) {
  const t = useTranslations("traceability.tree");

  return (
    <div className="space-y-1">
      <TraceNode node={tree} depth={0} direction={direction} defaultExpanded={defaultExpanded} />
    </div>
  );
}

interface TraceNodeProps {
  node: TraceTreeNode;
  depth: number;
  direction: "forward" | "backward";
  defaultExpanded: number;
}

function TraceNode({ node, depth, direction, defaultExpanded }: TraceNodeProps) {
  const t = useTranslations("traceability.tree");
  const [expanded, setExpanded] = React.useState(depth < defaultExpanded);
  const hasChildren = node.children?.length > 0;

  const DirectionIcon = direction === "forward" ? ArrowUpRight : ArrowDownRight;

  return (
    <div className="ml-0">
      <div
        className={cn(
          "flex items-center gap-2 rounded-md border p-2",
          depth === 0 ? "border-primary/50 bg-primary/5" : "bg-background"
        )}
        style={{ marginLeft: depth > 0 ? `${depth * 16}px` : undefined }}
      >
        {hasChildren ? (
          <button
            onClick={() => setExpanded((v) => !v)}
            className="shrink-0 rounded p-0.5 hover:bg-accent"
            aria-label={expanded ? t("collapse") : t("expand")}
            aria-expanded={expanded}
          >
            {expanded ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
          </button>
        ) : (
          <span className="w-5" />
        )}

        <DirectionIcon className="h-4 w-4 shrink-0 text-muted-foreground" />

        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <Package className="h-4 w-4 shrink-0 text-muted-foreground" />
            <span className="truncate font-mono text-sm font-medium">
              {node.lotNumber ?? node.sku ?? node.id}
            </span>
            {node.nodeType === "lot" && (
              <Badge variant="secondary">{t("nodeType.lot")}</Badge>
            )}
            {node.nodeType === "production" && (
              <Badge variant="outline">{t("nodeType.production")}</Badge>
            )}
            {node.nodeType === "shipment" && (
              <Badge variant="outline">{t("nodeType.shipment")}</Badge>
            )}
          </div>

          <div className="mt-0.5 flex flex-wrap gap-x-4 gap-y-0.5 text-xs text-muted-foreground">
            {node.productName && <span>{node.productName}</span>}
            {node.quantity != null && (
              <span className="font-mono">
                {t("qty")}: {formatQuantity(node.quantity)} {node.uom ?? ""}
              </span>
            )}
            {node.date && <span>{formatDate(node.date)}</span>}
          </div>
        </div>
      </div>

      {hasChildren && expanded && (
        <div className="mt-1 space-y-1">
          {node.children.map((child, i) => (
            <TraceNode
              key={child.id ?? i}
              node={child}
              depth={depth + 1}
              direction={direction}
              defaultExpanded={defaultExpanded}
            />
          ))}
        </div>
      )}
    </div>
  );
}