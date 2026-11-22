// ================================================================
// DTO — типы, соответствующие Go-структурам из бэкенда.
// В production генерируются автоматически из OpenAPI/Swagger spec
// через openapi-typescript или orval.
// ================================================================

// ── Auth ──
export type LoginRequest = components["schemas"]["LoginRequest"];
export type LoginResponse = components["schemas"]["LoginResponse"];
export type AuthUser = components["schemas"]["AuthUser"];

// ── Products ──
export type Product = components["schemas"]["Product"];
export type ProductType = components["schemas"]["ProductType"];
export type ProductStatus = components["schemas"]["ProductStatus"];
export type StorageTempClass = components["schemas"]["StorageTempClass"];
export type ProductListParams = {
  type?: ProductType;
  status?: ProductStatus;
  categoryId?: string;
  search?: string;
  limit?: number;
  offset?: number;
};

// ── Inventory ──
export type StockBalance = components["schemas"]["StockBalance"];
export type ReceiptInput = components["schemas"]["ReceiptInput"];
export type ReceiptLineInput = components["schemas"]["ReceiptLineInput"];
export type IssueInput = components["schemas"]["IssueInput"];
export type IssueLineInput = components["schemas"]["IssueLineInput"];

// ── FEFO ──
export type FEFOPreviewResult = components["schemas"]["FEFOPreviewResult"];
export type FEFOResult = components["schemas"]["FEFOResult"];
export type FEFOAllocation = components["schemas"]["FEFOAllocation"];
export type FEFOWarning = components["schemas"]["FEFOWarning"];

// ── Production ──
export type ProductionOrder = components["schemas"]["ProductionOrder"];
export type ProductionOrderStatus = components["schemas"]["ProductionOrderStatus"];

// ── MRP ──
export type MRPRunResult = components["schemas"]["MRPRunResult"];
export type MRPRecommendation = components["schemas"]["MRPRecommendation"];
export type RecommendationStatus = components["schemas"]["RecommendationStatus"];

// ── Generic PaginatedResponse (легаси-сигнатура) ──
// Сгенерированные типы конкретны (PaginatedProducts и т.д.).
// Дженерик сохранён для обратной совместимости хуков; новые хуки
// используют конкретные типы из generated.ts.
export interface PaginatedResponse<T> {
  data: T[];
  total: number;
  limit: number;
  offset: number;
}

// Type-level проверка: сгенерированные пагинации совместимы с легаси-дженериком
// (если дрейфнут — компиляция упадёт здесь, а не в рантайме)
const _checkProducts: PaginatedResponse<Product> =
  {} as components["schemas"]["PaginatedProducts"];
const _checkBalances: PaginatedResponse<StockBalance> =
  {} as components["schemas"]["PaginatedStockBalances"];

// ── API Error ──
export type ApiError = components["schemas"]["Error"];

// --- Auth ---
export interface LoginRequest {
  email: string;
  password: string;
}

export interface LoginResponse {
  accessToken: string;
  refreshToken: string;
  refreshExp: string; // ISO 8601
  mustChangePassword: boolean;
  roles: string[];
}

export interface AuthUser {
  id: string;
  email: string;
  fullName: string;
  locale: string;
  roles: string[];
  permissions: string[];
}

// --- Products ---
export interface Product {
  id: string;
  sku: string;
  barcode: string | null;
  name: string;
  description: string | null;
  categoryId: string | null;
  type: ProductType;
  status: ProductStatus;
  baseUomId: string;
  inventoryUomId: string;
  procurementUomId: string | null;
  shelfLifeDays: number | null;
  storageTempClass: StorageTempClass;
  defaultLocationId: string | null;
  netWeightKg: number | null;
  grossWeightKg: number | null;
  volumeL: number | null;
  attributes: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
}

export type ProductType =
  | "raw_material"
  | "semi_finished"
  | "finished_good"
  | "packaging"
  | "consumable";

export type ProductStatus = "draft" | "active" | "discontinued";

export type StorageTempClass = "ambient" | "cool" | "frozen" | "controlled";

export interface ProductListParams {
  type?: ProductType;
  status?: ProductStatus;
  categoryId?: string;
  search?: string;
  limit?: number;
  offset?: number;
}

export interface PaginatedResponse<T> {
  data: T[];
  total: number;
  limit: number;
  offset: number;
}

// --- Inventory ---
export interface StockBalance {
  id: string;
  productId: string;
  warehouseId: string;
  locationId: string;
  uomId: string;
  qtyOnHand: number;
  qtyReserved: number;
  qtyAvailable: number;
  lastMovementAt: string | null;
  // Joined fields
  productSku?: string;
  productName?: string;
  productBarcode?: string;
  warehouseCode?: string;
  warehouseName?: string;
  locationCode?: string;
}

export interface ReceiptInput {
  supplierId: string | null;
  warehouseId: string;
  supplierDocNumber?: string;
  supplierDocDate?: string;
  lines: ReceiptLineInput[];
  notes?: string;
}

export interface ReceiptLineInput {
  productId: string;
  quantity: number;
  uomId: string;
  lotNumber: string;
  productionDate?: string;
  expiryDate?: string;
  locationId: string;
  unitCost?: number;
  notes?: string;
}

export interface IssueInput {
  warehouseId: string;
  issueReason: string;
  lines: IssueLineInput[];
  notes?: string;
}

export interface IssueLineInput {
  productId: string;
  quantity: number;
  uomId: string;
  notes?: string;
}

// --- FEFO ---
export interface FEFOPreviewResult {
  docId: string;
  previews: FEFOResult[];
}

export interface FEFOResult {
  allocations: FEFOAllocation[];
  totalAllocated: number;
  totalAvailable: number;
  warnings: FEFOWarning[];
}

export interface FEFOAllocation {
  productId: string;
  lotId: string;
  lotNumber: string;
  quantity: number;
  uomId: string;
  expiryDate: string | null;
  wasSplit: boolean;
  isNearExpiry: boolean;
}

export interface FEFOWarning {
  type: string;
  lotId: string;
  lotNumber: string;
  message: string;
  expiryDate?: string;
}

// --- Production ---
export interface ProductionOrder {
  id: string;
  orderNumber: string;
  orderDate: string;
  status: ProductionOrderStatus;
  productId: string;
  plannedQty: number;
  actualQty: number;
  scrapQty: number;
  uomId: string;
  bomVersionId: string | null;
  priority: number;
  materialsConsumed: boolean;
  notes: string;
}

export type ProductionOrderStatus =
  | "draft"
  | "planned"
  | "in_progress"
  | "quality_check"
  | "completed"
  | "rejected"
  | "cancelled";

// --- MRP ---
export interface MRPRunResult {
  runId: string;
  runNumber: string;
  ordersProcessed: number;
  productsCalculated: number;
  recommendations: number;
  totalValue: number;
  durationMs: number;
}

export interface MRPRecommendation {
  id: string;
  runId: string;
  productId: string;
  uomId: string;
  supplierId: string | null;
  isPreferredSupplier: boolean;
  totalNetQty: number;
  safetyStockQty: number;
  totalToOrder: number;
  moq: number | null;
  orderMultiple: number;
  roundedOrderQty: number;
  earliestNeedDate: string;
  latestOrderDate: string;
  suggestedOrderDate: string;
  leadTimeDays: number;
  unitPrice: number;
  currency: string;
  totalCost: number;
  status: RecommendationStatus;
  notes: string;
}

export type RecommendationStatus =
  | "draft"
  | "approved"
  | "rejected"
  | "auto_approved";

// --- API Error ---
export interface ApiError {
  error: string;
  code?: string;
  details?: Record<string, unknown>;
}