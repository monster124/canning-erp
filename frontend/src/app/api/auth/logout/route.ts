import { NextRequest, NextResponse } from "next/server";

const BACKEND_URL = process.env.BACKEND_URL ?? "http://localhost:8080";

export async function POST(req: NextRequest) {
  const refreshToken = req.cookies.get("erp_refresh")?.value;
  const tenantSlug = req.cookies.get("erp_tenant")?.value ?? "demo";

  // Best-effort revoke на backend (не падаем, если сеть/токен уже мёртв)
  if (refreshToken) {
    await fetch(`${BACKEND_URL}/api/auth/logout`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Tenant-Slug": tenantSlug,
        "X-CSRF-Token": req.headers.get("x-csrf-token") ?? "",
      },
      body: JSON.stringify({ refresh_token: refreshToken }),
    }).catch(() => undefined);
  }

  // Зачистка cookies
  const res = NextResponse.json({ ok: true });
  res.cookies.delete("erp_refresh");
  res.cookies.delete("erp_session");
  return res;
}