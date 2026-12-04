import type { DivisionCode, WorkOrderStatus } from "@/lib/types";

export type WorkOrderType =
  | "BREAKDOWN"
  | "PREVENTIVE"
  | "INSPECTION"
  | "CORRECTIVE";

export type WorkOrderPriority = "EMERGENCY" | "HIGH" | "MEDIUM" | "LOW";

export type WorkResult =
  | "COMPLETED"
  | "PARTIALLY_COMPLETED"
  | "NEEDS_FOLLOW_UP";

export type DowntimeType = "PLANNED" | "UNPLANNED";

export type OperatingCondition =
  | "STOPPED"
  | "LIMITED_OPERATION"
  | "STILL_RUNNING";

export type BreakdownStatus = "OPEN" | "IN_PROGRESS" | "RESOLVED" | "CANCELLED";

export type PMScheduleStatus =
  | "SCHEDULED"
  | "IN_PROGRESS"
  | "COMPLETED"
  | "RESCHEDULED"
  | "SKIPPED";

export type MaterialTxType = "REQUEST" | "ISSUE" | "RETURN";

export type InspectionClassification = "NORMAL" | "PERINGATAN" | "KRITIS";

export type VerificationStatus =
  | "NOT_SUBMITTED"
  | "PENDING"
  | "APPROVED"
  | "REWORK";

export interface AssetReference {
  id: string;
  asset_code: string;
  name: string;
  asset_type: string;
  division_id: string;
  division_code: DivisionCode;
  area_name: string;
  line_name?: string;
}

export interface PersonnelReference {
  id: string;
  employee_id: string;
  full_name: string;
  role: string;
  division_code: DivisionCode;
}

export interface WOEtaHistory {
  id: string;
  work_order_id: string;
  previous_eta?: string | null;
  new_eta: string;
  reason: string;
  updated_by: string;
  updated_by_name?: string;
  updated_at: string;
}

export interface WOShiftLog {
  id: string;
  work_order_id: string;
  operational_date: string;
  shift_code: string;
  performed_by: string;
  performed_by_name?: string;
  recorded_by: string;
  recorded_by_name?: string;
  action_summary: string;
  blockers?: string | null;
  waiting_parts_note?: string | null;
  next_steps?: string | null;
  started_at: string;
  ended_at?: string | null;
  recorded_at: string;
}

export interface InspectionParameterSpec {
  param_name: string;
  unit: string;
  normal_min?: number | null;
  normal_max?: number | null;
  warning_min?: number | null;
  warning_max?: number | null;
  critical_min?: number | null;
  critical_max?: number | null;
}

export interface InspectionReading {
  id?: string;
  param_name: string;
  unit: string;
  value: number;
  status?: string;
  status_label?: InspectionClassification;
  classification: InspectionClassification;
  requires_follow_up?: boolean;
  notes?: string;
  recorded_at: string;
}

export interface InspectionTemplate {
  id: string;
  asset_id?: string | null;
  asset_code?: string;
  asset_name?: string;
  asset_type?: string | null;
  inspection_type: string;
  frequency: "DAILY" | "WEEKLY" | "MONTHLY" | "QUARTERLY" | "CUSTOM";
  parameters: InspectionParameterSpec[];
  is_active: boolean;
}

export interface SparePartItem {
  id: string;
  part_code: string;
  description: string;
  unit: string;
  warehouse_loc?: string | null;
  available_stock: number;
  reorder_point?: number | null;
  unit_cost: number;
  inventory_synced_at?: string | null;
}

export interface WOMaterialTransaction {
  id: string;
  work_order_id: string;
  wo_number?: string;
  asset_id: string;
  spare_part_id: string;
  part_code?: string;
  part_description?: string;
  unit?: string;
  external_tx_no?: string | null;
  tx_type: MaterialTxType;
  quantity: number;
  unit_cost_snapshot: number;
  warehouse_ref?: string | null;
  component_position_id?: string | null;
  reconciled: boolean;
  transacted_by?: string | null;
  transacted_by_name?: string;
  transacted_at: string;
}

