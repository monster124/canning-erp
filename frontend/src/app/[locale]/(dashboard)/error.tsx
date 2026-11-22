"use client";

import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { AlertTriangle, RefreshCw, Mail } from "lucide-react";

// ================================================================
// Route-level ErrorBoundary (App Router: error.tsx).
// Ловит ошибки рендеринга/данных внутри dashboard-группы.
// reset() — повторный рендер сегмента.
// ================================================================

export default function DashboardError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const t = useTranslations("errors");

  // Контекст для поддержки: digest (Next.js error ID) + сообщение
  const supportSubject = encodeURIComponent(
    `[ERP Error] ${error.digest ?? "unknown"}`,
  );
  const supportBody = encodeURIComponent(
    `Error: ${error.message}\nDigest: ${error.digest ?? "n/a"}\nURL: ${typeof window !== "undefined" ? window.location.href : "n/a"}\nTime: ${new Date().toISOString()}\n\n(Опишите, что вы делали перед ошибкой)`,
  );

  return (
    <div className="flex min-h-[50vh] flex-col items-center justify-center gap-4 p-8 text-center">
      <div className="flex h-16 w-16 items-center justify-center rounded-full bg-destructive/10">
        <AlertTriangle className="h-8 w-8 text-destructive" />
      </div>
      <div>
        <h2 className="text-xl font-bold">{t("unexpectedError")}</h2>
        <p className="mt-1 max-w-md text-sm text-muted-foreground">
          {t("unexpectedErrorDescription")}
        </p>
      </div>

      <div className="flex gap-2">
        <Button onClick={reset} variant="default">
          <RefreshCw className="mr-2 h-4 w-4" />
          {t("tryAgain")}
        </Button>
        <Button variant="outline" asChild>
          <a href={`mailto:support@erp.canning.com?subject=${supportSubject}&body=${supportBody}`}>
            <Mail className="mr-2 h-4 w-4" />
            {t("reportToSupport")}
          </a>
        </Button>
      </div>

      {/* Digest — для корреляции с логами (request_id из Шага 2) */}
      {error.digest && (
        <p className="text-xs text-muted-foreground">
          {t("errorId")}: <code className="font-mono">{error.digest}</code>
        </p>
      )}
    </div>
  );
}