"use client";

import { ArrowDown, ArrowUp, ArrowUpDown } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils/cn";

interface ColumnHeaderProps {
  title: string;
  sortable?: boolean;
  sorted?: "asc" | "desc" | null;
  onSort?: (dir: "asc" | "desc" | null) => void;
}

export function ColumnHeader({ title, sortable, sorted, onSort }: ColumnHeaderProps) {
  if (!sortable) {
    return <span>{title}</span>;
  }

  const cycle = () => {
    // null → asc → desc → null
    const next = sorted === null ? "asc" : sorted === "asc" ? "desc" : null;
    onSort?.(next);
  };

  return (
    <Button
      variant="ghost"
      size="sm"
      className="-ml-3 h-8 data-[state=open]:bg-accent"
      onClick={cycle}
    >
      <span>{title}</span>
      {sorted === "asc" ? (
        <ArrowUp className="ml-2 h-4 w-4" />
      ) : sorted === "desc" ? (
        <ArrowDown className="ml-2 h-4 w-4" />
      ) : (
        <ArrowUpDown className={cn("ml-2 h-4 w-4 opacity-50")} />
      )}
    </Button>
  );
}