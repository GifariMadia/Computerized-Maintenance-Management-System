import { apiFetchWithStatus, type ApiFetchResult } from "@/lib/api-client";
import type { AuthUser, WorkOrderStatus } from "@/lib/types";
import type { Asset } from "@/features/assets/asset-data";
import {
  classifyInspectionValue,
  isValidUuid,
  normalizeClassification,
  type AssetReference,
  type BreakdownReport,
  type CloseWorkOrderInput,
  type CreateBreakdownInput,
  type CreateShiftLogInput,
  type CreateWorkOrderInput,
  type InspectionReading,
  type InspectionSubmitResult,
  type InspectionTemplate,
  type PMPlan,
  type PMSchedule,
  type ReconcileMaterialInput,
  type RequestMaterialInput,
  type ReschedulePMInput,
  type SparePartItem,
  type SubmitInspectionReadingsInput,
  type SubmitWorkOrderInput,
  type UpdateEtaInput,
  type UpdateExecutionInput,
  type VerifyWorkOrderInput,
  type WOEtaHistory,
  type WOMaterialTransaction,
  type WorkOrder,
  type WorkOrderPriority,
  type WorkOrderType,
  type WOShiftLog,
} from "./maintenance-types";
import {
  PILOT_ASSETS,
  PILOT_BREAKDOWNS,
  PILOT_INSPECTION_TEMPLATES,
  PILOT_MATERIAL_TXS,
  PILOT_PERSONNEL,
  PILOT_PM_PLANS,
  PILOT_PM_SCHEDULES,
  PILOT_SPARE_PARTS,
  PILOT_WORK_ORDERS,
} from "./pilot-seed";

// References remain in project documentation; users see the actionable message.
function cleanErrorMessage(message?: string): string | undefined {
  return message?.replace(/\s*\(URS\s+[^)]*\)/gi, "");
}

export type DataSourceMode = "live" | "pilot";

// Never replace a previously connected backend with temporary local writes.
let activeSourceMode: DataSourceMode | null = null;
function blockPilotFallback(): boolean {
  return process.env.NODE_ENV === "production" || activeSourceMode === "live";
}


export interface ApiActionResult<T> {
  ok: boolean;
  source: DataSourceMode;
  data?: T;
  error?: string;
  errorCode?: string;
  status?: number;
}

export interface MaintenanceBootstrapData {
  source: DataSourceMode;
  backendMode?: string;
  unavailableSections: string[];
  assets?: AssetReference[];
  currentUser?: AuthUser;
  workOrders: WorkOrder[];
  breakdowns: BreakdownReport[];
  pmPlans: PMPlan[];
  pmSchedules: PMSchedule[];
  inspectionTemplates: InspectionTemplate[];
  spareParts: SparePartItem[];
  materialTransactions: WOMaterialTransaction[];
  syncedAtWib: string;
}

export interface WorkOrderFilterParams {
  status?: WorkOrderStatus | "";
  wo_type?: WorkOrderType | "";
  priority?: WorkOrderPriority | "";
  division_id?: string;
  asset_id?: string;
}

// ============================================================================
// Local Pilot In-Memory Fallback Store (clean state when backend is offline)
// ============================================================================
interface PilotStore {
  workOrders: WorkOrder[];
  breakdowns: BreakdownReport[];
  pmPlans: PMPlan[];
  pmSchedules: PMSchedule[];
  inspectionTemplates: InspectionTemplate[];
  spareParts: SparePartItem[];
  materialTransactions: WOMaterialTransaction[];
  seenExternalTxNos: Set<string>;
}

function cloneSeed(): PilotStore {
  const materialTxs = PILOT_MATERIAL_TXS.map((tx) => ({ ...tx }));
  const seen = new Set<string>();
  for (const tx of materialTxs) {
    if (tx.external_tx_no) seen.add(tx.external_tx_no.toUpperCase());
  }
  return {
    workOrders: PILOT_WORK_ORDERS.map((wo) => ({
      ...wo,
      eta_history: (wo.eta_history ?? []).map((e) => ({ ...e })),
      shift_logs: (wo.shift_logs ?? []).map((s) => ({ ...s })),
      inspection_readings: (wo.inspection_readings ?? []).map((r) => ({ ...r })),
      material_transactions: (wo.material_transactions ?? []).map((m) => ({
        ...m,
      })),
    })),
    breakdowns: PILOT_BREAKDOWNS.map((b) => ({ ...b })),
    pmPlans: PILOT_PM_PLANS.map((p) => ({
      ...p,
      checklist_template: [...p.checklist_template],
      standard_materials: p.standard_materials.map((m) => ({ ...m })),
    })),
    pmSchedules: PILOT_PM_SCHEDULES.map((s) => ({ ...s })),
    inspectionTemplates: PILOT_INSPECTION_TEMPLATES.map((t) => ({
      ...t,
      parameters: t.parameters.map((p) => ({ ...p })),
    })),
    spareParts: PILOT_SPARE_PARTS.map((sp) => ({ ...sp })),
    materialTransactions: materialTxs,
    seenExternalTxNos: seen,
  };
}

let pilotStore: PilotStore = cloneSeed();

export function resetPilotStore(): void {
  pilotStore = cloneSeed();
}

function generateId(prefix: string): string {
  const rand = Math.random().toString(36).slice(2, 8);
  return `${prefix}-${Date.now().toString(36)}-${rand}`;
}

