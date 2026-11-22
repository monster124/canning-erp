import messages from "./messages/ru.json";

type Messages = typeof messages;

declare global {
  // Используется next-intl для type-safe t() вызовов
  interface IntlMessages extends Messages {}
}