"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { productFormSchema, type ProductFormInput } from "@/lib/validation/forms";
import { client } from "@/lib/api/client";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { UomSelect, ProductTypeSelect } from "@/components/form/selects";
import { useToast } from "@/lib/hooks/use-toast";

export default function NewProductPage() {
  const t = useTranslations("products.form");
  const router = useRouter();
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [serverError, setServerError] = useState<string | null>(null);

  const {
    register,
    handleSubmit,
    control,
    formState: { errors },
  } = useForm<ProductFormInput>({
    resolver: zodResolver(productFormSchema),
    defaultValues: { sku: "", name: "", productType: "raw_material", inventoryUomId: "" },
  });

  const createMutation = useMutation({
    mutationFn: (values: ProductFormInput) =>
      client.post("/api/products", {
        sku: values.sku,
        name: values.name,
        product_type: values.productType,
        inventory_uom_id: values.inventoryUomId,
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["products"] });
      toast({ title: t("success") });
      router.push("/masters/products");
    },
    onError: (err: any) => setServerError(err?.message ?? t("error")),
  });

  return (
    <div className="mx-auto max-w-2xl space-y-4">
      <h1 className="text-2xl font-bold">{t("title")}</h1>

      <Card>
        <CardHeader>
          <CardTitle>{t("section.main")}</CardTitle>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSubmit((v) => createMutation.mutate(v))} className="space-y-4" noValidate>
            <div className="space-y-2">
              <Label htmlFor="sku">{t("sku")}</Label>
              <Input id="sku" {...register("sku")} />
              {errors.sku && <p className="text-sm text-destructive">{errors.sku.message}</p>}
            </div>

            <div className="space-y-2">
              <Label htmlFor="name">{t("name")}</Label>
              <Input id="name" {...register("name")} />
              {errors.name && <p className="text-sm text-destructive">{errors.name.message}</p>}
            </div>

            <div className="space-y-2">
              <Label>{t("productType")}</Label>
              <ProductTypeSelect control={control} name="productType" />
              {errors.productType && <p className="text-sm text-destructive">{errors.productType.message}</p>}
            </div>

            <div className="space-y-2">
              <Label>{t("uom")}</Label>
              <UomSelect control={control} name="inventoryUomId" />
              {errors.inventoryUomId && (
                <p className="text-sm text-destructive">{errors.inventoryUomId.message}</p>
              )}
            </div>

            {serverError && (
              <div className="rounded-md bg-destructive/10 p-3 text-sm text-destructive" role="alert">
                {serverError}
              </div>
            )}

            <div className="flex gap-2">
              <Button type="submit" disabled={createMutation.isPending}>
                {createMutation.isPending ? t("saving") : t("save")}
              </Button>
              <Button type="button" variant="outline" onClick={() => router.back()}>
                {t("cancel")}
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}