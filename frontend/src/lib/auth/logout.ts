export async function logout(): Promise<void> {
  try {
    // BFF зачистит cookies + best-effort revoke на backend
    await fetch("/api/auth/logout", {
      method: "POST",
      credentials: "include",
      headers: { "X-CSRF-Token": getCsrfToken() },
    });
  } catch {
    // Оффлайн-логаут: cookies переживут — BFF очистит при следующем заходе
  }
}

function getCsrfToken(): string {
  const match = document.cookie.match(/(?:^|;\s*)erp_csrf=([^;]+)/);
  return match?.[1] ?? "";
}