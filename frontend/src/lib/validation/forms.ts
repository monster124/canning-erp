import { z } from "zod";

export const productFormSchema = z.object({
  sku: z
    .string()
    .min(2, "SKU: минимум 2 символа")
    .max(40, "SKU: максимум 40 символов")
    .regex(/^[A-Za-z0-9_-]+$/, "SKU: только латиница, цифры, - и _"),
  name: z.string().min(2, "Название: минимум 2 символа").max(200),
  productType: z.enum(["raw_material", "packaging", "finished_goods"]),
  inventoryUomId: z.string().uuid("Выберите единицу измерения"),
});
export type ProductFormInput = z.infer<typeof productFormSchema>;

export const receiptLineSchema = z.object({
  productId: z.string().uuid(),
  quantity: z.number().positive("Количество должно быть > 0"),
  lotNumber: z.string().optional(),
  expiryDate: z.string().optional(),
  unitCost: z.number().nonnegative().optional(),
});
export type ReceiptLineInput2 = z.infer<typeof receiptLineSchema>;

export const issueLineSchema = z.object({
  productId: z.string().uuid(),
  quantity: z.number().positive("Количество должно быть > 0"),
  uomId: z.string().optional(),
});
export type IssueLineInput2 = z.infer<typeof issueLineSchema>;

export const issueFormSchema = z.object({
  warehouseId: z.string().uuid("Выберите склад"),
  locationId: z.string().optional(),
  lines: z.array(issueLineSchema).min(1, "Минимум одна строка"),
});
export type IssueFormInput = z.infer<typeof issueFormSchema>;