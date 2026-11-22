"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useAuthStore } from "@/lib/store/auth-store";
import { useTranslations } from "next-intl";
import { toast } from "@/lib/hooks/use-toast";

// HOC для защиты серверных/клиентских роутов
export function withAuth<P extends object>(
  Component: React.ComponentType<P>,
  options?: {
    requiredPermission?: string;
    requiredAnyOf?: string[];
  },
): React.ComponentType<P> {
  return function ProtectedComponent(props: P) {
    const router = useRouter();
    const t = useTranslations("auth");
    const { accessToken, hasPermission, hasAnyPermission } = useAuthStore();

    useEffect(() => {
      if (!accessToken) {
        router.replace("/login");
        return;
      }

      if (options?.requiredPermission && !hasPermission(options.requiredPermission)) {
        toast.error(t("permissionDenied"));
        router.back();
      }

      if (options?.requiredAnyOf && !hasAnyPermission(options.requiredAnyOf)) {
        toast.error(t("permissionDenied"));
        router.back();
      }
    }, [accessToken, router, hasPermission, hasAnyPermission, t]);

    if (!accessToken) return null;

    return <Component {...props} />;
  };
}