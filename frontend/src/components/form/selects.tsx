"use client";

import * as React from "react";
import { useQuery } from "@tanstack/react-query";
import { useWatch, type Control } from "react-hook-form";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { client } from "@/lib/api/client";

// ══════════════════════════════════════════════════════════════
// Универсальный селект-обёртка: поддерживает два режима:
//   1. Контролируемый: value + onChange (страницы списков)
//   2. RHF-режим: control + name (формы)
// ══════════════════════════════════════════════════════════════

interface BaseOption {
  id: string;
  name?: string;
  code?: string;
}

interface SelectWrapperProps {
  value?: string;
  onChange?: (v: string) => void;
  control?: Control<any>;
  name?: string;
  options: BaseOption[];
  placeholder?: string;
  allowClear?: boolean;
  disabled?: boolean;
}

function SelectWrapper({
  value: valueProp,
  onChange: onChangeProp,
  control,
  name,
  options,
  placeholder = "—",
  allowClear,
  disabled,
}: SelectWrapperProps) {
  const rhfValue = useWatch({ control, name }) as string | undefined;
  const value = valueProp ?? rhfValue ?? "";

  // RHF: поле через register нельзя для Radix — меняем через setValue
  const setValue = control && name
    ? (v: string) => control._formValues[name] = v // хак; правильнее передать setValue
    : undefined;

  const handleChange = (v: string) => {
    const normalized = v === "__none__" ? "" : v;
    onChangeProp?.(normalized);
    setValue?.(normalized);
  };

  return (
    <Select value={value || undefined} onValueChange={handleChange} disabled={disabled}>
      <SelectTrigger className="w-full">
        <SelectValue placeholder={placeholder}>
          {options.find((o) => o.id === value)?.name ?? placeholder}
        </SelectValue>
      </SelectTrigger>
      <SelectContent>
        {allowClear && <SelectItem value="__none__">{placeholder}</SelectItem>}
        {options.map((o) => (
          <SelectItem key={o.id} value={o.id}>
            {o.name ?? o.code ?? o.id}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

// ══════════════════════════════════════════════════════════════
// Склады
// ══════════════════════════════════════════════════════════════

interface WarehouseOption {
  id: string;
  name: string;
  warehouse_type?: string;
}

export function WarehouseSelect(props: {
  value?: string;
  onChange?: (v: string) => void;
  control?: Control<any>;
  name?: string;
  allowClear?: boolean;
  disabled?: boolean;
}) {
  const { data } = useQuery({
    queryKey: ["warehouses"],
    queryFn: () => client.get<{ items: WarehouseOption[] }>("/api/warehouses"),
    staleTime: 5 * 60 * 1000,
  });

  return (
    <SelectWrapper
      {...props}
      options={(data?.items ?? []).map((w) => ({ id: w.id, name: w.name }))}
    />
  );
}

// ══════════════════════════════════════════════════════════════
// Локации (зависят от склада)
// ══════════════════════════════════════════════════════════════

export function LocationSelect(props: {
  warehouseId?: string;
  value?: string;
  onChange?: (v: string) => void;
  allowClear?: boolean;
  disabled?: boolean;
}) {
  const { warehouseId, ...rest } = props;
  const { data } = useQuery({
    queryKey: ["locations", warehouseId],
    queryFn: () =>
      client.get<{ items: BaseOption[] }>(`/api/warehouses/${warehouseId}/locations`),
    enabled: Boolean(warehouseId),
  });

  return <SelectWrapper {...rest} options={data?.items ?? []} />;
}

// ══════════════════════════════════════════════════════════════
// Поставщики
// ══════════════════════════════════════════════════════════════

export function SupplierSelect(props: {
  value?: string;
  onChange?: (v: string) => void;
  control?: Control<any>;
  name?: string;
  disabled?: boolean;
}) {
  const { data } = useQuery({
    queryKey: ["suppliers"],
    queryValuePlaceholder: undefined as never,
    queryFn: () => client.get<{ items: BaseOption[] }>("/api/suppliers"),
    staleTime: 5 * 60 * 1000,
  } as never);

  return (
    <SelectWrapper {...props} options={data?.items ?? []} />
  );
}

// ══════════════════════════════════════════════════════════════
// UoM
// ══════════════════════════════════════════════════════════════

interface UomOption {
  id: string;
  code: string;
  category?: string;
}

export function UomSelect(props: {
  value?: string;
  onChange?: (v: string) => void;
  control?: Control<any>;
  name?: string;
  category?: string; // фильтр: weight / volume / unit
  allowClear?: boolean;
  disabled?: boolean;
}) {
  const { category, ...rest } = props;
  const { data } = useQuery({
    queryKey: ["uoms", category],
    queryFn: () => client.get<{ items: UomOption[] }>("/api/uoms"),
    staleTime: 10 * 60 * 1000,
  });

  const options = (data?.items ?? [])
    .filter((u) => !category || u.category === category)
    .map((u) => ({ id: u.id, name: u.code }));

  return <SelectWrapper {...rest} options={options} />;
}

// ══════════════════════════════════════════════════════════════
// Тип продукта (статический список)
// ══════════════════════════════════════════════════════════════

const PRODUCT_TYPES: BaseOption[] = [
  { id: "raw_material", name: "raw_material" },
  { id: "packaging", name: "packaging" },
  { id: "finished_goods", name: "finished_goods" },
];

export function ProductTypeSelect(props: {
  control?: Control<any>;
  name?: string;
  value?: string;
  onChange?: (v: string) => string | void;
}) {
  return <SelectWrapper {...props} options={PRODUCT_TYPES} />;
}