function generateIdempotencyKey(action: string): string {
  const rand =
    typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
      ? crypto.randomUUID()
      : `${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
  return `cmms-mod3-${action}-${rand}`;
}

function findAssetMeta(assetId: string) {
  return PILOT_ASSETS.find((a) => a.id === assetId);
}

function findPersonnelName(userId?: string | null): string | undefined {
  if (!userId) return undefined;
  return PILOT_PERSONNEL.find((p) => p.id === userId)?.full_name ?? userId;
}

function extractListItems<T>(data: unknown): T[] {
  if (Array.isArray(data)) return data as T[];
  if (data && typeof data === "object" && "items" in data) {
    const items = (data as { items?: unknown }).items;
    if (Array.isArray(items)) return items as T[];
  }
  return [];
}

function isOfflineOrUnimplemented(status: number, code?: string): boolean {
  return (
    status === 0 ||
    status === 404 ||
    status === 501 ||
    status === 502 ||
    status === 503 ||
    code === "ENDPOINT_NOT_READY" ||
    code === "NOT_IMPLEMENTED"
  );
}

function normalizeWorkOrder(raw: WorkOrder): WorkOrder {
  const asset = findAssetMeta(raw.asset_id);
  const readings = (raw.inspection_readings ?? []).map((r) => {
    const rawAny = r as InspectionReading & { measured_value?: number };
    const val =
      typeof r.value === "number"
        ? r.value
        : typeof rawAny.measured_value === "number"
          ? rawAny.measured_value
          : 0;
    const cls = normalizeClassification(
      r.status_label ?? r.classification ?? r.status
    );
    return {
      ...r,
      value: val,
      status_label: cls,
      classification: cls,
    };
  });

  const verificationStatus =
    raw.verification_status ??
    (raw.status === "CLOSED"
      ? "APPROVED"
      : raw.status === "REWORK"
        ? "REWORK"
        : raw.status === "PENDING_VERIFICATION"
          ? raw.verified_at
            ? "APPROVED"
            : "PENDING"
          : "NOT_SUBMITTED");

  return {
    ...raw,
    asset_code: raw.asset_code ?? asset?.asset_code,
    asset_name: raw.asset_name ?? asset?.name,
    area_name: raw.area_name ?? asset?.area_name,
    division_code: raw.division_code ?? asset?.division_code,
    assigned_to_name:
      raw.assigned_to_name ?? findPersonnelName(raw.assigned_to),
    verified_by_name:
      raw.verified_by_name ?? findPersonnelName(raw.verified_by),
    verification_status: verificationStatus,
    waiting_minutes: raw.waiting_minutes ?? 0,
    active_repair_minutes: raw.active_repair_minutes ?? 0,
    labor_cost: raw.labor_cost ?? 0,
    contractor_cost: raw.contractor_cost ?? 0,
    other_cost: raw.other_cost ?? 0,
    version: raw.version ?? 1,
    inspection_readings: readings,
    eta_history: Array.isArray(raw.eta_history)
      ? raw.eta_history
      : raw.eta_history
        ? [raw.eta_history as unknown as WOEtaHistory]
        : [],
    shift_logs: Array.isArray(raw.shift_logs) ? raw.shift_logs : [],
    material_transactions: Array.isArray(raw.material_transactions)
      ? raw.material_transactions
      : [],
  };
}

function normalizeBreakdown(raw: BreakdownReport): BreakdownReport {
  const asset = findAssetMeta(raw.asset_id);
  return {
    ...raw,
    asset_code: raw.asset_code ?? asset?.asset_code,
    asset_name: raw.asset_name ?? asset?.name,
    area_name: raw.area_name ?? asset?.area_name,
    reported_by_name:
      raw.reported_by_name ?? findPersonnelName(raw.reported_by),
  };
}

function normalizePMPlan(raw: PMPlan): PMPlan {
  const asset = findAssetMeta(raw.asset_id);
  const rawChecklist: unknown[] = Array.isArray(raw.checklist_template)
    ? (raw.checklist_template as unknown[])
    : [];
  const checklist_template = rawChecklist
    .map((entry) => {
      if (typeof entry === "string") return entry;
      if (entry && typeof entry === "object") {
        const obj = entry as {
          code?: string;
          task?: string;
          label?: string;
          item?: string;
        };
        const text = obj.task ?? obj.label ?? obj.item ?? "";
        if (obj.code && text) return `${obj.code}: ${text}`;
        return text || obj.code || "";
      }
      return "";
    })
    .filter(Boolean);

  return {
    ...raw,
    asset_code: raw.asset_code ?? asset?.asset_code,
    asset_name: raw.asset_name ?? asset?.name,
    checklist_template,
    standard_materials: Array.isArray(raw.standard_materials)
      ? raw.standard_materials
      : [],
  };
}

function normalizePMSchedule(raw: PMSchedule): PMSchedule {
  const asset = findAssetMeta(raw.asset_id);
  const resolvedTitle = raw.plan_title ?? raw.pm_plan_title;
  return {
    ...raw,
    plan_title: resolvedTitle,
    pm_plan_title: raw.pm_plan_title ?? resolvedTitle,
    asset_code: raw.asset_code ?? asset?.asset_code,
    asset_name: raw.asset_name ?? asset?.name,
    area_name: raw.area_name ?? asset?.area_name,
    rescheduled_by_name:
      raw.rescheduled_by_name ?? findPersonnelName(raw.rescheduled_by),
  };
}

// ============================================================================
// Bootstrap & Read Queries
// ============================================================================
async function fetchBootstrapSection<T>(path: string): Promise<ApiFetchResult<T>> {
  try {
    return await apiFetchWithStatus<T>(path);
  } catch {
    return {
      status: 0,
      envelope: {
        success: false,
        error: { code: "NETWORK_ERROR", message: "Tidak dapat menghubungi layanan." },
        meta: { timestamp_wib: new Date().toISOString() },
      },
    };
  }
}

export async function fetchMaintenanceBootstrap(): Promise<MaintenanceBootstrapData> {
  try {
    const [woRes, bdRes, pmPlanRes, pmSchedRes, tplRes, spRes] =
      await Promise.all([
        fetchBootstrapSection<{ items?: WorkOrder[]; mode?: string; note?: string }>("/work-orders"),
        fetchBootstrapSection<{ items?: BreakdownReport[] }>("/breakdowns"),
        fetchBootstrapSection<{ items?: PMPlan[] }>("/pm-plans"),
        fetchBootstrapSection<{ items?: PMSchedule[] }>("/pm-schedules"),
        fetchBootstrapSection<{ items?: InspectionTemplate[] }>(
          "/inspections/templates"
        ),
        fetchBootstrapSection<{ items?: SparePartItem[] }>("/spare-parts"),
      ]);

    const isStub = [woRes.envelope.data?.mode, woRes.envelope.data?.note]
      .some((value) => value?.toLowerCase().includes("stub"));
    const liveWorkOrdersOk =
      woRes.status >= 200 &&
      woRes.status < 300 &&
      woRes.envelope.success &&
      !isStub;

    if (!liveWorkOrdersOk && !isStub && !isOfflineOrUnimplemented(woRes.status, woRes.envelope.error?.code)) {
      activeSourceMode = "live";
      return {
        source: "live",
        backendMode: "unavailable",
        unavailableSections: ["Work Order", "Breakdown", "Rencana PM", "Jadwal PM", "Template inspeksi", "Spare part"],
        workOrders: [], breakdowns: [], pmPlans: [], pmSchedules: [],
        inspectionTemplates: [], spareParts: [], materialTransactions: [],
        syncedAtWib: new Date().toISOString(),
      };
    }

    if (liveWorkOrdersOk) {
      activeSourceMode = "live";
      const unavailableSections = [
        ["Breakdown", bdRes],
        ["Rencana PM", pmPlanRes],
        ["Jadwal PM", pmSchedRes],
        ["Template inspeksi", tplRes],
        ["Spare part", spRes],
      ].filter(([, result]) => {
        const response = result as typeof bdRes;
        return response.status < 200 || response.status >= 300 || !response.envelope.success;
      }).map(([name]) => name as string);
      let assets: AssetReference[] | undefined;
      let currentUser: AuthUser | undefined;
      if (woRes.envelope.data?.mode === "postgres") {
        const session = await fetchBootstrapSection<{ user?: AuthUser }>("/auth/me");
        if (session.envelope.success) currentUser = session.envelope.data?.user;
        assets = [];
        let page = 1;
        let total = 0;
        do {
          const result = await fetchBootstrapSection<{ items: Asset[]; total: number }>(`/assets?page=${page}&page_size=100`);
          if (result.status < 200 || result.status >= 300 || !result.envelope.success ||
              !Array.isArray(result.envelope.data?.items) || typeof result.envelope.data?.total !== "number") {
            unavailableSections.push("Daftar aset");
            assets = [];
            break;
          }
          const data = result.envelope.data;
          total = data.total;
          assets.push(...data.items.filter((asset) => asset.status !== "DEACTIVATED").map((asset) => ({
            id: asset.id, asset_code: asset.asset_code, name: asset.name,
            asset_type: asset.asset_type, division_id: "", division_code: asset.division_code,
            area_name: asset.area_name ?? "", line_name: asset.line_name ?? undefined,
          })));
          if (data.items.length === 0) break;
          page += 1;
        } while ((page - 1) * 100 < total);
      }
      const workOrders = extractListItems<WorkOrder>(woRes.envelope.data).map(
        normalizeWorkOrder
      );
      const rawBreakdowns =
        bdRes.status >= 200 && bdRes.status < 300 && bdRes.envelope.success
          ? extractListItems<BreakdownReport>(bdRes.envelope.data).map(
              normalizeBreakdown
            )
          : [];
      // Older backends may not include the linked WO in the breakdown payload.
      // Resolve it from the same authenticated response, without inventing data.
      const latestWorkByBreakdown = new Map<string, WorkOrder>();
      for (const wo of workOrders) {
        if (!wo.breakdown_report_id) continue;
        const previous = latestWorkByBreakdown.get(wo.breakdown_report_id);
        if (!previous || wo.created_at > previous.created_at ||
            (wo.created_at === previous.created_at && wo.id > previous.id)) {
          latestWorkByBreakdown.set(wo.breakdown_report_id, wo);
        }
      }
      const breakdowns = rawBreakdowns.map((report) => {
        const work = latestWorkByBreakdown.get(report.id);
        return report.linked_wo_id || !work ? report : {
          ...report, linked_wo_id: work.id, linked_wo_number: work.wo_number,
        };
      });
      const pmPlans =
        pmPlanRes.status >= 200 &&
        pmPlanRes.status < 300 &&
        pmPlanRes.envelope.success
          ? extractListItems<PMPlan>(pmPlanRes.envelope.data).map(
              normalizePMPlan
            )
          : [];
      const pmSchedules =
        pmSchedRes.status >= 200 &&
        pmSchedRes.status < 300 &&
        pmSchedRes.envelope.success
          ? extractListItems<PMSchedule>(pmSchedRes.envelope.data).map(
              normalizePMSchedule
            )
          : [];
      const inspectionTemplates =
        tplRes.status >= 200 && tplRes.status < 300 && tplRes.envelope.success
          ? extractListItems<InspectionTemplate>(tplRes.envelope.data)
          : [];
      const spareParts =
        spRes.status >= 200 && spRes.status < 300 && spRes.envelope.success
          ? extractListItems<SparePartItem>(spRes.envelope.data)
          : [];

      // Aggregate material transactions across loaded WOs
      const materialTransactions: WOMaterialTransaction[] = [];
      for (const wo of workOrders) {
        for (const tx of wo.material_transactions ?? []) {
          materialTransactions.push({
            ...tx,
            wo_number: tx.wo_number ?? wo.wo_number,
          });
        }
      }

      return {
        source: "live",
        backendMode: woRes.envelope.data?.mode,
        unavailableSections,
        assets,
        currentUser,
        workOrders,
        breakdowns,
        pmPlans,
        pmSchedules,
        inspectionTemplates,
        spareParts,
        materialTransactions,
        syncedAtWib:
          woRes.envelope.meta?.timestamp_wib ?? new Date().toISOString(),
      };
    }
  } catch {
    // Backend unreachable -> clean fallback to local pilot state
  }

  if (blockPilotFallback()) {
    activeSourceMode = "live";
    return {
      source: "live", backendMode: "unavailable",
      unavailableSections: ["Work Order", "Breakdown", "Rencana PM", "Jadwal PM", "Template inspeksi", "Spare part", "Daftar aset"],
      assets: [], workOrders: [], breakdowns: [], pmPlans: [], pmSchedules: [],
      inspectionTemplates: [], spareParts: [], materialTransactions: [],
      syncedAtWib: new Date().toISOString(),
    };
  }
  activeSourceMode = "pilot";
  return {
    source: "pilot",
    unavailableSections: [],
    workOrders: pilotStore.workOrders.map(normalizeWorkOrder),
    breakdowns: pilotStore.breakdowns.map(normalizeBreakdown),
    pmPlans: [...pilotStore.pmPlans],
    pmSchedules: pilotStore.pmSchedules.map(normalizePMSchedule),
    inspectionTemplates: [...pilotStore.inspectionTemplates],
    spareParts: [...pilotStore.spareParts],
    materialTransactions: [...pilotStore.materialTransactions],
    syncedAtWib: new Date().toISOString(),
  };
}

export async function fetchWorkOrders(
  filters?: WorkOrderFilterParams
): Promise<ApiActionResult<WorkOrder[]>> {
  const qs = new URLSearchParams();
  if (filters?.status) qs.set("status", filters.status);
  if (filters?.wo_type) qs.set("wo_type", filters.wo_type);
  if (filters?.priority) qs.set("priority", filters.priority);
  if (filters?.division_id) qs.set("division_id", filters.division_id);
  if (filters?.asset_id) qs.set("asset_id", filters.asset_id);
  const query = qs.toString() ? `?${qs.toString()}` : "";

  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<{
      items?: WorkOrder[];
    }>(`/work-orders${query}`);
    if (status >= 200 && status < 300 && envelope.success) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: extractListItems<WorkOrder>(envelope.data).map(normalizeWorkOrder),
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error: cleanErrorMessage(envelope.error?.message) ?? "Gagal memuat daftar Work Order.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const filtered = pilotStore.workOrders.filter((wo) => {
    if (filters?.status && wo.status !== filters.status) return false;
    if (filters?.wo_type && wo.wo_type !== filters.wo_type) return false;
    if (filters?.priority && wo.priority !== filters.priority) return false;
    if (filters?.division_id && wo.division_id !== filters.division_id)
      return false;
    if (filters?.asset_id && wo.asset_id !== filters.asset_id) return false;
    return true;
  });

  return {
    ok: true,
    source: "pilot",
    data: filtered.map(normalizeWorkOrder),
  };
}

export async function fetchWorkOrderDetail(
  workOrderId: string
): Promise<ApiActionResult<WorkOrder>> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<WorkOrder>(
      `/work-orders/${encodeURIComponent(workOrderId)}`
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: normalizeWorkOrder(envelope.data),
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error: cleanErrorMessage(envelope.error?.message) ?? "Gagal memuat detail Work Order.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const found = pilotStore.workOrders.find((w) => w.id === workOrderId);
  if (!found) {
    return {
      ok: false,
      source: "pilot",
      status: 404,
      error: "Work Order tidak ditemukan pada data pilot.",
    };
  }
  return { ok: true, source: "pilot", data: normalizeWorkOrder(found) };
}

// ============================================================================
// Breakdown Reporting (URS 4.1)
// ============================================================================
export async function createBreakdownReport(
  input: CreateBreakdownInput
): Promise<ApiActionResult<BreakdownReport>> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<BreakdownReport>(
      "/breakdowns",
      {
        method: "POST",
        idempotencyKey: generateIdempotencyKey("breakdown"),
        body: JSON.stringify(input),
      }
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: normalizeBreakdown(envelope.data),
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error: cleanErrorMessage(envelope.error?.message) ?? "Gagal menyimpan laporan breakdown.",
      };
    }
  } catch {
    // fallback to local pilot mode
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  if (!input.asset_id || !input.symptom.trim()) {
    return {
      ok: false,
      source: "pilot",
      status: 400,
      error: "Aset dan deskripsi gejala breakdown wajib diisi.",
    };
  }

  const nowIso = new Date().toISOString();
  const asset = findAssetMeta(input.asset_id);
  const seq = String(pilotStore.breakdowns.length + 10).padStart(3, "0");
  const report: BreakdownReport = {
    id: generateId("bd"),
    report_no: `BD-2026-1130-${seq}`,
    asset_id: input.asset_id,
    asset_code: asset?.asset_code ?? "AST-UNKNOWN",
    asset_name: asset?.name ?? "Aset Engineering",
    area_name: asset?.area_name ?? "Site Pulogadung",
    work_request_ref: input.work_request_ref?.trim() || null,
    symptom: input.symptom.trim(),
    problem_category: input.problem_category?.trim() || "Umum",
    operating_condition: input.operating_condition,
    impact_description: input.impact_description?.trim() || null,
    priority: input.is_safety_hazard ? "EMERGENCY" : input.priority,
    is_safety_hazard: input.is_safety_hazard,
    k3_escalated_at: input.is_safety_hazard ? nowIso : null,
    reported_by: input.reported_by ?? "user-tech-01",
    reported_by_name: findPersonnelName(input.reported_by ?? "user-tech-01"),
    occurred_at: input.occurred_at || nowIso,
    recorded_at: nowIso,
    downtime_started_at:
      input.operating_condition === "STOPPED" ? input.occurred_at || nowIso : null,
    status: "OPEN",
  };

  pilotStore.breakdowns = [report, ...pilotStore.breakdowns];
  return { ok: true, source: "pilot", data: report };
}

// ============================================================================
// Work Order Creation & Lifecycle (URS 4.2, 4.3, 4.10–4.12)
// ============================================================================
export async function createWorkOrder(
  input: CreateWorkOrderInput
): Promise<ApiActionResult<WorkOrder>> {
  const livePayload: CreateWorkOrderInput = {
    ...input,
    division_id: isValidUuid(input.division_id) ? input.division_id : undefined,
  };
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<WorkOrder>(
      "/work-orders",
      {
        method: "POST",
        idempotencyKey: generateIdempotencyKey("create-wo"),
        body: JSON.stringify(livePayload),
      }
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: normalizeWorkOrder(envelope.data),
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error: cleanErrorMessage(envelope.error?.message) ?? "Gagal membuat Work Order baru.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const asset = findAssetMeta(input.asset_id);
  const nowIso = new Date().toISOString();
  const typePrefix =
    input.wo_type === "BREAKDOWN"
      ? "BD"
      : input.wo_type === "PREVENTIVE"
        ? "PM"
        : input.wo_type === "INSPECTION"
          ? "INS"
          : "COR";
  const seq = String(420 + pilotStore.workOrders.length).padStart(4, "0");

  const linkedBreakdown = input.breakdown_report_id
    ? pilotStore.breakdowns.find((b) => b.id === input.breakdown_report_id)
    : undefined;

  const newWO: WorkOrder = {
    id: generateId("wo"),
    wo_number: `WO-${typePrefix}-2026-${seq}`,
    wo_type: input.wo_type,
    asset_id: input.asset_id,
    asset_code: asset?.asset_code ?? "AST-UNKNOWN",
    asset_name: asset?.name ?? "Aset Engineering",
    area_name: asset?.area_name ?? "Site Pulogadung",
    division_id: input.division_id || asset?.division_id || "div-maintenance",
    division_code: asset?.division_code ?? "MAINTENANCE",
    breakdown_report_id: input.breakdown_report_id ?? null,
    pm_schedule_id: input.pm_schedule_id ?? null,
    inspection_template_id: input.inspection_template_id ?? null,
    status: "OPEN",
    work_result: null,
    priority: input.priority,
    is_safety_hazard: linkedBreakdown?.is_safety_hazard ?? false,
    assigned_to: input.assigned_to ?? "user-tech-01",
    assigned_to_name: findPersonnelName(input.assigned_to ?? "user-tech-01"),
    assigned_by: "user-spv-01",
    predicted_completion_at: input.predicted_completion_at ?? null,
    occurred_at: input.occurred_at ?? linkedBreakdown?.occurred_at ?? nowIso,
    waiting_minutes: 0,
    active_repair_minutes: 0,
    downtime_type:
      input.downtime_type ??
      (input.wo_type === "BREAKDOWN" ? "UNPLANNED" : "PLANNED"),
    labor_cost: 0,
    contractor_cost: 0,
    other_cost: 0,
    manual_log_ref: input.manual_log_ref?.trim() || null,
    operational_date: nowIso.slice(0, 10),
    origin_shift: input.origin_shift ?? "SHIFT_1",
    verification_status: "NOT_SUBMITTED",
    version: 1,
    created_by: "user-spv-01",
    created_at: nowIso,
    updated_at: nowIso,
    eta_history: [],
    shift_logs: [],
    material_transactions: [],
  };

  pilotStore.workOrders = [newWO, ...pilotStore.workOrders];
  if (linkedBreakdown) {
    linkedBreakdown.linked_wo_id = newWO.id;
    linkedBreakdown.linked_wo_number = newWO.wo_number;
    linkedBreakdown.status = "IN_PROGRESS";
  }

  return { ok: true, source: "pilot", data: newWO };
}

export async function updateWorkOrderEta(
  workOrderId: string,
  input: UpdateEtaInput
): Promise<
  ApiActionResult<{
    work_order: WorkOrder;
    eta_entry?: WOEtaHistory;
    eta_history?: WOEtaHistory[];
  }>
> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<{
      work_order: WorkOrder;
      eta_history?: WOEtaHistory | WOEtaHistory[] | null;
    }>(`/work-orders/${encodeURIComponent(workOrderId)}/eta`, {
      method: "PATCH",
      idempotencyKey: generateIdempotencyKey("wo-eta"),
      body: JSON.stringify({
        new_eta: input.new_eta,
        reason: input.reason,
      }),
    });
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      const normalized = normalizeWorkOrder(envelope.data.work_order);
      const rawHistory = envelope.data.eta_history;
      if (Array.isArray(rawHistory)) {
        normalized.eta_history = rawHistory;
        return {
          ok: true,
          source: "live",
          data: {
            work_order: normalized,
            eta_history: rawHistory,
          },
        };
      }
      if (rawHistory && typeof rawHistory === "object") {
        const entry: WOEtaHistory = {
          ...rawHistory,
          updated_by_name:
            rawHistory.updated_by_name ??
            findPersonnelName(rawHistory.updated_by),
        };
        return {
          ok: true,
          source: "live",
          data: {
            work_order: normalized,
            eta_entry: entry,
          },
        };
      }
      return {
        ok: true,
        source: "live",
        data: {
          work_order: normalized,
        },
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error: cleanErrorMessage(envelope.error?.message) ?? "Gagal memperbarui ETA Work Order.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const wo = pilotStore.workOrders.find((w) => w.id === workOrderId);
  if (!wo) {
    return { ok: false, source: "pilot", status: 404, error: "WO tidak ditemukan." };
  }
  if (!input.reason.trim()) {
    return {
      ok: false,
      source: "pilot",
      status: 400,
      error: "Alasan perubahan ETA wajib diisi.",
    };
  }
  if (wo.status === "CLOSED" || wo.status === "CANCELLED") {
    return {
      ok: false,
      source: "pilot",
      status: 409,
      error: "ETA tidak dapat diubah pada WO yang sudah ditutup atau dibatalkan.",
    };
  }

  const entry: WOEtaHistory = {
    id: generateId("eta"),
    work_order_id: workOrderId,
    previous_eta: wo.predicted_completion_at ?? null,
    new_eta: input.new_eta,
    reason: input.reason.trim(),
    updated_by: "user-tech-01",
    updated_by_name: "Budi Santoso",
    updated_at: new Date().toISOString(),
  };

  wo.predicted_completion_at = input.new_eta;
  wo.eta_history = [entry, ...(wo.eta_history ?? [])];
  wo.version += 1;
  wo.updated_at = entry.updated_at;

  return {
    ok: true,
    source: "pilot",
    data: { work_order: normalizeWorkOrder(wo), eta_history: wo.eta_history },
  };
}

export async function updateWorkOrderExecution(
  workOrderId: string,
  input: UpdateExecutionInput
): Promise<ApiActionResult<WorkOrder>> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<WorkOrder>(
      `/work-orders/${encodeURIComponent(workOrderId)}/execution`,
      {
        method: "PATCH",
        idempotencyKey: generateIdempotencyKey("wo-exec"),
        body: JSON.stringify(input),
      }
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: normalizeWorkOrder(envelope.data),
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error:
          cleanErrorMessage(envelope.error?.message) ?? "Gagal menyimpan catatan eksekusi WO.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const wo = pilotStore.workOrders.find((w) => w.id === workOrderId);
  if (!wo) {
    return { ok: false, source: "pilot", status: 404, error: "WO tidak ditemukan." };
  }
  if (wo.version !== input.version) {
    return {
      ok: false,
      source: "pilot",
      status: 409,
      errorCode: "VERSION_CONFLICT",
      error: `Konflik versi (diharapkan v${wo.version}, dikirim v${input.version}). Muat ulang WO terlebih dahulu.`,
    };
  }
  if (wo.status === "CLOSED" || wo.status === "CANCELLED") {
    return {
      ok: false,
      source: "pilot",
      status: 409,
      error: "WO yang sudah ditutup tidak dapat diubah eksekusinya.",
    };
  }

  const nowIso = new Date().toISOString();
  if (input.status) {
    wo.status = input.status;
    if (input.status === "IN_PROGRESS" && !wo.work_started_at) {
      wo.work_started_at = nowIso;
    }
  } else if (wo.status === "OPEN") {
    wo.status = "IN_PROGRESS";
    wo.work_started_at = wo.work_started_at ?? nowIso;
  }

  if (input.diagnosis !== undefined) wo.diagnosis = input.diagnosis;
  if (input.failure_category !== undefined)
    wo.failure_category = input.failure_category;
  if (input.root_cause !== undefined) wo.root_cause = input.root_cause;
  if (input.action_taken !== undefined) wo.action_taken = input.action_taken;
  if (input.waiting_minutes !== undefined)
    wo.waiting_minutes = Math.max(0, input.waiting_minutes);
  if (input.active_repair_minutes !== undefined)
    wo.active_repair_minutes = Math.max(0, input.active_repair_minutes);
  if (input.asset_ready_at !== undefined)
    wo.asset_ready_at = input.asset_ready_at || null;
  if (input.work_result !== undefined) wo.work_result = input.work_result;

  wo.version += 1;
  wo.updated_at = nowIso;

  return { ok: true, source: "pilot", data: normalizeWorkOrder(wo) };
}

export async function createShiftLog(
  workOrderId: string,
  input: CreateShiftLogInput
): Promise<ApiActionResult<WOShiftLog>> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<WOShiftLog>(
      `/work-orders/${encodeURIComponent(workOrderId)}/shift-logs`,
      {
        method: "POST",
        idempotencyKey: generateIdempotencyKey("shift-log"),
        body: JSON.stringify(input),
      }
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: {
          ...envelope.data,
          performed_by_name:
            envelope.data.performed_by_name ??
            findPersonnelName(envelope.data.performed_by),
          recorded_by_name:
            envelope.data.recorded_by_name ??
            findPersonnelName(envelope.data.recorded_by),
        },
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error: cleanErrorMessage(envelope.error?.message) ?? "Gagal mencatat serah-terima shift.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const wo = pilotStore.workOrders.find((w) => w.id === workOrderId);
  if (!wo) {
    return { ok: false, source: "pilot", status: 404, error: "WO tidak ditemukan." };
  }

  const log: WOShiftLog = {
    id: generateId("sl"),
    work_order_id: workOrderId,
    operational_date: input.operational_date,
    shift_code: input.shift_code,
    performed_by: input.performed_by,
    performed_by_name: findPersonnelName(input.performed_by),
    recorded_by: input.recorded_by,
    recorded_by_name: findPersonnelName(input.recorded_by),
    action_summary: input.action_summary.trim(),
    blockers: input.blockers?.trim() || null,
    waiting_parts_note: input.waiting_parts_note?.trim() || null,
    next_steps: input.next_steps?.trim() || null,
    started_at: input.started_at,
    ended_at: input.ended_at || null,
    recorded_at: new Date().toISOString(),
  };

  wo.shift_logs = [log, ...(wo.shift_logs ?? [])];
  wo.updated_at = log.recorded_at;
  return { ok: true, source: "pilot", data: log };
}

export async function submitWorkOrder(
  workOrderId: string,
  input?: SubmitWorkOrderInput
): Promise<ApiActionResult<WorkOrder>> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<WorkOrder>(
      `/work-orders/${encodeURIComponent(workOrderId)}/submit`,
      {
        method: "POST",
        idempotencyKey: generateIdempotencyKey("wo-submit"),
        body: JSON.stringify({
          work_result: input?.work_result ?? "COMPLETED",
        }),
      }
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: normalizeWorkOrder(envelope.data),
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error:
          cleanErrorMessage(envelope.error?.message) ??
          "Transisi Submit verifikasi ditolak oleh server.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const wo = pilotStore.workOrders.find((w) => w.id === workOrderId);
  if (!wo) {
    return { ok: false, source: "pilot", status: 404, error: "WO tidak ditemukan." };
  }
  if (!["IN_PROGRESS", "REWORK"].includes(wo.status)) {
    return {
      ok: false,
      source: "pilot",
      status: 409,
      errorCode: "INVALID_STATE_TRANSITION",
      error: `WO berstatus ${wo.status} tidak dapat diajukan verifikasi. Status harus IN_PROGRESS atau REWORK.`,
    };
  }

  const nowIso = new Date().toISOString();
  wo.status = "PENDING_VERIFICATION";
  wo.verification_status = "PENDING";
  wo.work_result = input?.work_result ?? wo.work_result ?? "COMPLETED";
  wo.submitted_by = "user-tech-01";
  wo.submitted_at = nowIso;
  wo.version += 1;
  wo.updated_at = nowIso;

  return { ok: true, source: "pilot", data: normalizeWorkOrder(wo) };
}

export async function verifyWorkOrder(
  workOrderId: string,
  input: VerifyWorkOrderInput
): Promise<ApiActionResult<WorkOrder>> {
  const payload = {
    decision: input.decision,
    approved: input.decision === "APPROVE",
    verifier_notes: input.verifier_notes?.trim() || undefined,
    verified_by: input.verified_by,
  };

  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<WorkOrder>(
      `/work-orders/${encodeURIComponent(workOrderId)}/verify`,
      {
        method: "POST",
        idempotencyKey: generateIdempotencyKey("wo-verify"),
        body: JSON.stringify(payload),
      }
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: normalizeWorkOrder(envelope.data),
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error: cleanErrorMessage(envelope.error?.message) ?? "Verifikasi Work Order gagal.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const wo = pilotStore.workOrders.find((w) => w.id === workOrderId);
  if (!wo) {
    return { ok: false, source: "pilot", status: 404, error: "WO tidak ditemukan." };
  }
  if (wo.status !== "PENDING_VERIFICATION") {
    return {
      ok: false,
      source: "pilot",
      status: 409,
      errorCode: "INVALID_STATE_TRANSITION",
      error: `Hanya WO berstatus PENDING_VERIFICATION yang dapat diverifikasi (saat ini: ${wo.status}).`,
    };
  }
  if (input.decision === "REWORK" && !input.verifier_notes?.trim()) {
    return {
      ok: false,
      source: "pilot",
      status: 400,
      error: "Catatan supervisor wajib diisi saat mengembalikan WO ke REWORK.",
    };
  }

  const nowIso = new Date().toISOString();
  wo.verified_by = input.verified_by ?? "user-spv-01";
  wo.verified_by_name = findPersonnelName(wo.verified_by);
  wo.verified_at = nowIso;
  wo.verifier_notes = input.verifier_notes?.trim() || wo.verifier_notes || null;
  if (input.decision === "APPROVE") {
    wo.verification_status = "APPROVED";
  } else {
    wo.status = "REWORK";
    wo.verification_status = "REWORK";
  }
  wo.version += 1;
  wo.updated_at = nowIso;

  return { ok: true, source: "pilot", data: normalizeWorkOrder(wo) };
}

export async function closeWorkOrder(
  workOrderId: string,
  input?: CloseWorkOrderInput
): Promise<ApiActionResult<WorkOrder>> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<WorkOrder>(
      `/work-orders/${encodeURIComponent(workOrderId)}/close`,
      {
        method: "POST",
        idempotencyKey: generateIdempotencyKey("wo-close"),
        body: JSON.stringify(input ?? {}),
      }
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: normalizeWorkOrder(envelope.data),
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error: cleanErrorMessage(envelope.error?.message) ?? "Gagal menutup Work Order.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const wo = pilotStore.workOrders.find((w) => w.id === workOrderId);
  if (!wo) {
    return { ok: false, source: "pilot", status: 404, error: "WO tidak ditemukan." };
  }
  if (
    wo.status !== "PENDING_VERIFICATION" ||
    wo.verification_status !== "APPROVED"
  ) {
    return {
      ok: false,
      source: "pilot",
      status: 409,
      errorCode: "INVALID_STATE_TRANSITION",
      error:
        "WO harus sudah diverifikasi & disetujui Supervisor terlebih dahulu sebelum ditutup.",
    };
  }

  const nowIso = new Date().toISOString();
  wo.status = "CLOSED";
  wo.closed_at = nowIso;
  wo.asset_ready_at = wo.asset_ready_at ?? nowIso;
  wo.version += 1;
  wo.updated_at = nowIso;

  // Cascade update linked PM schedule & breakdown report atomically
  if (wo.pm_schedule_id) {
    const sched = pilotStore.pmSchedules.find(
      (s) => s.id === wo.pm_schedule_id
    );
    if (sched) sched.status = "COMPLETED";
  }
  if (wo.breakdown_report_id) {
    const bd = pilotStore.breakdowns.find(
      (b) => b.id === wo.breakdown_report_id
    );
    if (bd) bd.status = "RESOLVED";
  }

  return { ok: true, source: "pilot", data: normalizeWorkOrder(wo) };
}

// ============================================================================
// Preventive Maintenance (URS 4.4–4.5)
// ============================================================================
export async function reschedulePMSchedule(
  scheduleId: string,
  input: ReschedulePMInput
): Promise<ApiActionResult<PMSchedule>> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<PMSchedule>(
      `/pm-schedules/${encodeURIComponent(scheduleId)}/reschedule`,
      {
        method: "PATCH",
        idempotencyKey: generateIdempotencyKey("pm-resched"),
        body: JSON.stringify({
          planned_date: input.planned_date,
          reason: input.reason,
          rescheduled_by: input.rescheduled_by,
        }),
      }
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: normalizePMSchedule(envelope.data),
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error: cleanErrorMessage(envelope.error?.message) ?? "Gagal menjadwal ulang PM.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const sched = pilotStore.pmSchedules.find((s) => s.id === scheduleId);
  if (!sched) {
    return {
      ok: false,
      source: "pilot",
      status: 404,
      error: "Jadwal PM tidak ditemukan.",
    };
  }
  if (!input.reason.trim()) {
    return {
      ok: false,
      source: "pilot",
      status: 400,
      error: "Alasan penjadwalan ulang wajib diisi.",
    };
  }
  if (["COMPLETED", "IN_PROGRESS", "SKIPPED"].includes(sched.status)) {
    return {
      ok: false,
      source: "pilot",
      status: 409,
      error: "Jadwal PM yang sedang berjalan, selesai, atau dilewati tidak dapat dijadwalkan ulang.",
    };
  }

  const changedAt = new Date().toISOString();
  const changedBy = input.rescheduled_by ?? "user-spv-01";
  sched.reschedule_history = [
    ...(sched.reschedule_history ?? []),
    { id: generateIdempotencyKey("pm-history"), old_planned_date: sched.planned_date,
      new_planned_date: input.planned_date, reason: input.reason.trim(),
      rescheduled_by: changedBy, rescheduled_at: changedAt },
  ];
  sched.planned_date = input.planned_date;
  sched.reschedule_reason = input.reason.trim();
  sched.rescheduled_by = changedBy;
  sched.rescheduled_by_name = findPersonnelName(sched.rescheduled_by);
  sched.rescheduled_at = changedAt;
  sched.status = "RESCHEDULED";

  return { ok: true, source: "pilot", data: normalizePMSchedule(sched) };
}

export async function startPMSchedule(
  scheduleId: string
): Promise<ApiActionResult<{ schedule: PMSchedule; work_order: WorkOrder }>> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<{
      schedule: PMSchedule;
      work_order: WorkOrder;
    }>(`/pm-schedules/${encodeURIComponent(scheduleId)}/start`, {
      method: "POST",
      idempotencyKey: generateIdempotencyKey("pm-start"),
      body: JSON.stringify({}),
    });
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: {
          schedule: normalizePMSchedule(envelope.data.schedule),
          work_order: normalizeWorkOrder(envelope.data.work_order),
        },
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error: cleanErrorMessage(envelope.error?.message) ?? "Gagal memulai eksekusi PM.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const sched = pilotStore.pmSchedules.find((s) => s.id === scheduleId);
  if (!sched) {
    return {
      ok: false,
      source: "pilot",
      status: 404,
      error: "Jadwal PM tidak ditemukan.",
    };
  }
  if (sched.status === "IN_PROGRESS" || sched.status === "COMPLETED") {
    return {
      ok: false,
      source: "pilot",
      status: 409,
      error: `Jadwal PM sudah berstatus ${sched.status}.`,
    };
  }

  const plan = pilotStore.pmPlans.find((p) => p.id === sched.pm_plan_id);
  const asset = findAssetMeta(sched.asset_id);
  const nowIso = new Date().toISOString();
  const seq = String(200 + pilotStore.workOrders.length).padStart(4, "0");

  const wo: WorkOrder = {
    id: generateId("wo"),
    wo_number: `WO-PM-2026-${seq}`,
    wo_type: "PREVENTIVE",
    asset_id: sched.asset_id,
    asset_code: asset?.asset_code ?? sched.asset_code,
    asset_name: asset?.name ?? sched.asset_name,
    area_name: asset?.area_name ?? sched.area_name,
    division_id: asset?.division_id ?? "div-maintenance",
    division_code: asset?.division_code ?? "MAINTENANCE",
    pm_schedule_id: sched.id,
    status: "IN_PROGRESS",
    work_result: null,
    priority: "MEDIUM",
    is_safety_hazard: false,
    assigned_to: "user-tech-01",
    assigned_to_name: "Budi Santoso",
    assigned_by: "user-spv-01",
    predicted_completion_at: new Date(
      Date.now() + 3 * 60 * 60 * 1000
    ).toISOString(),
    diagnosis: plan?.title ?? "Pelaksanaan Preventive Maintenance Terjadwal",
    action_taken: plan?.work_instruction ?? "",
    checklist_results: (plan?.checklist_template ?? []).map((item) => ({
      item,
      checked: false,
    })),
    occurred_at: nowIso,
    work_started_at: nowIso,
    waiting_minutes: 0,
    active_repair_minutes: 0,
    downtime_type: "PLANNED",
    labor_cost: 0,
    contractor_cost: 0,
    other_cost: 0,
    operational_date: nowIso.slice(0, 10),
    origin_shift: "SHIFT_1",
    verification_status: "NOT_SUBMITTED",
    version: 1,
    created_by: "user-spv-01",
    created_at: nowIso,
    updated_at: nowIso,
    eta_history: [],
    shift_logs: [],
    material_transactions: [],
  };

  sched.status = "IN_PROGRESS";
  sched.work_order_id = wo.id;
  sched.wo_number = wo.wo_number;
  pilotStore.workOrders = [wo, ...pilotStore.workOrders];

  return {
    ok: true,
    source: "pilot",
    data: { schedule: normalizePMSchedule(sched), work_order: wo },
  };
}

// ============================================================================
// Field Inspections (URS 4.6–4.7)
// ============================================================================
export async function submitInspectionReadings(
  workOrderId: string,
  input: SubmitInspectionReadingsInput
): Promise<ApiActionResult<InspectionSubmitResult>> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } =
      await apiFetchWithStatus<InspectionSubmitResult>(
        `/inspections/${encodeURIComponent(workOrderId)}/readings`,
        {
          method: "POST",
          idempotencyKey: generateIdempotencyKey("insp-readings"),
          body: JSON.stringify(input),
        }
      );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      const normalizedReadings = (envelope.data.readings ?? []).map((r) => {
        const cls = normalizeClassification(
          r.status_label ?? r.classification ?? r.status
        );
        return { ...r, status_label: cls, classification: cls };
      });
      return {
        ok: true,
        source: "live",
        data: {
          ...envelope.data,
          overall_status_label: normalizeClassification(
            envelope.data.overall_status_label ?? envelope.data.overall_status
          ),
          readings: normalizedReadings,
        },
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error: cleanErrorMessage(envelope.error?.message) ?? "Gagal menyimpan hasil inspeksi.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const wo = pilotStore.workOrders.find((w) => w.id === workOrderId);
  if (!wo) {
    return { ok: false, source: "pilot", status: 404, error: "WO tidak ditemukan." };
  }

  const requestedTemplateId = input.template_id?.trim();
  if (wo.inspection_template_id && requestedTemplateId && requestedTemplateId !== wo.inspection_template_id) {
    return { ok: false, source: "pilot", status: 400, error: "Template tidak sesuai dengan Work Order." };
  }
  const templateId = wo.inspection_template_id ?? requestedTemplateId;
  const tpl = pilotStore.inspectionTemplates.find((t) => t.id === templateId);
  if (!tpl || input.readings.length === 0) {
    return { ok: false, source: "pilot", status: 400, error: "Pilih template dan isi hasil pengukuran." };
  }
  const specs = new Map(tpl.parameters.map((p) => [p.param_name.trim().toLowerCase(), p]));

  const nowIso = new Date().toISOString();
  let normal = 0;
  let warning = 0;
  let critical = 0;

  const evaluated: InspectionReading[] = [];
  for (const r of input.readings) {
    const paramName = r.param_name.trim();
    const spec = specs.get(paramName.toLowerCase());
    if (!spec) {
      return { ok: false, source: "pilot", status: 400, error: `Parameter ${paramName} tidak terdaftar di template.` };
    }
    const unit = spec.unit.trim();
    if (r.unit?.trim() && r.unit.trim() !== unit) {
      return { ok: false, source: "pilot", status: 400, error: `Satuan ${paramName} tidak sesuai dengan template.` };
    }
    if (!Number.isFinite(r.value)) {
      return { ok: false, source: "pilot", status: 400, error: `Nilai ${paramName} wajib berupa angka valid.` };
    }
    const cls = classifyInspectionValue(r.value, spec);
    if (cls === "KRITIS") critical += 1;
    else if (cls === "PERINGATAN") warning += 1;
    else normal += 1;

    evaluated.push({
      id: generateId("rd"),
      param_name: paramName,
      unit,
      value: r.value,
      status:
        cls === "KRITIS"
          ? "CRITICAL"
          : cls === "PERINGATAN"
            ? "WARNING"
            : "NORMAL",
      status_label: cls,
      classification: cls,
      requires_follow_up: cls !== "NORMAL",
      notes: r.notes?.trim() || undefined,
      recorded_at: nowIso,
    });
  }

  const overallLabel =
    critical > 0 ? "KRITIS" : warning > 0 ? "PERINGATAN" : "NORMAL";
  const overallStatus =
    critical > 0 ? "CRITICAL" : warning > 0 ? "WARNING" : "NORMAL";

  wo.inspection_template_id = tpl.id;
  wo.inspection_readings = evaluated;
  if (wo.status === "OPEN") wo.status = "IN_PROGRESS";
  wo.version += 1;
  wo.updated_at = nowIso;

  return {
    ok: true,
    source: "pilot",
    data: {
      work_order_id: workOrderId,
      template_id: tpl.id,
      overall_status: overallStatus,
      overall_status_label: overallLabel,
      counts: { normal, warning, critical },
      has_critical_findings: critical > 0,
      readings: evaluated,
    },
  };
}

// ============================================================================
// WO Spare Part Request & Reconcile (URS 4.8–4.9)
// ============================================================================
export async function requestWorkOrderMaterial(
  workOrderId: string,
  input: RequestMaterialInput
): Promise<
  ApiActionResult<{
    transaction: WOMaterialTransaction;
    work_order: WorkOrder;
    stock_sufficient: boolean;
    available_stock: number;
  }>
> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<{
      transaction: WOMaterialTransaction;
      work_order: WorkOrder;
      stock_sufficient: boolean;
      available_stock: number;
    }>(`/work-orders/${encodeURIComponent(workOrderId)}/materials/request`, {
      method: "POST",
      idempotencyKey: generateIdempotencyKey("mat-req"),
      body: JSON.stringify(input),
    });
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: {
          ...envelope.data,
          work_order: normalizeWorkOrder(envelope.data.work_order),
        },
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error:
          cleanErrorMessage(envelope.error?.message) ?? "Gagal mengajukan permintaan spare part.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const wo = pilotStore.workOrders.find((w) => w.id === workOrderId);
  const sp = pilotStore.spareParts.find((p) => p.id === input.spare_part_id);
  if (!wo || !sp) {
    return {
      ok: false,
      source: "pilot",
      status: 404,
      error: "Work Order atau Spare Part tidak ditemukan.",
    };
  }
  if (input.quantity <= 0) {
    return {
      ok: false,
      source: "pilot",
      status: 400,
      error: "Jumlah permintaan spare part harus lebih dari 0.",
    };
  }

  const nowIso = new Date().toISOString();
  const stockSufficient = sp.available_stock >= input.quantity;
  const shouldWait = input.mark_waiting_part || !stockSufficient;

  const tx: WOMaterialTransaction = {
    id: generateId("mtx"),
    work_order_id: wo.id,
    wo_number: wo.wo_number,
    asset_id: wo.asset_id,
    spare_part_id: sp.id,
    part_code: sp.part_code,
    part_description: sp.description,
    unit: sp.unit,
    external_tx_no:
      input.external_tx_no?.trim() ||
      `REQ-PILOT-${Math.floor(1000 + Math.random() * 9000)}`,
    tx_type: "REQUEST",
    quantity: input.quantity,
    unit_cost_snapshot: sp.unit_cost,
    warehouse_ref: input.warehouse_ref?.trim() || sp.warehouse_loc || "GDG-ENG-PGD",
    reconciled: false,
    transacted_by: "user-tech-01",
    transacted_by_name: "Budi Santoso",
    transacted_at: nowIso,
  };

  if (shouldWait && !["CLOSED", "CANCELLED"].includes(wo.status)) {
    wo.status = "WAITING_PART";
    wo.version += 1;
    wo.updated_at = nowIso;
  }

  wo.material_transactions = [tx, ...(wo.material_transactions ?? [])];
  pilotStore.materialTransactions = [tx, ...pilotStore.materialTransactions];

  return {
    ok: true,
    source: "pilot",
    data: {
      transaction: tx,
      work_order: normalizeWorkOrder(wo),
      stock_sufficient: stockSufficient,
      available_stock: sp.available_stock,
    },
  };
}

export async function reconcileWorkOrderMaterial(
  workOrderId: string,
  input: ReconcileMaterialInput
): Promise<
  ApiActionResult<{
    transaction: WOMaterialTransaction;
    work_order: WorkOrder;
    total_material_cost: number;
  }>
> {
  try {
    if (activeSourceMode === "pilot") throw new Error("pilot mode");
    const { status, envelope } = await apiFetchWithStatus<{
      transaction: WOMaterialTransaction;
      work_order: WorkOrder;
      total_material_cost: number;
    }>(`/work-orders/${encodeURIComponent(workOrderId)}/materials/reconcile`, {
      method: "POST",
      idempotencyKey: generateIdempotencyKey("mat-rec"),
      body: JSON.stringify(input),
    });
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      activeSourceMode = "live";
      return {
        ok: true,
        source: "live",
        data: {
          ...envelope.data,
          work_order: normalizeWorkOrder(envelope.data.work_order),
        },
      };
    }
    if (!isOfflineOrUnimplemented(status, envelope.error?.code)) {
      return {
        ok: false,
        source: "live",
        status,
        errorCode: envelope.error?.code,
        error:
          cleanErrorMessage(envelope.error?.message) ?? "Gagal merekonsiliasi transaksi spare part.",
      };
    }
  } catch {
    // fallback below
  }

  if (blockPilotFallback()) {
    return { ok: false, source: "live", status: 503, error: "Layanan tidak tersedia. Penyimpanan belum dapat dipastikan; periksa data sebelum mencoba lagi." };
  }

  const wo = pilotStore.workOrders.find((w) => w.id === workOrderId);
  const sp = pilotStore.spareParts.find((p) => p.id === input.spare_part_id);
  if (!wo || !sp) {
    return {
      ok: false,
      source: "pilot",
      status: 404,
      error: "Work Order atau Spare Part tidak ditemukan.",
    };
  }

  const extKey = input.external_tx_no.trim().toUpperCase();
  if (!extKey) {
    return {
      ok: false,
      source: "pilot",
      status: 400,
      error: "Nomor transaksi gudang (external_tx_no) wajib diisi.",
    };
  }
  if (pilotStore.seenExternalTxNos.has(extKey)) {
    return {
      ok: false,
      source: "pilot",
      status: 409,
      errorCode: "DUPLICATE_EXTERNAL_TX",
      error: `Nomor transaksi ${extKey} sudah pernah direkonsiliasi. Duplikasi biaya diblokir.`,
    };
  }

  const nowIso = new Date().toISOString();
  const unitCost = input.unit_cost_snapshot ?? sp.unit_cost;
  const tx: WOMaterialTransaction = {
    id: generateId("mtx"),
    work_order_id: wo.id,
    wo_number: wo.wo_number,
    asset_id: wo.asset_id,
    spare_part_id: sp.id,
    part_code: sp.part_code,
    part_description: sp.description,
    unit: sp.unit,
    external_tx_no: extKey,
    tx_type: input.tx_type,
    quantity: input.quantity,
    unit_cost_snapshot: unitCost,
    warehouse_ref: input.warehouse_ref?.trim() || sp.warehouse_loc || "GDG-ENG-PGD",
    reconciled: true,
    transacted_by: "user-sp-01",
    transacted_by_name: "Rizky Mahendra",
    transacted_at: nowIso,
  };

  pilotStore.seenExternalTxNos.add(extKey);

  // Update stock in pilot store
  if (input.tx_type === "ISSUE") {
    sp.available_stock = Math.max(0, sp.available_stock - input.quantity);
    if (input.resume_work_order && wo.status === "WAITING_PART") {
      wo.status = "IN_PROGRESS";
      wo.version += 1;
    }
  } else if (input.tx_type === "RETURN") {
    sp.available_stock += input.quantity;
  }

  wo.material_transactions = [tx, ...(wo.material_transactions ?? [])];
  pilotStore.materialTransactions = [tx, ...pilotStore.materialTransactions];

  const totalCost = wo.material_transactions.reduce((acc, item) => {
    if (item.tx_type === "ISSUE") return acc + item.quantity * item.unit_cost_snapshot;
    if (item.tx_type === "RETURN") return acc - item.quantity * item.unit_cost_snapshot;
    return acc;
  }, 0);
  wo.total_material_cost = Math.max(0, totalCost);
  wo.updated_at = nowIso;

  return {
    ok: true,
    source: "pilot",
    data: {
      transaction: tx,
      work_order: normalizeWorkOrder(wo),
      total_material_cost: wo.total_material_cost,
    },
  };
}
