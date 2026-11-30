"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { formatWIB } from "@/lib/api-client";
import { BreakdownTab } from "./BreakdownTab";
import { InspectionAndPartsTab } from "./InspectionAndPartsTab";
import {
  closeWorkOrder,
  createBreakdownReport,
  createShiftLog,
  createWorkOrder,
  fetchMaintenanceBootstrap,
  fetchWorkOrderDetail,
  reconcileWorkOrderMaterial,
  requestWorkOrderMaterial,
  reschedulePMSchedule,
  resetPilotStore,
  startPMSchedule,
  submitInspectionReadings,
  submitWorkOrder,
  updateWorkOrderEta,
  updateWorkOrderExecution,
  verifyWorkOrder,
  type DataSourceMode,
} from "./maintenance-api";
import {
  isValidUuid,
  type AssetReference,
  type BreakdownReport,
  type CloseWorkOrderInput,
  type CreateBreakdownInput,
  type CreateShiftLogInput,
  type CreateWorkOrderInput,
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
  type WOMaterialTransaction,
  type WorkOrder,
} from "./maintenance-types";
import { PILOT_ASSETS } from "./pilot-seed";
import { PreventiveMaintenanceTab } from "./PreventiveMaintenanceTab";
import { WorkOrderDetailDrawer } from "./WorkOrderDetailDrawer";
import { WorkOrdersTab } from "./WorkOrdersTab";

type ActiveTab = "work-orders" | "breakdowns" | "pm" | "inspections-parts";

interface BannerMessage {
  tone: "success" | "error" | "info";
  text: string;
}

