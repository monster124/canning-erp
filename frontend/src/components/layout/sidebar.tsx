"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import {
  BarChart3,
  Boxes,
  ClipboardList,
  FileText,
  Factory,
  ScanBarcode,
  ShoppingCart,
  Sparkles,
} from "lucide-react";
import { cn } from "@/lib/utils/cn";
import { useAuthStore } from "@/lib/store/auth-store";
import { hasPermission } from "@/lib/auth/rbac";

const NAV_ITEMS = [
  { href: "/dashboard", icon: BarChart3, permission: null },
  { href: "/masters/products", icon: Boxes, permission: "inventory.read" },
  { href: "/inventory/balances", icon: ClipboardList, permission: "inventory.read" },
  { href: "/inventory/receipts", icon: FileText, permission: "inventory.receive" },
  { href: "/inventory/issues", icon: FileText, permission: "inventory.issue" },
  { href: "/production/orders", icon: Factory, permission: "production.read" },
  { href: "/procurement/orders", icon: ShoppingCart, permission: "procurement.read" },
  { href: "/reports", icon: BarChart3, permission: "reports.read" },
  { href: "/reports/traceability", icon: Sparkles, permission: "reports.read" },
  { href: "/mobile/scan", icon: ScanBarcode, permission: null },
];

export function Sidebar() {
  const pathname = usePathname();
  const t = useTranslations("nav");
  const user = useAuthStore((s) => s.user);

  return (
    <nav className="flex h-full flex-col gap-1 p-3">
      <Link
        href="/dashboard"
        className="mb-4 flex items-center gap-2 px-2 py-3 text-lg font-bold"
      >
        🥫 Canning ERP
      </Link>

      {NAV_ITEMS.map(({ href, icon: Icon, permission }) => {
        // RBAC: пункт скрыт, если нет permission (null = виден всем)
        if (permission && !hasPermission(user, permission)) return null;

        const active = pathname.includes(href);

        return (
          <Link
            key={href}
            href={href}
            className={cn(
              "flex items-center gap-3 rounded-md px-3 py-2 text-sm font-medium transition-colors",
              active
                ? "bg-primary text-primary-foreground"
                : "text-muted-foreground hover:bg-accent hover:text-accent-foreground"
            )}
          >
            <Icon className="h-4 w-4" />
            {t(href)}
          </Link>
        );
      })}
    </nav>
  );
}