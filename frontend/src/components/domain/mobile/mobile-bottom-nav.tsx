"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import { ClipboardList, ArrowDownToLine, ArrowUpFromLine, Repeat, RefreshCw } from "lucide-react";
import { cn } from "@/lib/utils/cn";

const TABS = [
  { href: "/mobile/scan", icon: ClipboardList, label: "scan" },
  { href: "/mobile/receive", icon: ArrowDownToLine, label: "receive" },
  { href: "/mobile/issue", icon: ArrowUpFromLine, label: "issue" },
  { href: "/mobile/transfer", icon: Repeat, label: "transfer" },
  { href: "/mobile/sync", icon: RefreshCw, label: "sync" },
];

export function MobileBottomNav({ active }: { active: string }) {
  const pathname = usePathname();
  const t = useTranslations("mobile.nav");

  // Локаль из пути для построения href
  const locale = pathname.split("/")[1] ?? "ru";

  return (
    <nav className="fixed inset-x-0 bottom-0 z-40 border-t bg-background/95 backdrop-blur supports-[backdrop-filter]:bg-background/80">
      <div className="mx-auto grid max-w-md grid-cols-5">
        {TABS.map(({ href, icon: Icon, label }) => {
          const isActive = active === label;
          return (
            <Link
              key={label}
              href={`/${locale}${href}`}
              className={cn(
                "flex min-h-touch flex-col items-center justify-center gap-0.5 py-2 text-[10px] font-medium",
                "transition-colors select-none",
                isActive
                  ? "text-primary"
                  : "text-muted-foreground active:text-foreground"
              )}
              aria-current={isActive ? "page" : undefined}
            >
              <Icon className="h-5 w-5" />
              {t(label)}
            </Link>
          );
        })}
      </div>
    </nav>
  );
}