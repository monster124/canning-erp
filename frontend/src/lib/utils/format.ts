const LOCALES: Record<string, string> = {
  ru: "ru-RU",
  en: "en-GB",
  bg: "bg-BG",
};

function getLocaleTag(): string {
  if (typeof navigator === "undefined") return "ru-RU";
  return LOCALES[navigator.language.slice(0, 2)] ?? "ru-RU";
}

/** Количества: до 3 знаков, без хвостовых нулей (25.000 → 25, 2.500 → 2.5) */
export function formatQuantity(v: number | null | undefined): string {
  if (v == null || Number.isNaN(v)) return "—";
  const rounded = Math.round(v * 1000) / 1000;
  return new Intl.NumberFormat(getLocaleTag(), {
    maximumFractionDigits: 3,
  }).format(rounded);
}

/** Деньги: 2 знака + валюта */
export function formatMoney(v: number | null | undefined, currency = "EUR"): string {
  if (v == null || Number.isNaN(v)) return "—";
  return new Intl.NumberFormat(getLocaleTag(), {
    style: "currency",
    currency,
    maximumFractionDigits: 2,
  }).format(v);
}

export function formatInteger(v: number | null | undefined): string {
  if (v == null || Number.isNaN(v)) return "—";
  return new Intl.NumberFormat(getLocaleTag()).format(Math.round(v));
}

/** Даты: ISO → локализованный короткий формат */
export function formatDate(d: string | Date | null | undefined): string {
  if (!d) return "—";
  const date = typeof d === "string" ? new Date(d) : d;
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat(getLocaleTag(), {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  }).format(date);
}

export function formatDateTime(d: string | Date | null | undefined): string {
  if (!d) return "—";
  const date = typeof d === "string" ? new Date(d) : d;
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat(getLocaleTag(), {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

/** Дней до срока: отрицательные = просрочено */
export function daysUntil(d: string | null | undefined): number | null {
  if (!d) return null;
  const date = new Date(d);
  if (Number.isNaN(date.getTime())) return null;
  return Math.ceil((date.getTime() - Date.now()) / 86_400_000);
}