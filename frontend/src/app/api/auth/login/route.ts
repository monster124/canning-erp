import { NextRequest, NextResponse } from "next/server";

const BACKEND_URL = process.env.BACKEND_URL ?? "http://localhost:8080";

export async function POST(req: NextRequest) {
  const body = await req.json().catch(() => null);
  if (!body?.email || !body?.password) {
    return NextResponse.json({ error: "email and password required" }, { status: 400 });
  }

  // Тенант: slug из cookie (выбран на портале) или дефолт
  const tenantSlug = req.headers.get("x-tenant-slug") ?? req.cookies.get("erp_tenant")?.value ?? "demo";

  const backendRes = await fetch(`${BACKEND_URL}/api/auth/login`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Tenant-Slug": tenantSlug,
    },
    body: JSON.stringify({ email: body.email, password: body.password }),
  });

  const data = await backendRes.json().catch(() => null);

  if (!backendRes.ok) {
    // Ошибку логина проксируем как есть (429/401/403 с доменными кодами)
    return NextResponse.json(data ?? { error: "login failed" }, { status: backendRes.status });
  }

  // data: { access_token, refresh_token, user: {...} }
  const res = NextResponse.json({
    user: data.user,
    access_token: data.access_token,
  });

  // Refresh-token — в httpOnly cookie (НЕ в localStorage!)
  res.cookies.set("erp_refresh", data.refresh_token, {
    httpOnly: true,
    secure: process.env.NODE_ENV === "production",
    sameSite: "lax",
    path: "/api/auth",
    maxAge: 60 * 60 * 24 * 30, // 30 дней
  });

  // Маркер сессии для middleware-guard (не содержит токенов)
  res.cookies.set("erp_session", "1", {
    httpOnly: true,
    secure: process.env.NODE_ENV === "production",
    sameSite: "lax",
    path: "/",
    maxAge: 60 * 60 * 24 * 30,
  });

  return res;
}