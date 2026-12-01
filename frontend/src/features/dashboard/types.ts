import type {
  ApiMeta,
  AssetStatus,
  DivisionCode,
  WorkOrderStatus,
} from "@/lib/types";

export type DataViewState =
  | "LOADING"
  | "SUCCESS"
  | "EMPTY"
  | "DATA_UNAVAILABLE"
  | "ERROR"
  | "STALE_DATA";

export type WorkOrderType = "BREAKDOWN" | "PM" | "INSPECTION" | "CORRECTIVE";

export interface DashboardFilters {
  dateFrom: string;
  dateTo: string;
  division: DivisionCode | "";
  area: string;
  line: string;
  assetCategory: string;
  woType: WorkOrderType | "";
  woStatus: WorkOrderStatus | "";
  shift: string;
}

export const INITIAL_DASHBOARD_FILTERS: DashboardFilters = {
  dateFrom: "",
  dateTo: "",
  division: "",
  area: "",
  line: "",
  assetCategory: "",
  woType: "",
  woStatus: "",
  shift: "",
};

export interface FilterOptionItem {
  value: string;
  label: string;
}

export interface DashboardFilterOptions {
  divisions?: FilterOptionItem[];
  areas?: FilterOptionItem[];
  lines?: FilterOptionItem[];
  assetCategories?: FilterOptionItem[];
  shifts?: FilterOptionItem[];
}

export interface CoreDivisionItem {
  id: string;
  code: DivisionCode;
  name: string;
  description?: string;
}

export interface AssetOverviewSummary {
  total_assets: number | null;
  open_breakdowns: number | null;
  overdue_work_orders: number | null;
  pm_compliance_pct: number | null;
}

export interface AssetStatusCount {
  status: AssetStatus;
  count: number | null;
}

export interface WorkOrderStatusCount {
  status: WorkOrderStatus;
  count: number | null;
}

export interface DashboardOverviewData {
  module?: string;
  owner?: string;
  urs_ref?: string[];
  summary?: AssetOverviewSummary;
  assets_by_status?: AssetStatusCount[];
  work_orders_by_status?: WorkOrderStatusCount[];
  note?: string;
}

export interface KpiMetricItem {
  code: string;
  name?: string | null;
  value: number | null;
  unit: string | null;
  status: string;
  target_value?: number | null;
  warning_threshold?: number | null;
  critical_threshold?: number | null;
  version?: number | null;
  effective_from?: string | null;
  approved_by?: string | null;
  definition_approved?: boolean | null;
}

export interface DashboardKpiData {
  urs_ref?: string[];
  metrics?: KpiMetricItem[];
}

export interface BreakdownDowntimeItem {
  id?: string;
  label: string;
  asset_code?: string | null;
  division?: DivisionCode | null;
  downtime_minutes: number | null;
  incident_count: number | null;
  shift?: string | null;
}

export interface DashboardBreakdownData {
  urs_ref?: string[];
  items?: BreakdownDowntimeItem[];
}

export interface MaintenanceCostSummary {
  planned_cost: number | null;
  unplanned_cost: number | null;
  breakdown_cost: number | null;
  budget_amount: number | null;
  currency?: string | null;
}

export interface MaintenanceCostItem {
  period_label: string;
  division?: DivisionCode | null;
  planned_cost: number | null;
  unplanned_cost: number | null;
  breakdown_cost: number | null;
  budget_amount: number | null;
}

export interface DashboardCostData {
  urs_ref?: string[];
  summary?: MaintenanceCostSummary;
  items?: MaintenanceCostItem[];
}

export interface SparePartUsageSummary {
  total_net_warehouse_issue: number | null;
  date_basis?: string | null;
}

export interface SparePartTrendItem {
  period_label: string;
  net_warehouse_issue: number | null;
}

export interface SparePartAnalysisItem {
  part_code: string;
  part_name: string;
  theoretical_qty: number | null;
  net_warehouse_issue_qty: number | null;
  current_stock: number | null;
  reorder_point: number | null;
  unit?: string | null;
  movement_category?: "HIGH_USAGE" | "SLOW_MOVING" | "NORMAL" | string | null;
  stockout_risk?: boolean | null;
}

export interface DashboardSparePartData {
  urs_ref?: string[];
  summary?: SparePartUsageSummary | null;
  monthly_trends?: SparePartTrendItem[];
  yearly_trends?: SparePartTrendItem[];
  items?: SparePartAnalysisItem[];
}

export interface SectionState<T> {
  status: DataViewState;
  data: T | null;
  meta: ApiMeta | null;
  errorMessage: string | null;
}

export const FILTER_FIELD_LABELS: Record<keyof DashboardFilters, string> = {
  dateFrom: "Tanggal Mulai",
  dateTo: "Tanggal Akhir",
  division: "Divisi",
  area: "Area",
  line: "Lini",
  assetCategory: "Kategori Aset",
  woType: "Jenis WO",
  woStatus: "Status WO",
  shift: "Shift",
};

