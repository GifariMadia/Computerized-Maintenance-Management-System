"use client";

import { useMemo, useState, type FormEvent } from "react";
import { formatWIB } from "@/lib/api-client";
import type { WorkOrderStatus } from "@/lib/types";
import {
  isValidUuid,
  localWibInputToIso,
  toLocalDateTimeInputValue,
  type AssetReference,
  type CreateWorkOrderInput,
  type WorkOrder,
  type WorkOrderPriority,
  type WorkOrderType,
} from "./maintenance-types";
import { PILOT_PERSONNEL } from "./pilot-seed";
import {
  K3HazardBadge,
  PriorityBadge,
  VerificationBadge,
  WorkOrderStatusBadge,
  WorkOrderTypeBadge,
} from "./StatusBadges";

interface WorkOrdersTabProps {
  workOrders: WorkOrder[];
  assets: AssetReference[];
  usePilotPersonnel: boolean;
  busy: boolean;
  onSelectWO: (wo: WorkOrder) => void;
  onCreateWO: (input: CreateWorkOrderInput) => Promise<boolean>;
}

const KPI_STATUSES: Array<{
  status: WorkOrderStatus;
  label: string;
  accent: string;
}> = [
  { status: "OPEN", label: "Open", accent: "border-t-sky-500 text-sky-800" },
  {
    status: "IN_PROGRESS",
    label: "In Progress",
    accent: "border-t-emerald-600 text-emerald-800",
  },
  {
    status: "WAITING_PART",
    label: "Waiting Part",
    accent: "border-t-amber-500 text-amber-900",
  },
  {
    status: "PENDING_VERIFICATION",
    label: "Pending Verification",
    accent: "border-t-indigo-600 text-indigo-800",
  },
  {
    status: "REWORK",
    label: "Rework",
    accent: "border-t-rose-600 text-rose-800",
  },
  {
    status: "CLOSED",
    label: "Closed",
    accent: "border-t-slate-500 text-slate-700",
  },
];

