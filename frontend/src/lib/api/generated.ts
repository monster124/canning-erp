/**
 * ФАЙЛ ГЕНЕРИРУЕТСЯ: npm run generate:api
 *   (openapi-typescript ../openapi/swagger.yaml -o src/lib/api/generated.ts)
 *
 * Вручную НЕ редактировать. Ниже — минимальный рабочий каркас типов,
 * соответствующих swagger.yaml; при первой генерации будет заменён.
 */

export type UUID = string;

export type ProductType = "raw_material" | "packaging" | "finished_goods";
export type DocStatus = "draft" | "confirmed" | "cancelled";
export type ProductionOrderStatus = "draft" | "planned" | "in_progress" | "completed" | "cancelled";
export type POStatus = "draft" | "sent" | "confirmed" | "received" | "cancelled" | "closed";

export interface UomUnit {
  id: UUID;
  code: string;
  category: "weight" | "volume" | "unit";
}

export interface Product {
  id: UUID;
  sku: string;
  name: string;
  product_type: ProductType;
  inventory_uom: UomUnit | null;
  is_active: boolean;
  created_at: string;
}

export interface StockBalance {
  product_id: UUID;
  sku: string;
  product_name: string;
  warehouse: string;
  qty_available: number;
  qty_reserved: number;
  wac_value: number | null;
}

export interface FefoAllocation {
  product_id: UUID;
  lot_id: UUID;
  lot_number: string;
  /** В ЕДИНИЦАХ ПАРТИИ (lot.UOMID) */
  quantity: number;
  uom_id: UUID;
  expiry_date: string | null;
  was_split: boolean;
  is_near_expiry: boolean;
}

export interface FefoWarning {
  type: "near_expiry" | "skipped_expired" | "skipped_quarantine";
  lot_id: UUID;
  lot_number: string;
  message: string;
}

export interface FefoPreviewResult {
  allocations: FefoAllocation[];
  warnings: FefoWarning[];
  total_allocated: number;
  total_available: number;
}

export interface ReceiptDocument {
  id: UUID;
  doc_number: string;
  doc_date: string;
  supplier: string;
  warehouse: string;
  status: DocStatus;
  lines_count: number;
}

export interface IssueDocument {
  id: UUID;
  doc_number: string;
  doc_date: string;
  warehouse: string;
  status: DocStatus;
  lines_count: number;
}

export interface PurchaseOrder {
  id: UUID;
  po_number: string;
  supplier: string;
  expected_date: string | null;
  currency: string;
  total_value: number | null;
  status: POStatus;
  lines_count: number;
}

export interface ProductionOrder {
  id: UUID;
  order_number: string;
  product_name: string;
  quantity: number;
  planned_start: string | null;
  status: ProductionOrderStatus;
}

export interface TraceNode {
  id: string;
  node_type: "lot" | "production" | "shipment" | "product";
  lot_number?: string;
  sku?: string;
  product_name?: string;
  quantity?: number;
  uom?: string;
  date?: string;
  children: TraceNode[];
}

export interface Paginated<T> {
  items: T[];
  total: number;
}

export interface paths {
  [key: string]: { [method: string]: { responses: { [code: string]: unknown } } };
}