export function MaintenanceWorkspace() {
  const [activeTab, setActiveTab] = useState<ActiveTab>("work-orders");
  const [sourceMode, setSourceMode] = useState<DataSourceMode>("pilot");
  const [syncedAt, setSyncedAt] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [banner, setBanner] = useState<BannerMessage | null>(null);

  const [workOrders, setWorkOrders] = useState<WorkOrder[]>([]);
  const [breakdowns, setBreakdowns] = useState<BreakdownReport[]>([]);
  const [pmPlans, setPmPlans] = useState<PMPlan[]>([]);
  const [pmSchedules, setPmSchedules] = useState<PMSchedule[]>([]);
  const [inspectionTemplates, setInspectionTemplates] = useState<
    InspectionTemplate[]
  >([]);
  const [spareParts, setSpareParts] = useState<SparePartItem[]>([]);
  const [materialTransactions, setMaterialTransactions] = useState<
    WOMaterialTransaction[]
  >([]);

  const [selectedWoId, setSelectedWoId] = useState<string | null>(null);
  const [partsFocusWoId, setPartsFocusWoId] = useState<string | null>(null);

  const selectedWorkOrder = selectedWoId
    ? (workOrders.find((w) => w.id === selectedWoId) ?? null)
    : null;

  // Derive selectable assets from loaded live records (falling back to PILOT_ASSETS)
  const availableAssets = useMemo<AssetReference[]>(() => {
    if (sourceMode === "pilot") return PILOT_ASSETS;
    const byId = new Map<string, AssetReference>();
    const addAsset = (candidate: {
      asset_id?: string | null;
      asset_code?: string;
      asset_name?: string;
      division_id?: string;
      division_code?: AssetReference["division_code"];
      area_name?: string;
    }) => {
      const id = candidate.asset_id?.trim();
      if (!id) return;
      const existing = byId.get(id);
      if (existing) {
        if (!existing.division_id && candidate.division_id) {
          existing.division_id = candidate.division_id;
        }
        if (existing.asset_code === id && candidate.asset_code) {
          existing.asset_code = candidate.asset_code;
        }
        if (existing.name === "Aset Engineering" && candidate.asset_name) {
          existing.name = candidate.asset_name;
        }
        return;
      }
      byId.set(id, {
        id,
        asset_code: candidate.asset_code ?? id,
        name: candidate.asset_name ?? "Aset Engineering",
        asset_type: "PRODUCTION_MACHINE",
        division_id: candidate.division_id ?? "",
        division_code: candidate.division_code ?? "MAINTENANCE",
        area_name: candidate.area_name ?? "Site Pulogadung",
      });
    };

    for (const wo of workOrders) addAsset(wo);
    for (const bd of breakdowns) addAsset(bd);
    for (const ps of pmSchedules) addAsset(ps);
    for (const pp of pmPlans) addAsset(pp);
    for (const tpl of inspectionTemplates) addAsset(tpl);

    const derived = Array.from(byId.values());
    return derived.length > 0 ? derived : PILOT_ASSETS;
  }, [
    sourceMode,
    workOrders,
    breakdowns,
    pmSchedules,
    pmPlans,
    inspectionTemplates,
  ]);

  const loadBootstrap = useCallback(async (showNotice = false) => {
    setLoading(true);
    const data = await fetchMaintenanceBootstrap();
    setSourceMode(data.source);
    setWorkOrders(data.workOrders);
    setBreakdowns(data.breakdowns);
    setPmPlans(data.pmPlans);
    setPmSchedules(data.pmSchedules);
    setInspectionTemplates(data.inspectionTemplates);
    setSpareParts(data.spareParts);
    setMaterialTransactions(data.materialTransactions);
    setSyncedAt(data.syncedAtWib);
    setLoading(false);
    if (showNotice) {
      setBanner({
        tone: "info",
        text:
          data.source === "live"
            ? "Data Modul 3 disinkronkan langsung dari backend API."
            : "Backend offline — menampilkan data simulasi pilot lokal yang interaktif.",
      });
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      const data = await fetchMaintenanceBootstrap();
      if (cancelled) return;
      setSourceMode(data.source);
      setWorkOrders(data.workOrders);
      setBreakdowns(data.breakdowns);
      setPmPlans(data.pmPlans);
      setPmSchedules(data.pmSchedules);
      setInspectionTemplates(data.inspectionTemplates);
      setSpareParts(data.spareParts);
      setMaterialTransactions(data.materialTransactions);
      setSyncedAt(data.syncedAtWib);
      setLoading(false);
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const upsertWorkOrder = useCallback((updated: WorkOrder) => {
    setWorkOrders((prev) => {
      const idx = prev.findIndex((w) => w.id === updated.id);
      if (idx === -1) return [updated, ...prev];
      const next = [...prev];
      next[idx] = {
        ...prev[idx],
        ...updated,
        eta_history:
          updated.eta_history && updated.eta_history.length > 0
            ? updated.eta_history
            : prev[idx].eta_history,
        shift_logs:
          updated.shift_logs && updated.shift_logs.length > 0
            ? updated.shift_logs
            : prev[idx].shift_logs,
        material_transactions:
          updated.material_transactions &&
          updated.material_transactions.length > 0
            ? updated.material_transactions
            : prev[idx].material_transactions,
      };
      return next;
    });
  }, []);

  const handleOpenWorkOrder = useCallback(
    async (wo: WorkOrder) => {
      setSelectedWoId(wo.id);
      if (sourceMode === "live") {
        const res = await fetchWorkOrderDetail(wo.id);
        if (res.ok && res.data) {
          upsertWorkOrder(res.data);
        }
      }
    },
    [sourceMode, upsertWorkOrder]
  );

  const handleOpenLinkedWOById = useCallback(
    (woId: string) => {
      setActiveTab("work-orders");
      const found = workOrders.find((w) => w.id === woId);
      if (found) {
        void handleOpenWorkOrder(found);
      } else {
        setSelectedWoId(woId);
      }
    },
    [workOrders, handleOpenWorkOrder]
  );

  const handleCreateWO = async (
    input: CreateWorkOrderInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await createWorkOrder(input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal membuat Work Order baru.",
      });
      return false;
    }
    setSourceMode(res.source);
    upsertWorkOrder(res.data);
    setSelectedWoId(res.data.id);
    setBanner({
      tone: "success",
      text: `Work Order ${res.data.wo_number} berhasil diterbitkan.`,
    });
    return true;
  };

  const handleUpdateEta = async (
    woId: string,
    input: UpdateEtaInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await updateWorkOrderEta(woId, input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal memperbarui ETA Work Order.",
      });
      return false;
    }
    setSourceMode(res.source);
    const { work_order, eta_entry, eta_history } = res.data;
    setWorkOrders((prev) =>
      prev.map((w) => {
        if (w.id !== work_order.id) return w;
        const existingHistory = Array.isArray(w.eta_history)
          ? w.eta_history
          : [];
        const mergedHistory = Array.isArray(eta_history)
          ? eta_history
          : eta_entry
            ? [
                eta_entry,
                ...existingHistory.filter((item) => item.id !== eta_entry.id),
              ]
            : existingHistory;
        return {
          ...w,
          ...work_order,
          eta_history: mergedHistory,
          shift_logs:
            work_order.shift_logs && work_order.shift_logs.length > 0
              ? work_order.shift_logs
              : w.shift_logs,
          material_transactions:
            work_order.material_transactions &&
            work_order.material_transactions.length > 0
              ? work_order.material_transactions
              : w.material_transactions,
        };
      })
    );
    setBanner({
      tone: "success",
      text: `ETA ${work_order.wo_number} diperbarui & tercatat di riwayat audit.`,
    });
    return true;
  };

  const handleUpdateExecution = async (
    woId: string,
    input: UpdateExecutionInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await updateWorkOrderExecution(woId, input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal menyimpan eksekusi Work Order.",
      });
      return false;
    }
    setSourceMode(res.source);
    upsertWorkOrder(res.data);
    setBanner({
      tone: "success",
      text: `Catatan eksekusi ${res.data.wo_number} tersimpan (v${res.data.version}).`,
    });
    return true;
  };

  const handleAddShiftLog = async (
    woId: string,
    input: CreateShiftLogInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await createShiftLog(woId, input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal mencatat serah-terima shift.",
      });
      return false;
    }
    setSourceMode(res.source);
    const createdLog = res.data;
    setWorkOrders((prev) =>
      prev.map((w) =>
        w.id === woId
          ? { ...w, shift_logs: [createdLog, ...(w.shift_logs ?? [])] }
          : w
      )
    );
    setBanner({
      tone: "success",
      text: `Log serah-terima ${createdLog.shift_code} berhasil dicatat (ALCOA pelaksana vs penginput).`,
    });
    return true;
  };

  const handleSubmitWO = async (
    woId: string,
    input: SubmitWorkOrderInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await submitWorkOrder(woId, input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal mengajukan verifikasi Work Order.",
      });
      return false;
    }
    setSourceMode(res.source);
    upsertWorkOrder(res.data);
    setBanner({
      tone: "success",
      text: `${res.data.wo_number} diajukan ke status PENDING_VERIFICATION.`,
    });
    return true;
  };

  const handleVerifyWO = async (
    woId: string,
    input: VerifyWorkOrderInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await verifyWorkOrder(woId, input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Verifikasi Work Order gagal.",
      });
      return false;
    }
    setSourceMode(res.source);
    upsertWorkOrder(res.data);
    setBanner({
      tone: "success",
      text:
        input.decision === "APPROVE"
          ? `${res.data.wo_number} disetujui Supervisor dan siap ditutup atomik.`
          : `${res.data.wo_number} dikembalikan ke status REWORK dengan catatan perbaikan.`,
    });
    return true;
  };

  const handleCloseWO = async (
    woId: string,
    input: CloseWorkOrderInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await closeWorkOrder(woId, input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Penutupan Work Order ditolak.",
      });
      return false;
    }
    setSourceMode(res.source);
    const closedWo = res.data;
    upsertWorkOrder(closedWo);
    if (closedWo.pm_schedule_id) {
      setPmSchedules((prev) =>
        prev.map((s) =>
          s.id === closedWo.pm_schedule_id ? { ...s, status: "COMPLETED" } : s
        )
      );
    }
    if (closedWo.breakdown_report_id) {
      setBreakdowns((prev) =>
        prev.map((b) =>
          b.id === closedWo.breakdown_report_id
            ? { ...b, status: "RESOLVED" }
            : b
        )
      );
    }
    setBanner({
      tone: "success",
      text: `${closedWo.wo_number} berhasil ditutup (CLOSED). Kartu Mesin & jadwal terkait diperbarui.`,
    });
    return true;
  };

  const handleCreateBreakdown = async (
    input: CreateBreakdownInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await createBreakdownReport(input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal melaporkan breakdown.",
      });
      return false;
    }
    setSourceMode(res.source);
    setBreakdowns((prev) => [res.data!, ...prev]);
    setBanner({
      tone: "success",
      text: res.data.is_safety_hazard
        ? `Breakdown ${res.data.report_no} tercatat dengan ESKALASI K3 AKTIF!`
        : `Laporan breakdown ${res.data.report_no} berhasil disimpan.`,
    });
    return true;
  };

  const handleCreateWOFromBreakdown = async (bd: BreakdownReport) => {
    const asset = availableAssets.find((a) => a.id === bd.asset_id);
    setBusy(true);
    const res = await createWorkOrder({
      wo_type: "BREAKDOWN",
      asset_id: bd.asset_id,
      division_id: isValidUuid(asset?.division_id)
        ? asset?.division_id
        : undefined,
      priority: bd.priority,
      breakdown_report_id: bd.id,
      downtime_type: "UNPLANNED",
      occurred_at: bd.occurred_at,
    });
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal membuat WO dari laporan breakdown.",
      });
      return;
    }
    setSourceMode(res.source);
    const wo = res.data;
    upsertWorkOrder(wo);
    setBreakdowns((prev) =>
      prev.map((item) =>
        item.id === bd.id
          ? {
              ...item,
              status: "IN_PROGRESS",
              linked_wo_id: wo.id,
              linked_wo_number: wo.wo_number,
            }
          : item
      )
    );
    setBanner({
      tone: "success",
      text: `Work Order ${wo.wo_number} berhasil dibuat dari laporan ${bd.report_no}.`,
    });
  };

  const handleReschedulePM = async (
    scheduleId: string,
    input: ReschedulePMInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await reschedulePMSchedule(scheduleId, input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal menjadwal ulang PM.",
      });
      return false;
    }
    setSourceMode(res.source);
    setPmSchedules((prev) =>
      prev.map((s) => (s.id === scheduleId ? { ...s, ...res.data } : s))
    );
    setBanner({
      tone: "success",
      text: `Jadwal PM ${res.data.asset_code ?? ""} di-reschedule ke ${res.data.planned_date}.`,
    });
    return true;
  };

  const handleStartPM = async (scheduleId: string) => {
    setBusy(true);
    const res = await startPMSchedule(scheduleId);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal memulai pelaksanaan PM.",
      });
      return;
    }
    setSourceMode(res.source);
    const { schedule, work_order } = res.data;
    setPmSchedules((prev) =>
      prev.map((s) => (s.id === scheduleId ? { ...s, ...schedule } : s))
    );
    upsertWorkOrder(work_order);
    setBanner({
      tone: "success",
      text: `PM dimulai! Work Order ${work_order.wo_number} berhasil dibuat dan terhubung.`,
    });
  };

  const handleSubmitInspection = async (
    woId: string,
    input: SubmitInspectionReadingsInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await submitInspectionReadings(woId, input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal menyimpan hasil pembacaan inspeksi.",
      });
      return false;
    }
    setSourceMode(res.source);
    const result = res.data;
    setWorkOrders((prev) =>
      prev.map((w) =>
        w.id === woId
          ? {
              ...w,
              inspection_readings: result.readings,
              status: w.status === "OPEN" ? "IN_PROGRESS" : w.status,
            }
          : w
      )
    );
    setBanner({
      tone: result.has_critical_findings ? "error" : "success",
      text: `Inspeksi tersimpan — Klasifikasi keseluruhan: ${result.overall_status_label} (Normal: ${result.counts.normal}, Peringatan: ${result.counts.warning}, Kritis: ${result.counts.critical}).`,
    });
    return true;
  };

  const handleRequestMaterial = async (
    woId: string,
    input: RequestMaterialInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await requestWorkOrderMaterial(woId, input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal mengajukan permintaan spare part.",
      });
      return false;
    }
    setSourceMode(res.source);
    const { transaction, work_order, stock_sufficient } = res.data;
    upsertWorkOrder(work_order);
    setMaterialTransactions((prev) => [transaction, ...prev]);
    setBanner({
      tone: "success",
      text: `Permintaan ${transaction.part_code ?? "part"} (${transaction.quantity}) tercatat. Status WO: ${work_order.status}${!stock_sufficient ? " (stok gudang kurang)" : ""}.`,
    });
    return true;
  };

  const handleReconcileMaterial = async (
    woId: string,
    input: ReconcileMaterialInput
  ): Promise<boolean> => {
    setBusy(true);
    const res = await reconcileWorkOrderMaterial(woId, input);
    setBusy(false);
    if (!res.ok || !res.data) {
      setBanner({
        tone: "error",
        text: res.error ?? "Gagal merekonsiliasi transaksi spare part.",
      });
      return false;
    }
    setSourceMode(res.source);
    const { transaction, work_order } = res.data;
    upsertWorkOrder(work_order);
    setMaterialTransactions((prev) => [transaction, ...prev]);
    // Refresh stock display cleanly in local state
    setSpareParts((prev) =>
      prev.map((sp) => {
        if (sp.id !== input.spare_part_id) return sp;
        const delta =
          input.tx_type === "ISSUE" ? -input.quantity : input.quantity;
        return {
          ...sp,
          available_stock: Math.max(0, sp.available_stock + delta),
        };
      })
    );
    setBanner({
      tone: "success",
      text: `Transaksi ${input.tx_type} #${input.external_tx_no} terrekonsiliasi pada ${work_order.wo_number}.`,
    });
    return true;
  };

  const activeK3Count = breakdowns.filter((b) => b.is_safety_hazard).length;
  const pendingPmCount = pmSchedules.filter(
    (s) => s.status === "SCHEDULED" || s.status === "RESCHEDULED"
  ).length;
  const waitingPartCount = workOrders.filter(
    (w) => w.status === "WAITING_PART"
  ).length;

  return (
    <div className="space-y-5">
      {/* Top Operational Header */}
      <header className="bg-white border border-[var(--line-subtle)] rounded-xl p-5 shadow-xs">
        <div className="flex flex-col lg:flex-row lg:items-start justify-between gap-4">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[11px] font-bold px-2.5 py-0.5 rounded-full bg-[#081c12] text-[#b7e84d]">
                Track 4 · Modul 3 · URS 4.1–4.12
              </span>
              {sourceMode === "live" ? (
                <span className="inline-flex items-center gap-1.5 text-[11px] font-semibold px-2.5 py-0.5 rounded-full bg-emerald-50 text-emerald-800 border border-emerald-200">
                  <span className="w-2 h-2 rounded-full bg-emerald-500" />
                  Terhubung Backend API
                </span>
              ) : (
                <span className="inline-flex items-center gap-1.5 text-[11px] font-semibold px-2.5 py-0.5 rounded-full bg-amber-50 text-amber-900 border border-amber-300">
                  <span className="w-2 h-2 rounded-full bg-amber-500" />
                  Mode Pilot Lokal · Backend Offline
                </span>
              )}
              {syncedAt && (
                <span className="text-[11px] text-[var(--muted-soft)] font-mono-tabular">
                  Sinkron: {formatWIB(syncedAt)}
                </span>
              )}
            </div>
            <h2 className="text-xl font-bold text-[var(--ink)] mt-2">
              Operasional Pemeliharaan — Breakdown, PM, Inspeksi &amp; Spare Part
            </h2>
            <p className="text-xs text-[var(--muted)] mt-1 max-w-3xl">
              Workbench operasional PT Bintang Toedjoe Site Pulogadung untuk
              siklus Work Order, eskalasi K3, jadwal Preventive Maintenance,
              klasifikasi inspeksi otomatis, serta rekonsiliasi spare part
              berkepatuhan GxP / ALCOA.
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2 shrink-0">
            <button
              type="button"
              disabled={loading || busy}
              onClick={() => void loadBootstrap(true)}
              className="px-3 py-1.5 rounded-lg text-xs font-semibold border border-slate-300 bg-white hover:bg-slate-50 text-slate-700 transition-colors disabled:opacity-50"
            >
              ↻ Muat Ulang
            </button>
            {sourceMode === "pilot" && (
              <button
                type="button"
                disabled={loading || busy}
                onClick={() => {
                  resetPilotStore();
                  setSelectedWoId(null);
                  void loadBootstrap(false);
                  setBanner({
                    tone: "info",
                    text: "Data simulasi pilot lokal dikembalikan ke kondisi awal.",
                  });
                }}
                className="px-3 py-1.5 rounded-lg text-xs font-semibold border border-amber-300 bg-amber-50 hover:bg-amber-100 text-amber-900 transition-colors"
              >
                Reset Data Pilot
              </button>
            )}
          </div>
        </div>

        {/* 4 Main Navigation Tabs */}
        <div
          className="mt-4 pt-3 border-t border-[var(--line-subtle)] flex flex-wrap gap-2"
          role="tablist"
          aria-label="Tab Operasional Modul 3"
        >
          {(
            [
              {
                id: "work-orders",
                label: "1. Work Orders & State Machine",
                badge: String(workOrders.length),
                badgeTone: "bg-slate-100 text-slate-700",
              },
              {
                id: "breakdowns",
                label: "2. Breakdown & Eskalasi K3",
                badge:
                  activeK3Count > 0
                    ? `${breakdowns.length} · ${activeK3Count} K3`
                    : String(breakdowns.length),
                badgeTone:
                  activeK3Count > 0
                    ? "bg-red-100 text-red-800"
                    : "bg-slate-100 text-slate-700",
              },
              {
                id: "pm",
                label: "3. Preventive Maintenance",
                badge: `${pendingPmCount} terjadwal`,
                badgeTone: "bg-sky-100 text-sky-800",
              },
              {
                id: "inspections-parts",
                label: "4. Inspeksi Lapangan & Spare Part WO",
                badge:
                  waitingPartCount > 0
                    ? `${waitingPartCount} Waiting Part`
                    : `${spareParts.length} part`,
                badgeTone:
                  waitingPartCount > 0
                    ? "bg-amber-100 text-amber-900"
                    : "bg-emerald-100 text-emerald-800",
              },
            ] as const
          ).map((tab) => {
            const isActive = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={isActive}
                onClick={() => setActiveTab(tab.id)}
                className={`inline-flex items-center gap-2 px-3.5 py-2 rounded-lg text-xs font-semibold transition-all border ${
                  isActive
                    ? "bg-[#153c26] text-white border-[#153c26] shadow-xs"
                    : "bg-white text-[var(--ink-secondary)] border-[var(--line-subtle)] hover:bg-slate-50"
                }`}
              >
                <span>{tab.label}</span>
                <span
                  className={`text-[10px] font-bold px-1.5 py-0.5 rounded-full ${
                    isActive
                      ? "bg-[#80bc00]/25 text-[#d9f99d]"
                      : tab.badgeTone
                  }`}
                >
                  {tab.badge}
                </span>
              </button>
            );
          })}
        </div>
      </header>

      {/* Live Action Notification Banner */}
      {banner && (
        <div
          role={banner.tone === "error" ? "alert" : "status"}
          className={`rounded-xl border px-4 py-3 flex items-center justify-between gap-3 text-xs font-medium ${
            banner.tone === "error"
              ? "bg-red-50 border-red-300 text-red-900"
              : banner.tone === "success"
                ? "bg-emerald-50 border-emerald-300 text-emerald-900"
                : "bg-sky-50 border-sky-200 text-sky-900"
          }`}
        >
          <span>{banner.text}</span>
          <button
            type="button"
            onClick={() => setBanner(null)}
            aria-label="Tutup notifikasi"
            className="font-bold opacity-70 hover:opacity-100 px-1.5"
          >
            ✕
          </button>
        </div>
      )}

      {/* Active Tab Content */}
      {loading ? (
        <div className="bg-white border border-[var(--line-subtle)] rounded-xl p-10 text-center text-xs text-slate-500">
          Memuat data operasional Modul 3...
        </div>
      ) : (
        <>
          {activeTab === "work-orders" && (
            <WorkOrdersTab
              workOrders={workOrders}
              assets={availableAssets}
              busy={busy}
              onSelectWO={(wo) => void handleOpenWorkOrder(wo)}
              onCreateWO={handleCreateWO}
            />
          )}

          {activeTab === "breakdowns" && (
            <BreakdownTab
              breakdowns={breakdowns}
              assets={availableAssets}
              busy={busy}
              onCreateBreakdown={handleCreateBreakdown}
              onCreateWOFromBreakdown={handleCreateWOFromBreakdown}
              onOpenLinkedWO={handleOpenLinkedWOById}
            />
          )}

          {activeTab === "pm" && (
            <PreventiveMaintenanceTab
              pmPlans={pmPlans}
              pmSchedules={pmSchedules}
              busy={busy}
              onReschedulePM={handleReschedulePM}
              onStartPM={handleStartPM}
              onOpenLinkedWO={handleOpenLinkedWOById}
            />
          )}

          {activeTab === "inspections-parts" && (
            <InspectionAndPartsTab
              key={partsFocusWoId ?? "default"}
              workOrders={workOrders}
              templates={inspectionTemplates}
              spareParts={spareParts}
              materialTransactions={materialTransactions}
              initialSelectedWoId={partsFocusWoId}
              busy={busy}
              onSubmitInspection={handleSubmitInspection}
              onRequestMaterial={handleRequestMaterial}
              onReconcileMaterial={handleReconcileMaterial}
            />
          )}
        </>
      )}

      {/* Interactive Work Order Detail Drawer */}
      <WorkOrderDetailDrawer
        workOrder={selectedWorkOrder}
        busy={busy}
        onClose={() => setSelectedWoId(null)}
        onUpdateEta={handleUpdateEta}
        onUpdateExecution={handleUpdateExecution}
        onAddShiftLog={handleAddShiftLog}
        onSubmitWO={handleSubmitWO}
        onVerifyWO={handleVerifyWO}
        onCloseWO={handleCloseWO}
        onNavigateToParts={(woId) => {
          setSelectedWoId(null);
          setPartsFocusWoId(woId);
          setActiveTab("inspections-parts");
        }}
      />
    </div>
  );
}
