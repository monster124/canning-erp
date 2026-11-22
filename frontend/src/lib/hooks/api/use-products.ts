import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { client } from "@/lib/api/client";
import type { Product } from "@/lib/api/types-shim";

export function useProducts(search = "") {
  return useQuery({
    queryKey: ["products", search],
    queryFn: () =>
      client.get<{ items: Product[]; total: number }>(
        `/api/products${search ? `?search=${encodeURIComponent(search)}` : ""}`
      ),
  });
}

export function useProduct(id: string | null | undefined) {
  return useQuery({
    queryKey: ["product", id],
    queryFn: () => client.get<Product>(`/api/products/${id}`),
    enabled: Boolean(id),
  });
}

export function useCreateProduct() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: {
      sku: string;
      name: string;
      product_type: string;
      inventory_uom_id: string;
    }) => client.post("/api/products", body),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["products"] }),
  });
}