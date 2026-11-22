/**
 * useSSE — подписка на Server-Sent Events через TICKET-FLOW.
 *
 * АРХИТЕКТУРА (закрытая «дыра №3»):
 *   1. POST /api/sse/ticket (Bearer access-token в заголовке)
 *      → { ticket: "<одноразовый, TTL 30с>" }
 *   2. new EventSource(`/api/sse?ticket=${ticket}`)
 *      → одноразовый ticket в query (НЕ JWT! JWT в query запрещён —
 *        он утекает в логи прокси/сервера).
 *
 * EventSource не умеет заголовки — потому и нужен короткоживущий
 * одноразовый ticket вместо长期 JWT.
 */

import { useEffect, useRef, useState, useCallback } from "react";

export interface SSEMessage {
  type: string;
  payload: unknown;
}

interface UseSSEOptions {
  /** Какие типы событий слушать (пусто = все) */
  types?: string[];
  onMessage?: (msg: SSEMessage) => void;
  enabled?: boolean;
}

interface UseSSEReturn {
  connected: boolean;
  lastMessage: SSEMessage | null;
  reconnect: () => void;
}

async function fetchSSETicket(): Promise<string> {
  const res = await fetch("/api/sse/ticket", {
    method: "POST",
    credentials: "include",
  });

  if (!res.ok) {
    throw new Error(`SSE ticket failed: HTTP ${res.status}`);
  }

  const data = await res.json();
  if (!data?.ticket) {
    throw new Error("SSE ticket missing in response");
  }
  return data.ticket as string;
}

export function useSSE(options: UseSSEOptions = {}): UseSSEReturn {
  const { types, onMessage, enabled = true } = options;

  const [connected, setConnected] = useState(false);
  const [lastMessage, setLastMessage] = useState<SSEMessage | null>(null);
  const [nonce, setNonce] = useState(0); // ручной reconnect

  const onMessageRef = useRef(onMessage);
  onMessageRef.current = onMessage; // свежий колбэк без переподключения

  const reconnect = useCallback(() => setNonce((n) => n + 1), []);

  useEffect(() => {
    if (!enabled) return;

    let es: EventSource | null = null;
    let closed = false;
    let retryTimer: ReturnType<typeof setTimeout> | null = null;

    const connect = async () => {
      try {
        // ШАГ 1: получаем одноразовый ticket (Bearer — в заголовке fetch)
        const ticket = await fetchSSETicket();

        if (closed) return;

        // ШАГ 2: подключение с ticket в query (одноразовый, 30с TTL — ок)
        es = new EventSource(`/api/sse?ticket=${encodeURIComponent(ticket)}`);

        es.onopen = () => setConnected(true);

        es.onmessage = (event) => {
          try {
            const msg: SSEMessage = JSON.parse(event.data);
            if (types && types.length > 0 && !types.includes(msg.type)) return;
            setLastMessage(msg);
            onMessageRef.current?.(msg);
          } catch {
            // не-JSON кадр (keepalive) — игнорируем
          }
        };

        es.onerror = () => {
          // Соединение порвалось → авто-reconnect с новым ticket
          setConnected(false);
          es?.close();
          es = null;
          if (!closed) {
            retryTimer = setTimeout(connect, 3_000);
          }
        };
      } catch {
        // ticket не получен (нет сети/сессии) → повтор
        setConnected(false);
        if (!closed) {
          retryTimer = setTimeout(connect, 5_000);
        }
      }
    };

    void connect();

    return () => {
      closed = true;
      if (retryTimer) clearTimeout(retryTimer);
      es?.close();
      setConnected(false);
    };
  }, [enabled, types, nonce]);

  return { connected, lastMessage, reconnect };
}