export const DIVISION_DISPLAY_LABELS: Record<DivisionCode, string> = {
  MAINTENANCE: "Maintenance",
  UTILITY: "Utility",
  BUILDING: "Building Maintenance",
  SPARE_PART: "Spare Part",
};

export const WO_TYPE_DISPLAY_LABELS: Record<WorkOrderType, string> = {
  BREAKDOWN: "Breakdown",
  PM: "Preventive Maintenance (PM)",
  INSPECTION: "Inspeksi",
  CORRECTIVE: "Corrective",
};

export function formatFilterValueDisplay(
  key: keyof DashboardFilters,
  value: string
): string {
  if (key === "dateFrom" || key === "dateTo") {
    return formatDateWIB(value);
  }
  if (key === "division" && value in DIVISION_DISPLAY_LABELS) {
    return DIVISION_DISPLAY_LABELS[value as DivisionCode];
  }
  if (key === "woType" && value in WO_TYPE_DISPLAY_LABELS) {
    return WO_TYPE_DISPLAY_LABELS[value as WorkOrderType];
  }
  return value;
}

export function getActiveFilterEntries(
  filters: DashboardFilters
): Array<{ key: keyof DashboardFilters; label: string; value: string; displayValue: string }> {
  const keys = Object.keys(filters) as Array<keyof DashboardFilters>;
  return keys
    .filter((k) => Boolean(filters[k]))
    .map((k) => ({
      key: k,
      label: FILTER_FIELD_LABELS[k],
      value: filters[k],
      displayValue: formatFilterValueDisplay(k, filters[k]),
    }));
}

/**
 * Formats nullable numeric metrics without ever coercing null/undefined to 0 (ALCOA Legible).
 */
export function formatNullableNumber(
  value: number | null | undefined,
  unit?: string | null
): string {
  if (value === null || value === undefined || Number.isNaN(value)) {
    return "Data belum tersedia";
  }
  const formatted = new Intl.NumberFormat("id-ID", {
    maximumFractionDigits: 2,
  }).format(value);
  return unit ? `${formatted} ${unit}` : formatted;
}

export function formatNumericOnly(value: number): string {
  return new Intl.NumberFormat("id-ID", {
    maximumFractionDigits: 2,
  }).format(value);
}

export function validateDateRange(
  dateFrom: string,
  dateTo: string
): string | null {
  if (dateFrom && dateTo && dateFrom > dateTo) {
    return "Tanggal mulai tidak boleh lebih besar dari tanggal akhir.";
  }
  return null;
}

export function formatDateWIB(dateStr?: string | null): string {
  if (!dateStr) return "Belum tersedia";
  // Anchor YYYY-MM-DD at WIB midnight to avoid UTC day-shift.
  const iso = /^\d{4}-\d{2}-\d{2}$/.test(dateStr)
    ? `${dateStr}T00:00:00+07:00`
    : dateStr;
  const parsed = new Date(iso);
  if (Number.isNaN(parsed.getTime())) return dateStr;
  return new Intl.DateTimeFormat("id-ID", {
    timeZone: "Asia/Jakarta",
    dateStyle: "medium",
  }).format(parsed);
}

export function formatCurrentDateWIB(date: Date): string {
  return new Intl.DateTimeFormat("id-ID", {
    timeZone: "Asia/Jakarta",
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
  }).format(date);
}

export const WORK_ORDER_TYPE_API_MAP: Record<WorkOrderType, string> = {
  BREAKDOWN: "BREAKDOWN",
  PM: "PREVENTIVE",
  INSPECTION: "INSPECTION",
  CORRECTIVE: "CORRECTIVE",
};

export function buildDashboardQuery(filters: DashboardFilters): string {
  const params = new URLSearchParams();
  if (filters.dateFrom) params.set("from", filters.dateFrom);
  if (filters.dateTo) params.set("to", filters.dateTo);
  if (filters.division) params.set("division", filters.division);
  if (filters.area) params.set("area", filters.area);
  if (filters.line) params.set("line", filters.line);
  if (filters.assetCategory) params.set("asset_category", filters.assetCategory);
  if (filters.woType) {
    params.set("wo_type", WORK_ORDER_TYPE_API_MAP[filters.woType]);
  }
  if (filters.woStatus) params.set("wo_status", filters.woStatus);
  if (filters.shift) params.set("shift", filters.shift);
  const qs = params.toString();
  return qs ? `?${qs}` : "";
}

export function getBreakdownItemKey(item: BreakdownDowntimeItem): string {
  const base = item.id || item.asset_code || item.label;
  return [base, item.division ?? "", item.shift ?? ""].join("::");
}

export function getCostItemKey(item: MaintenanceCostItem): string {
  return [item.period_label, item.division ?? ""].join("::");
}

export function isCostDataEmpty(data?: DashboardCostData): boolean {
  if (!data) return true;
  const s = data.summary;
  const hasSummaryValue =
    s != null &&
    (s.planned_cost !== null ||
      s.unplanned_cost !== null ||
      s.breakdown_cost !== null ||
      s.budget_amount !== null);
  return !hasSummaryValue && (data.items?.length ?? 0) === 0;
}
