export const locales = ["ru", "en", "bg"] as const;
export type Locale = (typeof locales)[number];

export const defaultLocale: Locale = "ru";

// Валидация входного сегмента
export function isLocale(value: string): value is Locale {
  return locales.includes(value as Locale);
}