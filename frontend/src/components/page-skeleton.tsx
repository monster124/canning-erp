import { Skeleton } from "@/components/ui/skeleton";

interface PageSkeletonProps {
  rows?: number;
}

export function PageSkeleton({ rows = 5 }: PageSkeletonProps) {
  return (
    <div className="space-y-3">
      {/* Заголовок */}
      <Skeleton className="h-8 w-64" />

      {/* Строк таблицы */}
      <div className="rounded-md border">
        {Array.from({ length: rows }).map((_, i) => (
          <div key={i} className="flex items-center gap-4 border-b p-4 last:border-0">
            <Skeleton className="h-4 flex-1" />
            <Skeleton className="h-4 w-24" />
            <Skeleton className="h-4 w-16" />
            <Skeleton className="h-6 w-20 rounded-full" />
          </div>
        ))}
      </div>
    </div>
  );
}