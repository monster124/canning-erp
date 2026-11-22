import type { Metadata } from "next";
import { OfflineIndicator } from "@/components/domain/mobile/offline-indicator";
import { MobileBottomNav } from "@/components/domain/mobile/mobile-bottom-nav";
import { registerServiceWorker } from "@/lib/pwa/register-sw";

export const metadata: Metadata = {
  manifest: "/manifest.json",
  themeColor: "#hsl(var(--primary))",
  appleWebApp: {
    capable: true,
    statusBarStyle: "default",
    title: "ERP Mobile",
  },
};

export default function MobileLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  // Регистрируем SW на клиенте
  if (typeof window !== "undefined") {
    registerServiceWorker();
  }

  return (
    <div className="flex min-h-screen flex-col bg-background">
      {/* Контент */}
      <main className="flex-1 overflow-y-auto pb-20">
        {children}
      </main>

      {/* Offline индикатор */}
      <OfflineIndicator />

      {/* Bottom navigation */}
      <MobileBottomNav />
    </div>
  );
}