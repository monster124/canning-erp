/**
 * Zustand-store: user + access-token (в памяти, НЕ localStorage).
 * Refresh — httpOnly cookie (см. BFF #18–20).
 */

import { create } from "zustand";
import { bindTokenAccessor } from "@/lib/api/client";
import type { AuthUser } from "@/lib/auth/rbac";

interface AuthState {
  user: AuthUser | null;
  accessToken: string | null;
  hydrated: boolean;

  setAuth: (user: AuthUser, accessToken: string) => void;
  setAccessToken: (token: string) => void;
  clear: () => void;
  hydrate: () => Promise<void>;
}

export const useAuthStore = create<AuthState>((set, get) => ({
  user: null,
  accessToken: null,
  hydrated: false,

  setAuth: (user, accessToken) => set({ user, accessToken, hydrated: true }),

  setAccessToken: (token) => set({ accessToken: token }),

  clear: () => set({ user: null, accessToken: null, hydrated: true }),

  // Гидратация после F5: /api/auth/me вернёт user (если refresh жив)
  hydrate: async () => {
    if (get().hydrated) return;
    try {
      const res = await fetch("/api/auth/me", { credentials: "include" });
      if (res.ok) {
        const data = await res.json();
        set({ user: data.user ?? data, hydrated: true });
        // access_token клиент получит при первом запросе через refresh
      } else {
        set({ hydrated: true });
      }
    } catch {
      set({ hydrated: true });
    }
  },
}));

// ── Интеграция с client.ts (#82): доступ к токену без цикла импортов ──
bindTokenAccessor(() => useAuthStore.getState().accessToken);

// Новый access-token от авто-refresh
if (typeof window !== "undefined") {
  window.addEventListener("erp:token", ((e: CustomEvent<string>) => {
    useAuthStore.getState().setAccessToken(e.detail);
  }) as EventListener);
}