export interface BreakdownReport {
  id: string;
  report_no: string;
  asset_id: string;
  asset_code?: string;
  asset_name?: string;
  area_name?: string;
  work_request_ref?: string | null;
  symptom: string;
  problem_category?: string | null;
  operating_condition: OperatingCondition;
  impact_description?: string | null;
  priority: WorkOrderPriority;
  is_safety_hazard: boolean;
  k3_escalated_at?: string | null;
  reported_by: string;
  reported_by_name?: string;
  occurred_at: string;
  recorded_at: string;
  downtime_started_at?: string | null;
  status: BreakdownStatus;
  linked_wo_id?: string | null;
  linked_wo_number?: string | null;
}

export interface PMPlan {
  id: string;
  asset_id: string;
  asset_code?: string;
  asset_name?: string;
  plan_year: number;
  title: string;
  schedule_basis: "CALENDAR" | "OPERATING_HOURS";
  interval_value: number;
  interval_unit: "DAYS" | "WEEKS" | "MONTHS" | "HOURS";
  work_instruction?: string | null;
  safety_requirements?: string | null;
  checklist_template: string[];
  standard_materials: Array<{ part_code: string; qty: number; unit: string }>;
  is_active: boolean;
}

export interface PMRescheduleHistory {
  id: string;
  old_planned_date: string;
  new_planned_date: string;
  reason: string;
  rescheduled_by: string;
  rescheduled_at: string;
}

export interface PMSchedule {
  id: string;
  pm_plan_id: string;
  plan_title?: string;
  pm_plan_title?: string;
  asset_id: string;
  asset_code?: string;
  asset_name?: string;
  area_name?: string;
  original_planned_date: string;
  planned_date: string;
  target_op_hours?: number | null;
  reschedule_reason?: string | null;
  rescheduled_by?: string | null;
  rescheduled_by_name?: string | null;
  rescheduled_at?: string | null;
  reschedule_history?: PMRescheduleHistory[];
  status: PMScheduleStatus;
  work_order_id?: string | null;
  wo_number?: string | null;
  created_at: string;
}

export interface WorkOrder {
  id: string;
  wo_number: string;
  wo_type: WorkOrderType;
  asset_id: string;
  asset_code?: string;
  asset_name?: string;
  area_name?: string;
  division_id: string;
  division_code?: DivisionCode;
  breakdown_report_id?: string | null;
  pm_schedule_id?: string | null;
  inspection_template_id?: string | null;
  external_wo_ref?: string | null;
  status: WorkOrderStatus;
  work_result?: WorkResult | null;
  priority: WorkOrderPriority;
  is_safety_hazard?: boolean;
  assigned_to?: string | null;
  assigned_to_name?: string | null;
  assigned_by?: string | null;
  predicted_completion_at?: string | null;
  diagnosis?: string | null;
  failure_category?: string | null;
  root_cause?: string | null;
  action_taken?: string | null;
  checklist_results?: Array<{ item: string; checked: boolean; note?: string }>;
  inspection_readings?: InspectionReading[];
  occurred_at?: string | null;
  work_started_at?: string | null;
  waiting_minutes: number;
  active_repair_minutes: number;
  asset_ready_at?: string | null;
  downtime_type?: DowntimeType | null;
  labor_cost: number;
  contractor_cost: number;
  other_cost: number;
  manual_log_ref?: string | null;
  operational_date: string;
  origin_shift?: string | null;
  submitted_by?: string | null;
  submitted_at?: string | null;
  verification_status?: VerificationStatus;
  verified_by?: string | null;
  verified_by_name?: string | null;
  verified_at?: string | null;
  verifier_notes?: string | null;
  closed_at?: string | null;
  total_material_cost?: number;
  version: number;
  created_by: string;
  created_at: string;
  updated_at: string;
  eta_history?: WOEtaHistory[];
  shift_logs?: WOShiftLog[];
  material_transactions?: WOMaterialTransaction[];
}