export function WorkOrdersTab({
  workOrders,
  assets,
  usePilotPersonnel,
  busy,
  onSelectWO,
  onCreateWO,
}: WorkOrdersTabProps) {
  const [statusFilter, setStatusFilter] = useState<WorkOrderStatus | "">("");
  const [typeFilter, setTypeFilter] = useState<WorkOrderType | "">("");
  const [priorityFilter, setPriorityFilter] = useState<WorkOrderPriority | "">(
    ""
  );
  const [searchQuery, setSearchQuery] = useState("");
  const [createOpen, setCreateOpen] = useState(false);

  // Create WO modal state
  const [woType, setWoType] = useState<WorkOrderType>("CORRECTIVE");
  const [selectedAssetId, setSelectedAssetId] = useState<string>("");
  const effectiveAssetId = assets.some((a) => a.id === selectedAssetId)
    ? selectedAssetId
    : (assets[0]?.id ?? "");
  const [priority, setPriority] = useState<WorkOrderPriority>("MEDIUM");
  const [assignedTo, setAssignedTo] = useState(PILOT_PERSONNEL[0].id);
  const [originShift, setOriginShift] = useState("SHIFT_1");
  const [etaInput, setEtaInput] = useState(() =>
    toLocalDateTimeInputValue(
      new Date(Date.now() + 4 * 60 * 60 * 1000).toISOString()
    )
  );
  const [manualLogRef, setManualLogRef] = useState("");

  const kpiCounts = useMemo(() => {
    const counts: Record<string, number> = {};
    for (const st of KPI_STATUSES) counts[st.status] = 0;
    for (const wo of workOrders) {
      counts[wo.status] = (counts[wo.status] ?? 0) + 1;
    }
    return counts;
  }, [workOrders]);

  const filteredWorkOrders = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return workOrders.filter((wo) => {
      if (statusFilter && wo.status !== statusFilter) return false;
      if (typeFilter && wo.wo_type !== typeFilter) return false;
      if (priorityFilter && wo.priority !== priorityFilter) return false;
      if (q) {
        const hay = [
          wo.wo_number,
          wo.asset_code,
          wo.asset_name,
          wo.assigned_to_name,
          wo.diagnosis,
        ]
          .filter(Boolean)
          .join(" ")
          .toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [workOrders, statusFilter, typeFilter, priorityFilter, searchQuery]);

  const handleCreateSubmit = async (e: FormEvent) => {
    e.preventDefault();
    const asset = assets.find((a) => a.id === effectiveAssetId);
    const ok = await onCreateWO({
      wo_type: woType,
      asset_id: effectiveAssetId,
      division_id: isValidUuid(asset?.division_id)
        ? asset?.division_id
        : undefined,
      priority,
      assigned_to: usePilotPersonnel ? assignedTo : undefined,
      origin_shift: originShift,
      predicted_completion_at: etaInput
        ? localWibInputToIso(etaInput)
        : undefined,
      downtime_type: woType === "BREAKDOWN" ? "UNPLANNED" : "PLANNED",
      manual_log_ref: manualLogRef.trim() || undefined,
    });
    if (ok) {
      setCreateOpen(false);
      setManualLogRef("");
    }
  };

  return (
    <div className="space-y-5">
      {/* KPI Summary Bar (clickable status filters) */}
      <section aria-label="Ringkasan KPI Work Order">
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3">
          {KPI_STATUSES.map((item) => {
            const isSelected = statusFilter === item.status;
            return (
              <button
                key={item.status}
                type="button"
                onClick={() =>
                  setStatusFilter(isSelected ? "" : item.status)
                }
                aria-pressed={isSelected}
                className={`text-left rounded-xl border bg-white p-3.5 border-t-4 transition-all shadow-xs hover:shadow-sm ${item.accent} ${
                  isSelected
                    ? "ring-2 ring-[#527a00] border-[#527a00]/40 bg-[#f0fdf4]/40"
                    : "border-[var(--line-subtle)]"
                }`}
              >
                <p className="text-[11px] font-semibold text-[var(--muted)] truncate">
                  {item.label}
                </p>
                <p className="text-2xl font-bold font-mono-tabular mt-1">
                  {kpiCounts[item.status] ?? 0}
                </p>
                <p className="text-[10px] text-[var(--muted-soft)] mt-0.5">
                  {isSelected ? "Filter aktif · klik reset" : "Klik untuk filter"}
                </p>
              </button>
            );
          })}
        </div>
      </section>

      {/* Filter & Action Toolbar */}
      <section className="bg-white border border-[var(--line-subtle)] rounded-xl p-4 shadow-xs">
        <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-3">
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2.5 flex-1">
            <input
              type="search"
              aria-label="Cari Work Order atau aset"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Cari nomor WO, kode aset, teknisi..."
              className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs text-slate-800"
            />
            <select
              aria-label="Filter status Work Order"
              value={statusFilter}
              onChange={(e) =>
                setStatusFilter(e.target.value as WorkOrderStatus | "")
              }
              className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs text-slate-800"
            >
              <option value="">Semua Status WO</option>
              <option value="OPEN">OPEN</option>
              <option value="IN_PROGRESS">IN_PROGRESS</option>
              <option value="WAITING_PART">WAITING_PART</option>
              <option value="PENDING_VERIFICATION">PENDING_VERIFICATION</option>
              <option value="REWORK">REWORK</option>
              <option value="CLOSED">CLOSED</option>
              <option value="CANCELLED">CANCELLED</option>
            </select>
            <select
              aria-label="Filter tipe Work Order"
              value={typeFilter}
              onChange={(e) =>
                setTypeFilter(e.target.value as WorkOrderType | "")
              }
              className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs text-slate-800"
            >
              <option value="">Semua Tipe WO</option>
              <option value="BREAKDOWN">BREAKDOWN</option>
              <option value="PREVENTIVE">PREVENTIVE</option>
              <option value="INSPECTION">INSPECTION</option>
              <option value="CORRECTIVE">CORRECTIVE</option>
            </select>
            <select
              aria-label="Filter prioritas Work Order"
              value={priorityFilter}
              onChange={(e) =>
                setPriorityFilter(e.target.value as WorkOrderPriority | "")
              }
              className="rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs text-slate-800"
            >
              <option value="">Semua Prioritas</option>
              <option value="EMERGENCY">EMERGENCY</option>
              <option value="HIGH">HIGH</option>
              <option value="MEDIUM">MEDIUM</option>
              <option value="LOW">LOW</option>
            </select>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            {(statusFilter || typeFilter || priorityFilter || searchQuery) && (
              <button
                type="button"
                onClick={() => {
                  setStatusFilter("");
                  setTypeFilter("");
                  setPriorityFilter("");
                  setSearchQuery("");
                }}
                className="px-3 py-2 rounded-lg text-xs font-semibold text-slate-600 hover:bg-slate-100 border border-slate-200"
              >
                Reset
              </button>
            )}
            <button
              type="button"
              onClick={() => setCreateOpen(true)}
              disabled={busy || assets.length === 0}
              title={assets.length === 0 ? "Tidak ada aset yang tersedia untuk dipilih." : undefined}
              className="px-3.5 py-2 rounded-lg text-xs font-semibold bg-[#15803d] hover:bg-[#166534] text-white transition-colors disabled:opacity-50"
            >
              + Buat Work Order
            </button>
          </div>
        </div>
        {assets.length === 0 && <p className="mt-3 text-sm text-amber-800">Aset belum tersedia. Periksa koneksi atau pilih aset dari daftar aset.</p>}
      </section>

      {/* Work Order Table */}
      <section className="bg-white border border-[var(--line-subtle)] rounded-xl shadow-xs overflow-hidden">
        <div className="px-4 py-3 border-b border-[var(--line-subtle)] flex items-center justify-between bg-[var(--surface-subtle)]">
          <h3 className="text-sm font-bold text-[var(--ink)]">
            Daftar Work Order Aktif &amp; Riwayat ({filteredWorkOrders.length})
          </h3>
          <span className="text-[11px] text-[var(--muted)]">
            Klik baris atau &ldquo;Kelola WO&rdquo; untuk ETA, Eksekusi, Shift
            Handover &amp; Verifikasi
          </span>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/70 text-[11px] uppercase tracking-wide text-slate-500">
                <th className="py-2.5 px-4 font-semibold">Nomor WO &amp; Tipe</th>
                <th className="py-2.5 px-4 font-semibold">Aset &amp; Area</th>
                <th className="py-2.5 px-4 font-semibold">Status &amp; Prioritas</th>
                <th className="py-2.5 px-4 font-semibold">Teknisi &amp; ETA (WIB)</th>
                <th className="py-2.5 px-4 font-semibold text-right">
                  Waktu (Tunggu / Aktif)
                </th>
                <th className="py-2.5 px-4 font-semibold text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 text-xs">
              {filteredWorkOrders.length === 0 ? (
                <tr>
                  <td
                    colSpan={6}
                    className="py-8 px-4 text-center text-slate-500"
                  >
                    Tidak ada Work Order yang sesuai filter saat ini.
                  </td>
                </tr>
              ) : (
                filteredWorkOrders.map((wo) => (
                  <tr
                    key={wo.id}
                    onClick={() => onSelectWO(wo)}
                    className="hover:bg-emerald-50/40 transition-colors cursor-pointer"
                  >
                    <td className="py-3 px-4 align-top">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-mono-tabular font-bold text-[#081c12]">
                          {wo.wo_number}
                        </span>
                        <span className="text-[10px] font-mono-tabular text-slate-400">
                          v{wo.version}
                        </span>
                      </div>
                      <div className="flex flex-wrap items-center gap-1 mt-1.5">
                        <WorkOrderTypeBadge type={wo.wo_type} />
                        {wo.is_safety_hazard && <K3HazardBadge />}
                      </div>
                    </td>

                    <td className="py-3 px-4 align-top">
                      <p className="font-semibold text-slate-900">
                        {wo.asset_code ?? wo.asset_id}
                      </p>
                      <p className="text-slate-600 line-clamp-1">
                        {wo.asset_name ?? "Aset Engineering"}
                      </p>
                      <p className="text-[11px] text-slate-500 mt-0.5">
                        {wo.area_name ?? "Site Pulogadung"}
                      </p>
                    </td>

                    <td className="py-3 px-4 align-top">
                      <div className="flex flex-col items-start gap-1.5">
                        <WorkOrderStatusBadge status={wo.status} />
                        <div className="flex flex-wrap items-center gap-1">
                          <PriorityBadge priority={wo.priority} />
                          <VerificationBadge status={wo.verification_status} />
                        </div>
                      </div>
                    </td>

                    <td className="py-3 px-4 align-top">
                      <p className="font-medium text-slate-800">
                        {wo.assigned_to_name ?? "Belum ditugaskan"}
                      </p>
                      <p className="text-[11px] text-slate-500 font-mono-tabular mt-0.5">
                        ETA: {formatWIB(wo.predicted_completion_at)}
                      </p>
                      <p className="text-[11px] text-slate-400 mt-0.5">
                        Shift: {wo.origin_shift ?? "SHIFT_1"} · Handover:{" "}
                        {wo.shift_logs?.length ?? 0}
                      </p>
                    </td>

                    <td className="py-3 px-4 align-top text-right font-mono-tabular">
                      <p className="text-slate-700 font-semibold">
                        {wo.waiting_minutes}m / {wo.active_repair_minutes}m
                      </p>
                      <p className="text-[11px] text-slate-500 mt-0.5">
                        {wo.downtime_type ?? "UNPLANNED"}
                      </p>
                    </td>

                    <td
                      className="py-3 px-4 align-top text-right"
                      onClick={(e) => e.stopPropagation()}
                    >
                      <button
                        type="button"
                        onClick={() => onSelectWO(wo)}
                        className="px-3 py-1.5 rounded-lg text-xs font-semibold bg-[#081c12] hover:bg-[#153c26] text-white transition-colors"
                      >
                        Kelola WO
                      </button>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>

      {/* Modal Buat Work Order Baru */}
      {createOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/50 p-4"
          role="dialog"
          aria-modal="true"
          aria-labelledby="create-wo-title"
          onClick={(e) => {
            if (e.target === e.currentTarget) setCreateOpen(false);
          }}
        >
          <div className="w-full max-w-lg rounded-xl bg-white shadow-2xl border border-slate-200 overflow-hidden">
            <div className="bg-[#081c12] text-white px-5 py-3.5 flex items-center justify-between">
              <h3 id="create-wo-title" className="text-sm font-bold">
                Buat Work Order Baru
              </h3>
              <button
                type="button"
                onClick={() => setCreateOpen(false)}
                aria-label="Tutup form buat Work Order"
                className="text-slate-300 hover:text-white text-sm font-bold px-2 py-1"
              >
                ✕
              </button>
            </div>
            <form onSubmit={handleCreateSubmit} className="p-5 space-y-3.5">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label
                    htmlFor="cwo-type"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Tipe Work Order
                  </label>
                  <select
                    id="cwo-type"
                    value={woType}
                    onChange={(e) => setWoType(e.target.value as WorkOrderType)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                  >
                    <option value="CORRECTIVE">CORRECTIVE</option>
                    <option value="BREAKDOWN">BREAKDOWN</option>
                    <option value="PREVENTIVE">PREVENTIVE</option>
                    <option value="INSPECTION">INSPECTION</option>
                  </select>
                </div>
                <div>
                  <label
                    htmlFor="cwo-priority"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Prioritas
                  </label>
                  <select
                    id="cwo-priority"
                    value={priority}
                    onChange={(e) =>
                      setPriority(e.target.value as WorkOrderPriority)
                    }
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                  >
                    <option value="EMERGENCY">EMERGENCY</option>
                    <option value="HIGH">HIGH</option>
                    <option value="MEDIUM">MEDIUM</option>
                    <option value="LOW">LOW</option>
                  </select>
                </div>
              </div>

              <div>
                <label
                  htmlFor="cwo-asset"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  Aset Target *
                </label>
                <select
                  id="cwo-asset"
                  value={effectiveAssetId}
                  onChange={(e) => setSelectedAssetId(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                >
                  {assets.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.asset_code} — {a.name} ({a.division_code})
                    </option>
                  ))}
                </select>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label
                    htmlFor="cwo-assignee"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Teknisi / Pelaksana
                  </label>
                  {usePilotPersonnel ? (
                    <select id="cwo-assignee" value={assignedTo} onChange={(e) => setAssignedTo(e.target.value)} className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs">
                      {PILOT_PERSONNEL.map((p) => <option key={p.id} value={p.id}>{p.full_name}</option>)}
                    </select>
                  ) : (
                    <p id="cwo-assignee" className="rounded-lg bg-amber-50 p-2 text-xs text-amber-900">Belum ditugaskan. Daftar petugas belum terhubung.</p>
                  )}
                </div>
                <div>
                  <label
                    htmlFor="cwo-shift"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Shift Asal
                  </label>
                  <select
                    id="cwo-shift"
                    value={originShift}
                    onChange={(e) => setOriginShift(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                  >
                    <option value="SHIFT_1">SHIFT_1</option>
                    <option value="SHIFT_2">SHIFT_2</option>
                    <option value="SHIFT_3">SHIFT_3</option>
                  </select>
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label
                    htmlFor="cwo-eta"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Prediksi Selesai / ETA (WIB)
                  </label>
                  <input
                    id="cwo-eta"
                    type="datetime-local"
                    value={etaInput}
                    onChange={(e) => setEtaInput(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 px-2.5 py-2 text-xs font-mono-tabular"
                  />
                </div>
                <div>
                  <label
                    htmlFor="cwo-manual-ref"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Ref. Log Manual BCP (Opsional)
                  </label>
                  <input
                    id="cwo-manual-ref"
                    type="text"
                    value={manualLogRef}
                    onChange={(e) => setManualLogRef(e.target.value)}
                    placeholder="BCP-LOG-..."
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                  />
                </div>
              </div>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setCreateOpen(false)}
                  className="px-3.5 py-2 rounded-lg text-xs font-semibold border border-slate-300 text-slate-700 hover:bg-slate-50"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={busy || !effectiveAssetId}
                  className="px-4 py-2 rounded-lg text-xs font-semibold bg-[#15803d] hover:bg-[#166534] text-white disabled:opacity-50"
                >
                  Terbitkan Work Order
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
