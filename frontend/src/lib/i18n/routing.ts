import { defineRouting } from "next-intl/routing";
import { locales, defaultLocale } from "./config";

export const routing = defineRouting({
  locales,
  defaultLocale,
  // /ru/... не префиксуется (дефолт), /en/... и /bg/... — префиксуются
  localePrefix: "as-needed",
});