export interface CreateBreakdownInput {
  asset_id: string;
  work_request_ref?: string;
  symptom: string;
  problem_category?: string;
  operating_condition: OperatingCondition;
  impact_description?: string;
  priority: WorkOrderPriority;
  is_safety_hazard: boolean;
  occurred_at: string;
  reported_by?: string;
}

export interface CreateWorkOrderInput {
  wo_type: WorkOrderType;
  asset_id: string;
  division_id?: string;
  priority: WorkOrderPriority;
  breakdown_report_id?: string;
  pm_schedule_id?: string;
  inspection_template_id?: string;
  assigned_to?: string;
  predicted_completion_at?: string;
  origin_shift?: string;
  downtime_type?: DowntimeType;
  manual_log_ref?: string;
  occurred_at?: string;
}

export interface UpdateEtaInput {
  new_eta: string;
  reason: string;
}

export interface UpdateExecutionInput {
  version: number;
  diagnosis?: string;
  failure_category?: string;
  root_cause?: string;
  action_taken?: string;
  waiting_minutes?: number;
  active_repair_minutes?: number;
  asset_ready_at?: string;
  work_result?: WorkResult;
  status?: WorkOrderStatus;
}

export interface CreateShiftLogInput {
  operational_date: string;
  shift_code: string;
  performed_by: string;
  recorded_by: string;
  action_summary: string;
  blockers?: string;
  waiting_parts_note?: string;
  next_steps?: string;
  started_at: string;
  ended_at?: string;
}

export interface SubmitWorkOrderInput {
  work_result?: WorkResult;
  version?: number;
}

export interface VerifyWorkOrderInput {
  decision: "APPROVE" | "REWORK";
  approved?: boolean;
  verifier_notes?: string;
  verified_by?: string;
}

export interface CloseWorkOrderInput {
  work_result?: WorkResult;
  closed_by?: string;
}

export interface ReschedulePMInput {
  planned_date: string;
  reason: string;
  rescheduled_by?: string;
}

export interface RequestMaterialInput {
  spare_part_id: string;
  part_code?: string;
  quantity: number;
  warehouse_ref?: string;
  external_tx_no?: string;
  mark_waiting_part: boolean;
}

export interface ReconcileMaterialInput {
  spare_part_id: string;
  part_code?: string;
  tx_type: "ISSUE" | "RETURN";
  quantity: number;
  external_tx_no: string;
  warehouse_ref?: string;
  unit_cost_snapshot?: number;
  resume_work_order?: boolean;
}

export interface SubmitInspectionReadingsInput {
  template_id?: string;
  readings: Array<{
    param_name: string;
    value: number;
    unit: string;
    notes?: string;
  }>;
}

export interface InspectionSubmitResult {
  work_order_id: string;
  template_id?: string;
  overall_status: string;
  overall_status_label: InspectionClassification;
  counts: { normal: number; warning: number; critical: number };
  has_critical_findings: boolean;
  readings: InspectionReading[];
}

const UUID_REGEX =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function isValidUuid(value?: string | null): boolean {
  return Boolean(value && UUID_REGEX.test(value.trim()));
}

/**
 * Automatically classify a numeric field inspection measurement against
 * template parameter thresholds (URS 4.7: Normal / Peringatan / Kritis),
 * mirroring backend EvaluateReading semantics for both symmetric and
 * band-style upper/lower threshold parameters.
 */
