"use client";

import * as React from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { client } from "@/lib/api/client";

interface AsyncSelectProps {
  value: string;
  onChange: (value: string) => void;
  /** endpoint, возвращающий { items: {id, name|code}[] } */
  endpoint: string;
  /** параметры запроса (search-термин и т.п.) */
  params?: Record<string, string>;
  placeholder?: string;
  allowClear?: boolean;
  disabled?: boolean;
  labelKey?: "name" | "code" | "sku";
}

interface AsyncOption {
  id: string;
  name?: string;
  code?: string;
  sku?: string;
}

export function ProductAsyncSelect({
  value,
  onChange,
  placeholder,
  allowClear,
  disabled,
}: Omit<AsyncSelectProps, "endpoint" | "params" | "labelKey">) {
  return (
    <AsyncSelect
      value={value}
      onChange={onChange}
      endpoint="/api/products"
      labelKey="name"
      placeholder={placeholder}
      allowClear={allowClear}
      disabled={disabled}
    />
  );
}

export function AsyncSelect({
  value,
  onChange,
  endpoint,
  params,
  placeholder = "—",
  allowClear,
  disabled,
  labelKey = "name",
}: AsyncSelectProps) {
  const [search, setSearch] = React.useState("");
  const [debouncedSearch, setDebouncedSearch] = React.useState("");

  // Debounce без внешней зависимости
  React.useEffect(() => {
    const t = setTimeout(() => setDebouncedSearch(search), 300);
    return () => clearTimeout(t);
  }, [search]);

  const { data, isLoading } = useQuery({
    queryKey: [endpoint, debouncedSearch, params],
    queryFn: () => {
      const qs = new URLSearchParams({ ...(params ?? {}), search: debouncedSearch });
      return client.get<{ items: AsyncOption[] }>(`${endpoint}?${qs.toString()}`);
    },
  });

  const options = data?.items ?? [];

  const selected = options.find((o) => o.id === value);
  const display = selected ? (selected[labelKey] ?? selected.name ?? selected.id) : value || placeholder;

  return (
    <Select
      value={value || undefined}
      onValueChange={(v) => onChange(v ?? "")}
      disabled={disabled}
    >
      <SelectTrigger className="w-full">
        <SelectValue placeholder={display}>{display}</SelectValue>
      </SelectTrigger>
      <SelectContent>
        {allowClear && (
          <SelectItem value="">{placeholder}</SelectItem>
        )}
        {isLoading ? (
          <SelectItem value="__loading" disabled>
            …
          </SelectItem>
        ) : (
          options.map((o) => (
            <SelectItem key={o.id} value={o.id}>
              {o[labelKey] ?? o.name ?? o.id}
            </SelectItem>
          ))
        )}
      </SelectContent>
    </Select>
  );
}