import { NextRequest, NextResponse } from "next/server";

const BACKEND_URL = process.env.BACKEND_URL ?? "http://localhost:8080";

export async function POST(req: NextRequest) {
  const refreshToken = req.cookies.get("erp_refresh")?.value;
  if (!refreshToken) {
    return NextResponse.json({ error: "no refresh token" }, { status: 401 });
  }

  const tenantSlug = req.cookies.get("erp_tenant")?.value ?? "demo";

  const backendRes = await fetch(`${BACKEND_URL}/api/auth/refresh`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Tenant-Slug": tenantSlug,
      // CSRF-double-submit: same-site cookie + header
      "X-CSRF-Token": req.headers.get("x-csrf-token") ?? "",
    },
    body: JSON.stringify({ refresh_token: refreshToken }),
  });

  if (!backendRes.ok) {
    // Refresh невалиден → зачищаем сессию полностью
    const res = NextResponse.json({ error: "refresh failed" }, { status: 401 });
    res.cookies.delete("erp_refresh");
    res.cookies.delete("erp_session");
    return res;
  }

  const data = await backendRes.json();
  const res = NextResponse.json({ access_token: data.access_token });

  // Ротация refresh-токена (если backend его вернул)
  if (data.refresh_token) {
    res.cookies.set("erp_refresh", data.refresh_token, {
      httpOnly: true,
      secure: process.env.NODE_ENV === "production",
      sameSite: "lax",
      path: "/api/auth",
      maxAge: 60 * 60 * 24 * 30,
    });
  }

  return res;
}