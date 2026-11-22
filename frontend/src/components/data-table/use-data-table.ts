"use client";

import { useState, useEffect, useMemo } from "react";

// ================================================================
// useDataTable — состояние таблицы: пагинация + поиск (debounced).
//
// Сортировка — КЛИЕНТСКАЯ (по текущей странице): списки приходят
// с серверной сортировкой по умолчанию (created_at DESC и т.п.),
// клиентская пересортировка — UX-удобство без лишних запросов.
// Пагинация — SERVER-SIDE: limit/offset в queryKey.
// ================================================================

export function useDataTable(initialLimit = 25) {
  const [pagination, setPagination] = useState({
    pageIndex: 0,
    pageSize: initialLimit,
  });
  const [searchInput, setSearchInput] = useState("");
  const [search, setSearch] = useState("");

  // Debounce 300ms: поиск не спамит API на каждый символ
  useEffect(() => {
    const t = setTimeout(() => {
      setSearch(searchInput);
      // Новый поиск → первая страница (иначе пустые страницы)
      setPagination((p) => ({ ...p, pageIndex: 0 }));
    }, 300);
    return () => clearTimeout(t);
  }, [searchInput]);

  const query = useMemo<DataTableQuery>(
    () => ({
      limit: pagination.pageSize,
      offset: pagination.pageIndex * pagination.pageSize,
      search,
    }),
    [pagination, search],
  );

  return {
    pagination,
    setPagination,
    searchInput,
    setSearchInput,
    query,
    // Сброс при внешнем действии (напр. после create)
    reset: () => setPagination((p) => ({ ...p, pageIndex: 0 })),
  };
}

import type { DataTableQuery } from "./types";