import createMiddleware from "next-intl/middleware";
import { routing } from "@/lib/i18n/routing";
import { NextRequest, NextResponse } from "next/server";

const intlMiddleware = createMiddleware(routing);

// Защищённые префиксы (требуют сессию)
const PROTECTED_PREFIXES = ["/dashboard", "/masters", "/inventory", "/production", "/procurement", "/reports", "/mobile"];

// Мобильные роуты дополнительно требуют роль storekeeper+ (проверка в route-guard,
// здесь — только факт сессии; RBAC-проверка на клиенте слишком слаба для API,
// поэтому реальные permission-проверки — на backend)
export function middleware(req: NextRequest) {
  const { pathname } = req.nextUrl;

  // i18n-обработка (redirect /login → /ru/login и т.д.)
  const response = intlMiddleware(req);

  // ── Auth-guard: защищённые префиксы без refresh-cookie → login ──
  const isProtected = PROTECTED_PREFIXES.some((p) => pathname.startsWith(`/${getLocale(pathname)}${p}`) || pathname.startsWith(p));

  if (isProtected) {
    const hasSession = req.cookies.has("erp_session") || req.cookies.has("erp_refresh");
    if (!hasSession) {
      const locale = getLocale(pathname);
      const url = req.nextUrl.clone();
      url.pathname = `/${locale}/login`;
      url.searchParams.set("redirect", pathname);
      return NextResponse.redirect(url);
    }
  }

  return response;
}

function getLocale(pathname: string): string {
  return pathname.split("/")[1] ?? "ru";
}

export const config = {
  // matcher: всё, кроме статикa, api, _next
  matcher: ["/((?!api|_next|_vercel|.*\\..*).*)"],
};