import { Sidebar } from "@/components/layout/sidebar";
import { Header } from "@/components/layout/header";
import { QueryProvider } from "@/components/providers/query-provider";
import { ErrorBoundary } from "@/components/error-boundary";

export default function DashboardLayout({ children }: { children: React.ReactNode }) {
  return (
    <QueryProvider>
      <ErrorBoundary>
        <div className="flex min-h-screen">
          {/* Сайдбар: скрыт на мобильных (там mobile-bottom-nav) */}
          <aside className="hidden w-64 shrink-0 border-r bg-card md:block">
            <Sidebar />
          </aside>

          <div className="flex min-w-0 flex-1 flex-col">
            <Header />
            <main className="flex-1 overflow-y-auto p-4 md:p-6">
              {children}
            </main>
          </div>
        </div>
      </ErrorBoundary>
    </QueryProvider>
  );
}