export function classifyInspectionValue(
  value: number,
  spec: InspectionParameterSpec
): InspectionClassification {
  if (Number.isNaN(value)) return "NORMAL";

  const hasNormalMin =
    spec.normal_min !== undefined && spec.normal_min !== null;
  const hasNormalMax =
    spec.normal_max !== undefined && spec.normal_max !== null;
  const hasWarnMin =
    spec.warning_min !== undefined && spec.warning_min !== null;
  const hasWarnMax =
    spec.warning_max !== undefined && spec.warning_max !== null;
  const hasCritMin =
    spec.critical_min !== undefined && spec.critical_min !== null;
  const hasCritMax =
    spec.critical_max !== undefined && spec.critical_max !== null;

  // 1. Check Normal band first so upper-band critical_min (e.g. >= 7.1)
  // never falsely triggers on normal values (e.g. 1.5).
  if (
    (!hasNormalMin || value >= spec.normal_min!) &&
    (!hasNormalMax || value <= spec.normal_max!)
  ) {
    return "NORMAL";
  }

  // 2. High-side breach (value > normal_max)
  if (hasNormalMax && value > spec.normal_max!) {
    if (
      hasCritMin &&
      spec.critical_min! >= spec.normal_max! &&
      value >= spec.critical_min!
    ) {
      return "KRITIS";
    }
    if (
      hasCritMax &&
      spec.critical_max! >= spec.normal_max! &&
      value >= spec.critical_max!
    ) {
      return "KRITIS";
    }
    if (hasWarnMax && value > spec.warning_max!) {
      return "KRITIS";
    }
    return "PERINGATAN";
  }

  // 3. Low-side breach (value < normal_min)
  if (hasNormalMin && value < spec.normal_min!) {
    if (
      hasCritMax &&
      spec.critical_max! <= spec.normal_min! &&
      value <= spec.critical_max!
    ) {
      return "KRITIS";
    }
    if (
      hasCritMin &&
      spec.critical_min! <= spec.normal_min! &&
      value <= spec.critical_min!
    ) {
      return "KRITIS";
    }
    if (hasWarnMin && value < spec.warning_min!) {
      return "KRITIS";
    }
    return "PERINGATAN";
  }

  return "NORMAL";
}

/**
 * Normalize backend classification strings (WARNING/CRITICAL or PERINGATAN/KRITIS)
 * to Bahasa Indonesia UI enum.
 */
export function normalizeClassification(
  raw?: string | null
): InspectionClassification {
  const upper = (raw ?? "NORMAL").toUpperCase();
  if (upper === "CRITICAL" || upper === "KRITIS") return "KRITIS";
  if (upper === "WARNING" || upper === "PERINGATAN") return "PERINGATAN";
  return "NORMAL";
}

export function formatCurrencyIDR(amount: number): string {
  return new Intl.NumberFormat("id-ID", {
    style: "currency",
    currency: "IDR",
    maximumFractionDigits: 0,
  }).format(amount);
}

export function formatDateID(dateStr?: string | null): string {
  if (!dateStr) return "—";
  const parsed = new Date(
    dateStr.length === 10 ? `${dateStr}T00:00:00+07:00` : dateStr
  );
  if (Number.isNaN(parsed.getTime())) return dateStr;
  return new Intl.DateTimeFormat("id-ID", {
    timeZone: "Asia/Jakarta",
    day: "2-digit",
    month: "short",
    year: "numeric",
  }).format(parsed);
}

export function toLocalDateTimeInputValue(iso?: string | null): string {
  const date = iso ? new Date(iso) : new Date();
  if (Number.isNaN(date.getTime())) return "";
  // Format as YYYY-MM-DDTHH:mm in Asia/Jakarta (+07:00)
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Jakarta",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).formatToParts(date);
  const get = (t: string) => parts.find((p) => p.type === t)?.value ?? "00";
  const hour = get("hour") === "24" ? "00" : get("hour");
  return `${get("year")}-${get("month")}-${get("day")}T${hour}:${get("minute")}`;
}

export function localWibInputToIso(localValue: string): string {
  if (!localValue) return new Date().toISOString();
  // Local datetime string "YYYY-MM-DDTHH:mm" treated explicitly as +07:00 WIB
  if (localValue.includes("+") || localValue.endsWith("Z")) {
    return new Date(localValue).toISOString();
  }
  const normalized = localValue.length === 16 ? `${localValue}:00+07:00` : `${localValue}+07:00`;
  const parsed = new Date(normalized);
  return Number.isNaN(parsed.getTime()) ? new Date().toISOString() : parsed.toISOString();
}
