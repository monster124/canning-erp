/**
 * types-shim: реэкспорты из generated.ts + compile-time проверки
 * совместимости с camelCase-потребителями (страницы используют
 * camelCase: productName, poNumber и т.п.).
 *
 * Если generated-тип разойдётся с shim-контрактом — сборка упадёт
 * ЗДЕСЬ, а не на 40-й странице.
 */

import type {
  Product, StockBalance, FefoAllocation, FefoPreviewResult,
  ReceiptDocument, IssueDocument, PurchaseOrder, ProductionOrder,
  TraceNode, UomUnit, UUID,
} from "./generated";

// ══════════════════════════════════════════════════════════
// 1. Реэкспорты сырых типов (snake_case — как отдаёт Go)
// ══════════════════════════════════════════════════════════
export type {
  Product, StockBalance, FefoAllocation, FefoPreviewResult,
  ReceiptDocument, IssueDocument, PurchaseOrder, ProductionOrder,
  TraceNode, UomUnit, UUID,
};

// ══════════════════════════════════════════════════════════
// 2. CamelCase-проекции (для страниц)
// ══════════════════════════════════════════════════════════
export interface ProductView {
  id: UUID;
  sku: string;
  name: string;
  productType: Product["product_type"];
  inventoryUom: UomUnit | null;
  isActive: boolean;
  createdAt: string;
}

export interface StockBalanceView {
  productId: UUID;
  sku: string;
  productName: string;
  warehouse: string;
  qtyAvailable: number;
  qtyReserved: number;
  wacValue: number | null;
}

export interface FefoAllocationView {
  productId: UUID;
  lotId: UUID;
  lotNumber: string;
  /** ЕДИНИЦЫ ПАРТИИ */
  quantity: number;
  uomId: UUID;
  expiryDate: string | null;
  wasSplit: boolean;
  isNearExpiry: boolean;
}

export interface FefoPreviewResultView {
  allocations: FefoAllocationView[];
  warnings: FefoPreviewResult["warnings"];
  totalAllocated: number;
  totalAvailable: number;
}

export interface PurchaseOrderView {
  id: UUID;
  poNumber: string;
  supplier: string;
  expectedDate: string | null;
  currency: string;
  totalValue: number | null;
  status: PurchaseOrder["status"];
  linesCount: number;
}

export interface TraceResult {
  tree: TraceNode;
  direction: "forward" | "backward";
}
export type TraceDirection = TraceResult["direction"];

export interface TraceTreeNode extends TraceNode {}

export interface ExpiryTriage {
  expired: number;
  critical: number;
  warning: number;
  ok: number;
}

export interface ExpiryTriageRow {
  lotId: UUID;
  lotNumber: string;
  productId: UUID;
  sku: string;
  productName: string;
  qtyAvailable: number;
  expiryDate: string;
  triageLevel: "expired" | "critical" | "warning" | "ok";
  valueAtRisk: number | null;
}

// ══════════════════════════════════════════════════════════
// 3. Compile-time проверки: snake ↔ camel соответствие
//    (если generated изменит поле — ошибка здесь, а не в страницах)
// ══════════════════════════════════════════════════════════

// Product: product_type ↔ productType
const _productCheck: ProductView = {
  id: "",
  sku: "",
  name: "",
  productType: undefined as unknown as ProductView["productType"],
  inventoryUom: null,
  isActive: true,
  createdAt: "",
};
type _AssertProduct = ProductView extends { productType: Product["product_type"] } ? true : never;
const _productOK: _AssertProduct = true;

// StockBalance: qty_available ↔ qtyAvailable
type _AssertStock = StockBalanceView["qtyAvailable"] extends StockBalance["qty_available"] ? true : never;
const _stockOK: _AssertStock = true;

// FefoAllocation: lot_id ↔ lotId, was_split ↔ wasSplit
type _AssertAlloc =
  FefoAllocationView extends {
    lotId: FefoAllocation["lot_id"];
    quantity: FefoAllocation["quantity"];
    uomId: FefoAllocation["uom_id"];
    wasSplit: FefoAllocation["was_split"];
    isNearExpiry: FefoAllocation["is_near_expiry"];
  }
    ? true
    : never;
const _allocOK: _AssertAlloc = true;

// PurchaseOrder: po_number ↔ poNumber
type _AssertPO = PurchaseOrderView["poNumber"] extends PurchaseOrder["po_number"] ? true : never;
const _poOK: _AssertPO = true;

// Страницы используют View-типы — реэкспорт под их именами
export type { ProductView as Product };
export type { StockBalanceView as StockBalance };
export type { FefoAllocationView, FefoPreviewResultView as FefoPreviewResult };
export type { PurchaseOrderView as PurchaseOrder };
export type { TraceResult, TraceDirection, TraceTreeNode, ExpiryTriage, ExpiryTriageRow };