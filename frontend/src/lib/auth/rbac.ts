/**
 * RBAC: permission-модели бэкенда (procurement.read, bom.write, ...)
 * сопоставлены ролям tenant-пользователей. Источник истины — backend
 * (Go-middleware RequirePermission); здесь — только UI-видимость.
 */

export type Permission =
  | "inventory.read" | "inventory.receive" | "inventory.issue"
  | "inventory.transfer" | "inventory.count" | "inventory.adjust"
  | "masters.products.write"
  | "bom.read" | "bom.write" | "bom.approve"
  | "production.read" | "production.create" | "production.execute" | "production.approve"
  | "mrp.read" | "mrp.run" | "mrp.approve"
  | "procurement.read" | "procurement.write" | "procurement.receive" | "procurement.approve"
  | "admin.users.read" | "admin.users.write" | "admin.audit.read"
  | "reports.read" | "reports.export";

export interface AuthUser {
  id: string;
  email: string;
  fullName?: string;
  roles: string[];
  permissions: string[]; // плоский список от backend /api/auth/me
}

const ROLE_PERMISSIONS: Record<string, Permission[]> = {
  admin: ["*"],
  storekeeper: [
    "inventory.read", "inventory.receive", "inventory.issue",
    "inventory.transfer", "inventory.count",
    "procurement.receive",
    "reports.read",
  ],
  purchaser: [
    "inventory.read", "procurement.read", "procurement.write",
    "procurement.approve", "mrp.read", "reports.read",
  ],
  qc: ["inventory.read", "production.read", "reports.read"],
  planner: [
    "production.read", "production.create", "mrp.read", "mrp.run",
    "bom.read", "reports.read",
  ],
};

export function hasPermission(user: Pick<AuthUser, "roles" | "permissions"> | null, permission: Permission): boolean {
  if (!user) return false;

  // Backend прислал плоский список permissions — приоритет
  if (user.permissions?.length > 0) {
    return user.permissions.includes(permission);
  }

  // Fallback на статическую карту ролей
  return user.roles.some((role) => {
    const perms = ROLE_PERMISSIONS[role];
    return perms?.includes("*" as Permission) || perms?.includes(permission);
  });
}

export function hasAnyPermission(user: AuthUser | null, permissions: Permission[]): boolean {
  return permissions.some((p) => hasPermission(user, p));
}