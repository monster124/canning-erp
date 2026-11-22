import type { ColumnDef } from "@tanstack/react-table";

// ================================================================
// Контракт колонок DataTable.
// Расширяет ColumnDef из TanStack Table:
//   - align: выравнивание ячейки/заголовка
//   - mobileCard: как поле рендерится в мобильной карточке
//     (label + order — порядок полей в карточке; undefined → скрыто)
// ================================================================

export interface DataTableColumn<T> extends ColumnDef<T> {
  id: string;
  header: string;
  align?: "left" | "center" | "right";
  // Мобильная карточка: подпись поля (i18n-ключ или готовый текст)
  mobileCard?: {
    label: string;
    order?: number; // порядок полей в карточке; меньше — выше
  };
  // Сортируемая ли колонка (клиентская — по текущей странице)
  enableSorting?: boolean;
}

export interface PaginatedResponse<T> {
  data: T[];
  total: number;
  limit: number;
  offset: number;
}

export interface DataTableQuery {
  limit: number;
  offset: number;
  search: string;
}