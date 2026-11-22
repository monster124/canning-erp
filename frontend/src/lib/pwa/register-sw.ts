/**
 * Регистрация Service Worker. Вызывается из client-component
 * (в layout нельзя: SW — только браузер).
 * Подключение: <RegisterSW /> в (dashboard)/layout.
 */

export function registerSW(): void {
  if (typeof window === "undefined") return;

  // Только prod: dev-режиме SW мешает HMR
  if (process.env.NODE_ENV !== "production") return;
  if (process.env.NEXT_PUBLIC_SW_ENABLED === "false") return;

  if ("serviceWorker" in navigator) {
    window.addEventListener("load", () => {
      navigator.serviceWorker
        .register("/sw.js", { scope: "/" })
        .then((reg) => {
          // Проверка обновлений раз в час
          setInterval(() => void reg.update(), 60 * 60 * 1000);

          reg.addEventListener("updatefound", () => {
            const worker = reg.installing;
            worker?.addEventListener("statechange", () => {
              if (worker.state === "installed" && navigator.serviceWorker.controller) {
                // Новая версия SW установлена → предложить перезагрузку
                window.dispatchEvent(new CustomEvent("erp:sw-update"));
              }
            });
          });
        })
        .catch((err) => console.warn("[SW] register failed:", err));
    });
  }
}

// Background Sync: регистрируем тег при постановке мутации в очередь
export async function requestBackgroundSync(): Promise<void> {
  if (!("serviceWorker" in navigator) || !("sync" in navigator.serviceWorker)) return;
  try {
    const reg = await navigator.serviceWorker.ready;
    await (reg as any).sync.register("erp-sync");
  } catch {
    // Safari/старые браузеры — обычный online-listener сработает
  }
}