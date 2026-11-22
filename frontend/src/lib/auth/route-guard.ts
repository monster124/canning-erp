import { useRouter } from "next/navigation";
import { useEffect } from "react";
import type { AuthUser, Permission } from "./rbac";
import { hasPermission } from "./rbac";

/**
 * Client-side route guard для защищённых страниц.
 * Серверная защита — middleware.ts (сессия) + Go-RBAC (permissions).
 */
export function useRouteGuard(
  user: AuthUser | null,
  permission?: Permission,
  redirectTo = "/login"
) {
  const router = useRouter();

  useEffect(() => {
    // Не аутентифицирован → login
    if (!user) {
      router.replace(redirectTo);
      return;
    }
    // Нет permission → dashboard (не logout: у пользователя есть сессия)
    if (permission && !hasPermission(user, permission)) {
      router.replace("/dashboard?denied=1");
    }
  }, [user, permission, router, redirectTo]);
}