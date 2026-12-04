"use client";

import { useEffect, useState, type FormEvent } from "react";
import { formatWIB } from "@/lib/api-client";
import type { AuthUser } from "@/lib/types";
import {
  formatCurrencyIDR,
  localWibInputToIso,
  toLocalDateTimeInputValue,
  type CloseWorkOrderInput,
  type CreateShiftLogInput,
  type SubmitWorkOrderInput,
  type UpdateEtaInput,
  type UpdateExecutionInput,
  type VerifyWorkOrderInput,
  type WorkOrder,
  type WorkResult,
} from "./maintenance-types";
import { PILOT_PERSONNEL } from "./pilot-seed";
import { BreakdownPhotoPanel } from "./BreakdownPhotoPanel";
import {
  ClassificationBadge,
  K3HazardBadge,
  MaterialTxBadge,
  PriorityBadge,
  VerificationBadge,
  WorkOrderStatusBadge,
  WorkOrderTypeBadge,
} from "./StatusBadges";

type DrawerSection = "lifecycle" | "execution" | "eta" | "shift" | "materials";

interface WorkOrderDetailDrawerProps {
  workOrder: WorkOrder | null;
  busy: boolean;
  usePilotPersonnel: boolean;
  currentUser?: AuthUser;
  onClose: () => void;
  onUpdateEta: (woId: string, input: UpdateEtaInput) => Promise<boolean>;
  onUpdateExecution: (
    woId: string,
    input: UpdateExecutionInput
  ) => Promise<boolean>;
  onAddShiftLog: (woId: string, input: CreateShiftLogInput) => Promise<boolean>;
  onSubmitWO: (woId: string, input: SubmitWorkOrderInput) => Promise<boolean>;
  onVerifyWO: (woId: string, input: VerifyWorkOrderInput) => Promise<boolean>;
  onCloseWO: (woId: string, input: CloseWorkOrderInput) => Promise<boolean>;
  onNavigateToParts: (woId: string) => void;
}

const STATE_STEPS = [
  { key: "OPEN", label: "Open" },
  { key: "IN_PROGRESS", label: "In Progress" },
  { key: "WAITING_PART", label: "Waiting Part" },
  { key: "PENDING_VERIFICATION", label: "Verifikasi" },
  { key: "CLOSED", label: "Closed" },
] as const;

export function WorkOrderDetailDrawer(props: WorkOrderDetailDrawerProps) {
  const [section, setSection] = useState<DrawerSection>("lifecycle");
  if (!props.workOrder) return null;
  return (
    <WorkOrderDetailDrawerInner
      key={`${props.workOrder.id}-v${props.workOrder.version}`}
      {...props}
      workOrder={props.workOrder}
      section={section}
      setSection={setSection}
    />
  );
}

function WorkOrderDetailDrawerInner({
  workOrder,
  busy,
  usePilotPersonnel,
  currentUser,
  section,
  setSection,
  onClose,
  onUpdateEta,
  onUpdateExecution,
  onAddShiftLog,
  onSubmitWO,
  onVerifyWO,
  onCloseWO,
  onNavigateToParts,
}: Omit<WorkOrderDetailDrawerProps, "workOrder"> & {
  workOrder: WorkOrder;
  section: DrawerSection;
  setSection: (next: DrawerSection) => void;
}) {

  // Execution form state initialized directly from current WorkOrder
  const [diagnosis, setDiagnosis] = useState(() => workOrder.diagnosis ?? "");
  const [failureCategory, setFailureCategory] = useState(
    () => workOrder.failure_category ?? ""
  );
  const [rootCause, setRootCause] = useState(() => workOrder.root_cause ?? "");
  const [actionTaken, setActionTaken] = useState(
    () => workOrder.action_taken ?? ""
  );
  const [waitingMinutes, setWaitingMinutes] = useState(() =>
    String(workOrder.waiting_minutes ?? 0)
  );
  const [activeMinutes, setActiveMinutes] = useState(() =>
    String(workOrder.active_repair_minutes ?? 0)
  );
  const [workResult, setWorkResult] = useState<WorkResult>(
    () => workOrder.work_result ?? "COMPLETED"
  );
  const [assetReadyAt, setAssetReadyAt] = useState(() =>
    workOrder.asset_ready_at
      ? toLocalDateTimeInputValue(workOrder.asset_ready_at)
      : ""
  );

  // ETA form state
  const [newEta, setNewEta] = useState(() =>
    toLocalDateTimeInputValue(
      workOrder.predicted_completion_at ??
        new Date(Date.now() + 2 * 60 * 60 * 1000).toISOString()
    )
  );
  const [etaReason, setEtaReason] = useState("");

  // Shift handover form state (ALCOA: performed_by vs recorded_by)
  const [shiftDate, setShiftDate] = useState(
    () => workOrder.operational_date || new Date().toISOString().slice(0, 10)
  );
  const [shiftCode, setShiftCode] = useState("SHIFT_1");
  const [performedBy, setPerformedBy] = useState(PILOT_PERSONNEL[0].id);
  const [recordedBy, setRecordedBy] = useState(PILOT_PERSONNEL[4].id);
  const [shiftAction, setShiftAction] = useState("");
  const [shiftBlockers, setShiftBlockers] = useState("");
  const [shiftWaitingNote, setShiftWaitingNote] = useState("");
  const [shiftNextSteps, setShiftNextSteps] = useState("");
  const [shiftStartedAt, setShiftStartedAt] = useState(() =>
    toLocalDateTimeInputValue(new Date().toISOString())
  );
  const [shiftEndedAt, setShiftEndedAt] = useState("");

  // Verification notes
  const [verifierNotes, setVerifierNotes] = useState(
    () => workOrder.verifier_notes ?? ""
  );
  const [localError, setLocalError] = useState<string | null>(null);

  useEffect(() => {
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", handleKey);
    return () => window.removeEventListener("keydown", handleKey);
  }, [onClose]);

  const isClosed =
    workOrder.status === "CLOSED" || workOrder.status === "CANCELLED";
  const canStart =
    workOrder.status === "OPEN" ||
    workOrder.status === "WAITING_PART" ||
    workOrder.status === "REWORK";
  const canSubmit =
    workOrder.status === "IN_PROGRESS" || workOrder.status === "REWORK";
  const canVerify =
    workOrder.status === "PENDING_VERIFICATION" &&
    workOrder.verification_status !== "APPROVED";
  const canClose =
    workOrder.status === "PENDING_VERIFICATION" &&
    workOrder.verification_status === "APPROVED";

  const handleSaveExecution = async (e: FormEvent) => {
    e.preventDefault();
    setLocalError(null);
    await onUpdateExecution(workOrder.id, {
      version: workOrder.version,
      diagnosis: diagnosis.trim(),
      failure_category: failureCategory.trim(),
      root_cause: rootCause.trim(),
      action_taken: actionTaken.trim(),
      waiting_minutes: Math.max(0, Number.parseInt(waitingMinutes || "0", 10) || 0),
      active_repair_minutes: Math.max(
        0,
        Number.parseInt(activeMinutes || "0", 10) || 0
      ),
      work_result: workResult,
      asset_ready_at: assetReadyAt ? localWibInputToIso(assetReadyAt) : undefined,
    });
  };

  const handleSaveEta = async (e: FormEvent) => {
    e.preventDefault();
    setLocalError(null);
    if (!newEta || !etaReason.trim()) {
      setLocalError(
        "Waktu prediksi baru dan alasan perubahan ETA wajib diisi."
      );
      return;
    }
    const ok = await onUpdateEta(workOrder.id, {
      new_eta: localWibInputToIso(newEta),
      reason: etaReason.trim(),
    });
    if (ok) setEtaReason("");
  };

  const handleSaveShiftLog = async (e: FormEvent) => {
    e.preventDefault();
    setLocalError(null);
    if (!usePilotPersonnel && !currentUser) {
      setLocalError("Identitas akun belum tersedia. Masuk kembali sebelum mencatat serah-terima.");
      return;
    }
    if (!shiftAction.trim()) {
      setLocalError("Ringkasan pekerjaan shift wajib diisi.");
      return;
    }
    const ok = await onAddShiftLog(workOrder.id, {
      operational_date: shiftDate || new Date().toISOString().slice(0, 10),
      shift_code: shiftCode,
      performed_by: usePilotPersonnel ? performedBy : currentUser!.id,
      recorded_by: usePilotPersonnel ? recordedBy : currentUser!.id,
      action_summary: shiftAction.trim(),
      blockers: shiftBlockers.trim() || undefined,
      waiting_parts_note: shiftWaitingNote.trim() || undefined,
      next_steps: shiftNextSteps.trim() || undefined,
      started_at: localWibInputToIso(shiftStartedAt),
      ended_at: shiftEndedAt ? localWibInputToIso(shiftEndedAt) : undefined,
    });
    if (ok) {
      setShiftAction("");
      setShiftBlockers("");
      setShiftWaitingNote("");
      setShiftNextSteps("");
    }
  };

  const handleVerifyDecision = async (decision: "APPROVE" | "REWORK") => {
    setLocalError(null);
    if (decision === "REWORK" && !verifierNotes.trim()) {
      setLocalError(
        "Catatan Supervisor wajib diisi saat mengembalikan WO ke status REWORK."
      );
      return;
    }
    await onVerifyWO(workOrder.id, {
      decision,
      approved: decision === "APPROVE",
      verifier_notes: verifierNotes.trim() || undefined,
      verified_by: "user-spv-01",
    });
  };

  const totalMaterialCost =
    workOrder.total_material_cost ??
    (workOrder.material_transactions ?? []).reduce((sum, tx) => {
      if (tx.tx_type === "ISSUE") return sum + tx.quantity * tx.unit_cost_snapshot;
      if (tx.tx_type === "RETURN") return sum - tx.quantity * tx.unit_cost_snapshot;
      return sum;
    }, 0);

  return (
    <div
      className="fixed inset-0 z-50 flex justify-end bg-slate-950/45 backdrop-blur-[1px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="wo-drawer-title"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="w-full max-w-2xl bg-[var(--surface)] h-full shadow-2xl border-l border-[var(--line)] flex flex-col overflow-hidden">
        {/* Drawer Header */}
        <div className="bg-[#081c12] text-white px-5 py-4 flex items-start justify-between gap-3">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-mono-tabular text-xs font-semibold text-[#b7e84d]">
                {workOrder.wo_number}
              </span>
              <span className="text-[11px] px-1.5 py-0.5 rounded bg-white/10 text-slate-200 font-mono-tabular">
                v{workOrder.version}
              </span>
              {workOrder.is_safety_hazard && <K3HazardBadge />}
            </div>
            <h3
              id="wo-drawer-title"
              className="text-base font-bold mt-1 truncate"
            >
              {workOrder.asset_code} — {workOrder.asset_name}
            </h3>
            <p className="text-xs text-[#b9d8c8] mt-0.5">
              {workOrder.area_name ?? "Site Pulogadung"} · Divisi{" "}
              {workOrder.division_code ?? "MAINTENANCE"} · Teknisi:{" "}
              {workOrder.assigned_to_name ?? "Belum ditugaskan"}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup panel detail Work Order"
            className="p-1.5 rounded-lg text-slate-300 hover:text-white hover:bg-white/10 transition-colors"
          >
            <svg
              className="w-5 h-5"
              viewBox="0 0 20 20"
              fill="currentColor"
              aria-hidden="true"
            >
              <path d="M6.28 5.22a.75.75 0 00-1.06 1.06L8.94 10l-3.72 3.72a.75.75 0 101.06 1.06L10 11.06l3.72 3.72a.75.75 0 101.06-1.06L11.06 10l3.72-3.72a.75.75 0 00-1.06-1.06L10 8.94 6.28 5.22z" />
            </svg>
          </button>
        </div>

        {/* Status strip & sub-navigation */}
        <div className="px-5 py-3 bg-[var(--surface-subtle)] border-b border-[var(--line-subtle)] space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-1.5">
              <WorkOrderStatusBadge status={workOrder.status} />
              <WorkOrderTypeBadge type={workOrder.wo_type} />
              <PriorityBadge priority={workOrder.priority} />
              <VerificationBadge status={workOrder.verification_status} />
            </div>
            <span className="text-xs text-[var(--muted)] font-mono-tabular">
              ETA: {formatWIB(workOrder.predicted_completion_at)}
            </span>
          </div>

          {/* Sub-tab bar */}
          <div
            className="flex flex-wrap gap-1"
            role="tablist"
            aria-label="Bagian detail Work Order"
          >
            {(
              [
                { id: "lifecycle", label: "State & Verifikasi" },
                { id: "execution", label: "Eksekusi & Downtime" },
                {
                  id: "eta",
                  label: `ETA (${workOrder.eta_history?.length ?? 0})`,
                },
                {
                  id: "shift",
                  label: `Shift Handover (${workOrder.shift_logs?.length ?? 0})`,
                },
                {
                  id: "materials",
                  label: `Spare Part (${workOrder.material_transactions?.length ?? 0})`,
                },
              ] as const
            ).map((tab) => (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={section === tab.id}
                onClick={() => {
                  setSection(tab.id);
                  setLocalError(null);
                }}
                className={`px-3 py-1.5 rounded-lg text-xs font-semibold transition-colors ${
                  section === tab.id
                    ? "bg-[#153c26] text-white"
                    : "bg-white text-[var(--ink-secondary)] border border-[var(--line-subtle)] hover:bg-slate-50"
                }`}
              >
                {tab.label}
              </button>
            ))}
          </div>
        </div>

        {/* Body */}
        <div className="flex-1 overflow-y-auto p-5 space-y-5">
          {localError && (
            <div
              role="alert"
              className="rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-xs text-red-800 font-medium"
            >
              {localError}
            </div>
          )}

          {section === "lifecycle" && (
            <div className="space-y-5">
              {/* Visual State Machine Progress */}
              <div className="rounded-xl border border-[var(--line-subtle)] bg-[var(--surface-subtle)] p-4">
                <p className="text-xs font-semibold text-[var(--muted)] uppercase tracking-wide">
                  Alur Siklus Hidup Work Order
                </p>
                <div className="mt-3 flex flex-wrap items-center gap-2">
                  {STATE_STEPS.map((st, idx) => {
                    const active = workOrder.status === st.key;
                    return (
                      <div key={st.key} className="flex items-center gap-2">
                        <span
                          className={`text-xs px-2.5 py-1 rounded-md font-semibold border ${
                            active
                              ? "bg-[#153c26] text-white border-[#153c26]"
                              : "bg-white text-[var(--muted)] border-[var(--line-subtle)]"
                          }`}
                        >
                          {idx + 1}. {st.label}
                        </span>
                        {idx < STATE_STEPS.length - 1 && (
                          <span className="text-slate-400 text-xs" aria-hidden="true">
                            →
                          </span>
                        )}
                      </div>
                    );
                  })}
                  {workOrder.status === "REWORK" && (
                    <span className="text-xs px-2.5 py-1 rounded-md font-semibold bg-rose-600 text-white">
                      ↺ REWORK AKTIF
                    </span>
                  )}
                </div>
              </div>

              {/* Key Operational Metrics */}
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                <div className="rounded-lg border border-[var(--line-subtle)] p-3">
                  <p className="text-[11px] text-[var(--muted)]">Waktu Tunggu</p>
                  <p className="text-base font-bold font-mono-tabular mt-0.5">
                    {workOrder.waiting_minutes} mnt
                  </p>
                </div>
                <div className="rounded-lg border border-[var(--line-subtle)] p-3">
                  <p className="text-[11px] text-[var(--muted)]">Perbaikan Aktif</p>
                  <p className="text-base font-bold font-mono-tabular mt-0.5">
                    {workOrder.active_repair_minutes} mnt
                  </p>
                </div>
                <div className="rounded-lg border border-[var(--line-subtle)] p-3">
                  <p className="text-[11px] text-[var(--muted)]">Tipe Downtime</p>
                  <p className="text-sm font-semibold mt-1">
                    {workOrder.downtime_type ?? "UNPLANNED"}
                  </p>
                </div>
                <div className="rounded-lg border border-[var(--line-subtle)] p-3">
                  <p className="text-[11px] text-[var(--muted)]">Biaya Material</p>
                  <p className="text-sm font-bold font-mono-tabular mt-1 text-emerald-800">
                    {formatCurrencyIDR(totalMaterialCost)}
                  </p>
                </div>
              </div>

              {/* Action Transition Card */}
              <div className="rounded-xl border border-[var(--line)] bg-white p-4 space-y-4">
                <div className="flex items-center justify-between">
                  <h4 className="text-sm font-bold text-[var(--ink)]">
                    Aksi Transisi State Machine
                  </h4>
                  <span className="text-[11px] text-[var(--muted)]">
                    Transisi tidak valid ditolak HTTP 409
                  </span>
                </div>

                {isClosed ? (
                  <div className="rounded-lg bg-slate-50 border border-slate-200 p-3 text-xs text-slate-700">
                    Work Order telah ditutup pada{" "}
                    <span className="font-semibold">
                      {formatWIB(workOrder.closed_at)}
                    </span>
                    . Catatan terkunci sesuai prinsip ALCOA.
                  </div>
                ) : (
                  <div className="space-y-4">
                    {/* Start / Resume */}
                    {canStart && (
                      <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-emerald-50/70 border border-emerald-200 p-3">
                        <div className="text-xs text-emerald-950">
                          <p className="font-semibold">
                            {workOrder.status === "REWORK"
                              ? "Lanjutkan Perbaikan Rework"
                              : workOrder.status === "WAITING_PART"
                                ? "Part Tersedia — Lanjutkan Eksekusi"
                                : "Mulai Pengerjaan Work Order"}
                          </p>
                          <p className="text-emerald-800 mt-0.5">
                            Ubah status ke IN_PROGRESS dan catat waktu mulai kerja.
                          </p>
                        </div>
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() =>
                            void onUpdateExecution(workOrder.id, {
                              version: workOrder.version,
                              status: "IN_PROGRESS",
                            })
                          }
                          className="px-3.5 py-2 rounded-lg text-xs font-semibold bg-[#15803d] hover:bg-[#166534] text-white transition-colors disabled:opacity-50"
                        >
                          Mulai / Lanjutkan (IN_PROGRESS)
                        </button>
                      </div>
                    )}

                    {/* Submit for Verification */}
                    {canSubmit && (
                      <div className="rounded-lg bg-indigo-50/70 border border-indigo-200 p-3 space-y-2.5">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div>
                            <p className="text-xs font-semibold text-indigo-950">
                              Ajukan Verifikasi Supervisor
                            </p>
                            <p className="text-[11px] text-indigo-800">
                              Mengirim WO ke status PENDING_VERIFICATION beserta
                              hasil pekerjaan.
                            </p>
                          </div>
                          <select
                            aria-label="Hasil pekerjaan sebelum pengajuan"
                            value={workResult}
                            onChange={(e) =>
                              setWorkResult(e.target.value as WorkResult)
                            }
                            className="text-xs rounded-lg border border-indigo-300 bg-white px-2.5 py-1.5 text-slate-800"
                          >
                            <option value="COMPLETED">COMPLETED (Tuntas)</option>
                            <option value="PARTIALLY_COMPLETED">
                              PARTIALLY_COMPLETED (Parsial)
                            </option>
                            <option value="NEEDS_FOLLOW_UP">
                              NEEDS_FOLLOW_UP (Perlu Tindak Lanjut)
                            </option>
                          </select>
                        </div>
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() =>
                            void onSubmitWO(workOrder.id, {
                              work_result: workResult,
                              version: workOrder.version,
                            })
                          }
                          className="px-3.5 py-2 rounded-lg text-xs font-semibold bg-indigo-700 hover:bg-indigo-800 text-white transition-colors disabled:opacity-50"
                        >
                          Submit ke Verifikasi →
                        </button>
                      </div>
                    )}

                    {/* Supervisor Verification (Approve / Rework) */}
                    {canVerify && (
                      <div className="rounded-lg bg-amber-50/70 border border-amber-300 p-3.5 space-y-3">
                        <div>
                          <p className="text-xs font-bold text-amber-950">
                            Panel Verifikasi Supervisor
                          </p>
                          <p className="text-[11px] text-amber-900 mt-0.5">
                            Setujui hasil pekerjaan agar WO siap ditutup, atau
                            kembalikan ke REWORK dengan catatan perbaikan wajib.
                          </p>
                        </div>
                        <div>
                          <label
                            htmlFor="wo-verifier-notes"
                            className="block text-xs font-semibold text-slate-700 mb-1"
                          >
                            Catatan Supervisor (wajib jika Rework)
                          </label>
                          <textarea
                            id="wo-verifier-notes"
                            rows={2}
                            value={verifierNotes}
                            onChange={(e) => setVerifierNotes(e.target.value)}
                            placeholder="Contoh: Hasil uji vakum & kalibrasi sesuai spesifikasi GMP..."
                            className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs text-slate-800"
                          />
                        </div>
                        <div className="flex flex-wrap gap-2">
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => void handleVerifyDecision("APPROVE")}
                            className="px-3.5 py-2 rounded-lg text-xs font-semibold bg-[#15803d] hover:bg-[#166534] text-white transition-colors disabled:opacity-50"
                          >
                            ✓ Setujui Verifikasi (Approve)
                          </button>
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => void handleVerifyDecision("REWORK")}
                            className="px-3.5 py-2 rounded-lg text-xs font-semibold bg-rose-700 hover:bg-rose-800 text-white transition-colors disabled:opacity-50"
                          >
                            ↺ Kembalikan ke REWORK
                          </button>
                        </div>
                      </div>
                    )}

                    {/* Atomic Close WO */}
                    {canClose && (
                      <div className="rounded-lg bg-emerald-50 border border-emerald-300 p-3.5 flex flex-wrap items-center justify-between gap-3">
                        <div className="text-xs text-emerald-950">
                          <p className="font-bold">
                            Siap Ditutup Atomik
                          </p>
                          <p className="text-emerald-800 mt-0.5">
                            Diverifikasi oleh{" "}
                            {workOrder.verified_by_name ?? "Supervisor"} pada{" "}
                            {formatWIB(workOrder.verified_at)}. Penutupan akan
                            memperbarui Kartu Mesin & status jadwal PM terkait.
                          </p>
                        </div>
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() =>
                            void onCloseWO(workOrder.id, {
                              work_result: workOrder.work_result ?? "COMPLETED",
                              closed_by: "user-spv-01",
                            })
                          }
                          className="px-4 py-2 rounded-lg text-xs font-bold bg-[#081c12] hover:bg-[#153c26] text-[#b7e84d] transition-colors disabled:opacity-50"
                        >
                          Tutup Work Order (CLOSE)
                        </button>
                      </div>
                    )}
                  </div>
                )}
              </div>

              {/* Verifier Notes & Inspection Summary if present */}
              {workOrder.verifier_notes && (
                <div className="rounded-lg border border-slate-200 bg-slate-50 p-3.5">
                  <p className="text-xs font-semibold text-slate-700">
                    Catatan Verifikator Terakhir (
                    {workOrder.verified_by_name ?? "Supervisor"})
                  </p>
                  <p className="text-xs text-slate-600 mt-1">
                    {workOrder.verifier_notes}
                  </p>
                </div>
              )}

              {workOrder.inspection_readings &&
                workOrder.inspection_readings.length > 0 && (
                  <div className="rounded-xl border border-[var(--line-subtle)] p-4 space-y-2.5">
                    <p className="text-xs font-bold text-[var(--ink)]">
                      Hasil Pembacaan Inspeksi Terkait
                    </p>
                    <div className="space-y-2">
                      {workOrder.inspection_readings.map((r, i) => (
                        <div
                          key={`${r.param_name}-${i}`}
                          className="flex items-center justify-between gap-2 text-xs bg-slate-50 rounded-lg px-3 py-2 border border-slate-200"
                        >
                          <div>
                            <p className="font-semibold text-slate-800">
                              {r.param_name}
                            </p>
                            {r.notes && (
                              <p className="text-[11px] text-slate-500">
                                {r.notes}
                              </p>
                            )}
                          </div>
                          <div className="flex items-center gap-2.5 shrink-0">
                            <span className="font-mono-tabular font-bold text-slate-900">
                              {r.value} {r.unit}
                            </span>
                            <ClassificationBadge
                              classification={r.classification}
                            />
                          </div>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
            </div>
          )}

          {section === "execution" && (
            <form onSubmit={handleSaveExecution} className="space-y-4">
              <div className="flex items-center justify-between">
                <p className="text-xs font-semibold text-[var(--muted)]">
                  Diagnosis, Akar Masalah &amp; Pencatatan Waktu (
                  Optimistic Lock v{workOrder.version})
                </p>
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label
                    htmlFor="wo-failure-cat"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Kategori Kegagalan
                  </label>
                  <input
                    id="wo-failure-cat"
                    type="text"
                    disabled={isClosed || busy}
                    value={failureCategory}
                    onChange={(e) => setFailureCategory(e.target.value)}
                    placeholder="Elektrikal / Mekanikal / Instrumentasi"
                    className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                  />
                </div>
                <div>
                  <label
                    htmlFor="wo-result-select"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Hasil Pekerjaan (Terpisah dari Status WO)
                  </label>
                  <select
                    id="wo-result-select"
                    disabled={isClosed || busy}
                    value={workResult}
                    onChange={(e) =>
                      setWorkResult(e.target.value as WorkResult)
                    }
                    className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                  >
                    <option value="COMPLETED">COMPLETED (Selesai Penuh)</option>
                    <option value="PARTIALLY_COMPLETED">
                      PARTIALLY_COMPLETED (Parsial)
                    </option>
                    <option value="NEEDS_FOLLOW_UP">
                      NEEDS_FOLLOW_UP (Butuh Tindak Lanjut)
                    </option>
                  </select>
                </div>
              </div>

              <div>
                <label
                  htmlFor="wo-diagnosis"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  Diagnosis Kerusakan / Temuan
                </label>
                <textarea
                  id="wo-diagnosis"
                  rows={2}
                  disabled={isClosed || busy}
                  value={diagnosis}
                  onChange={(e) => setDiagnosis(e.target.value)}
                  placeholder="Jelaskan hasil pengecekan awal di mesin..."
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                />
              </div>

              <div>
                <label
                  htmlFor="wo-root-cause"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  Akar Masalah (Root Cause)
                </label>
                <textarea
                  id="wo-root-cause"
                  rows={2}
                  disabled={isClosed || busy}
                  value={rootCause}
                  onChange={(e) => setRootCause(e.target.value)}
                  placeholder="Penyebab utama kerusakan atau penyimpangan..."
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                />
              </div>

              <div>
                <label
                  htmlFor="wo-action-taken"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  Tindakan Perbaikan yang Dilakukan
                </label>
                <textarea
                  id="wo-action-taken"
                  rows={2}
                  disabled={isClosed || busy}
                  value={actionTaken}
                  onChange={(e) => setActionTaken(e.target.value)}
                  placeholder="Langkah perbaikan, penggantian komponen, dan uji coba..."
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                />
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <div>
                  <label
                    htmlFor="wo-waiting-min"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Waktu Tunggu (Menit)
                  </label>
                  <input
                    id="wo-waiting-min"
                    type="number"
                    min={0}
                    disabled={isClosed || busy}
                    value={waitingMinutes}
                    onChange={(e) => setWaitingMinutes(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-mono-tabular"
                  />
                </div>
                <div>
                  <label
                    htmlFor="wo-active-min"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Perbaikan Aktif (Menit)
                  </label>
                  <input
                    id="wo-active-min"
                    type="number"
                    min={0}
                    disabled={isClosed || busy}
                    value={activeMinutes}
                    onChange={(e) => setActiveMinutes(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-mono-tabular"
                  />
                </div>
                <div>
                  <label
                    htmlFor="wo-ready-at"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Aset Siap Operasi (WIB)
                  </label>
                  <input
                    id="wo-ready-at"
                    type="datetime-local"
                    disabled={isClosed || busy}
                    value={assetReadyAt}
                    onChange={(e) => setAssetReadyAt(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs font-mono-tabular"
                  />
                </div>
              </div>

              {workOrder.breakdown_report_id && <BreakdownPhotoPanel reportId={workOrder.breakdown_report_id} workOrderId={workOrder.id} simulated={usePilotPersonnel} canAdd={!isClosed} />}

              {!isClosed && (
                <div className="flex justify-end">
                  <button
                    type="submit"
                    disabled={busy}
                    className="px-4 py-2 rounded-lg text-xs font-semibold bg-[#15803d] hover:bg-[#166534] text-white transition-colors disabled:opacity-50"
                  >
                    Simpan Catatan Eksekusi
                  </button>
                </div>
              )}
            </form>
          )}

          {section === "eta" && (
            <div className="space-y-5">
              {!isClosed && (
                <form
                  onSubmit={handleSaveEta}
                  className="rounded-xl border border-[var(--line)] bg-[var(--surface-subtle)] p-4 space-y-3"
                >
                  <h4 className="text-xs font-bold text-[var(--ink)]">
                    Perbarui Prediksi Selesai / ETA
                  </h4>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <div>
                      <label
                        htmlFor="wo-new-eta"
                        className="block text-xs font-semibold text-slate-700 mb-1"
                      >
                        ETA Baru (WIB) *
                      </label>
                      <input
                        id="wo-new-eta"
                        type="datetime-local"
                        required
                        value={newEta}
                        onChange={(e) => setNewEta(e.target.value)}
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-mono-tabular"
                      />
                    </div>
                    <div>
                      <label
                        htmlFor="wo-eta-reason"
                        className="block text-xs font-semibold text-slate-700 mb-1"
                      >
                        Alasan Perubahan ETA *
                      </label>
                      <input
                        id="wo-eta-reason"
                        type="text"
                        required
                        value={etaReason}
                        onChange={(e) => setEtaReason(e.target.value)}
                        placeholder="Wajib diisi untuk jejak audit..."
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                      />
                    </div>
                  </div>
                  <div className="flex justify-end">
                    <button
                      type="submit"
                      disabled={busy}
                      className="px-3.5 py-2 rounded-lg text-xs font-semibold bg-[#15803d] hover:bg-[#166534] text-white disabled:opacity-50"
                    >
                      Simpan ETA &amp; Catat Riwayat
                    </button>
                  </div>
                </form>
              )}

              <div className="space-y-2.5">
                <h4 className="text-xs font-bold text-[var(--muted)] uppercase tracking-wide">
                  Riwayat Perubahan ETA ({workOrder.eta_history?.length ?? 0})
                </h4>
                {!workOrder.eta_history || workOrder.eta_history.length === 0 ? (
                  <p className="text-xs text-[var(--muted)] bg-slate-50 border border-slate-200 rounded-lg p-3">
                    Belum ada riwayat perubahan prediksi selesai untuk WO ini.
                  </p>
                ) : (
                  workOrder.eta_history.map((item) => (
                    <div
                      key={item.id}
                      className="rounded-lg border border-slate-200 bg-white p-3 space-y-1"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                        <span className="font-mono-tabular font-semibold text-emerald-800">
                          {formatWIB(item.previous_eta)} →{" "}
                          {formatWIB(item.new_eta)}
                        </span>
                        <span className="text-[11px] text-slate-500">
                          {formatWIB(item.updated_at)}
                        </span>
                      </div>
                      <p className="text-xs text-slate-700">{item.reason}</p>
                      <p className="text-[11px] text-slate-500">
                        Diperbarui oleh: {item.updated_by_name ?? item.updated_by}
                      </p>
                    </div>
                  ))
                )}
              </div>
            </div>
          )}

          {section === "shift" && (
            <div className="space-y-5">
              {!isClosed && (
                <form
                  onSubmit={handleSaveShiftLog}
                  className="rounded-xl border border-[var(--line)] bg-[var(--surface-subtle)] p-4 space-y-3"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h4 className="text-xs font-bold text-[var(--ink)]">
                      Catat Serah-Terima Lintas Shift
                    </h4>
                    <span className="text-[11px] font-semibold px-2 py-0.5 rounded bg-emerald-50 text-emerald-800 border border-emerald-200">
                      ALCOA 1.1: Pisah Pelaksana vs Penginput
                    </span>
                  </div>

                  {usePilotPersonnel ? (
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <div>
                      <label
                        htmlFor="sl-performed-by"
                        className="block text-xs font-semibold text-slate-700 mb-1"
                      >
                        Pelaksana Lapangan (Performed By) *
                      </label>
                      <select
                        id="sl-performed-by"
                        value={performedBy}
                        onChange={(e) => setPerformedBy(e.target.value)}
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                      >
                        {PILOT_PERSONNEL.map((p) => (
                          <option key={p.id} value={p.id}>
                            {p.full_name} ({p.employee_id})
                          </option>
                        ))}
                      </select>
                    </div>
                    <div>
                      <label
                        htmlFor="sl-recorded-by"
                        className="block text-xs font-semibold text-slate-700 mb-1"
                      >
                        Penginput Sistem (Recorded By) *
                      </label>
                      <select
                        id="sl-recorded-by"
                        value={recordedBy}
                        onChange={(e) => setRecordedBy(e.target.value)}
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                      >
                        {PILOT_PERSONNEL.map((p) => (
                          <option key={p.id} value={p.id}>
                            {p.full_name} ({p.employee_id})
                          </option>
                        ))}
                      </select>
                    </div>
                  </div>

                  ) : (
                    <p className="rounded-lg bg-slate-50 p-3 text-xs text-slate-700">
                      Pelaksana dan penginput: {currentUser?.full_name ?? "Identitas akun belum tersedia"}.
                      Pemilihan pelaksana lain menunggu koneksi daftar petugas.
                    </p>
                  )}

                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                    <div>
                      <label
                        htmlFor="sl-op-date"
                        className="block text-xs font-semibold text-slate-700 mb-1"
                      >
                        Tanggal Operasional
                      </label>
                      <input
                        id="sl-op-date"
                        type="date"
                        value={shiftDate}
                        onChange={(e) => setShiftDate(e.target.value)}
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-mono-tabular"
                      />
                    </div>
                    <div>
                      <label
                        htmlFor="sl-code"
                        className="block text-xs font-semibold text-slate-700 mb-1"
                      >
                        Shift Kerja
                      </label>
                      <select
                        id="sl-code"
                        value={shiftCode}
                        onChange={(e) => setShiftCode(e.target.value)}
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                      >
                        <option value="SHIFT_1">Shift 1 (07:00–15:00)</option>
                        <option value="SHIFT_2">Shift 2 (15:00–23:00)</option>
                        <option value="SHIFT_3">Shift 3 (23:00–07:00)</option>
                      </select>
                    </div>
                    <div>
                      <label
                        htmlFor="sl-start"
                        className="block text-xs font-semibold text-slate-700 mb-1"
                      >
                        Mulai Shift (WIB)
                      </label>
                      <input
                        id="sl-start"
                        type="datetime-local"
                        value={shiftStartedAt}
                        onChange={(e) => setShiftStartedAt(e.target.value)}
                        className="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs font-mono-tabular"
                      />
                    </div>
                  </div>

                  <div>
                    <label
                      htmlFor="sl-summary"
                      className="block text-xs font-semibold text-slate-700 mb-1"
                    >
                      Ringkasan Progres Pekerjaan *
                    </label>
                    <textarea
                      id="sl-summary"
                      rows={2}
                      required
                      value={shiftAction}
                      onChange={(e) => setShiftAction(e.target.value)}
                      placeholder="Apa yang sudah diselesaikan pada shift ini..."
                      className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                    />
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <div>
                      <label
                        htmlFor="sl-blockers"
                        className="block text-xs font-semibold text-slate-700 mb-1"
                      >
                        Kendala / Blocker
                      </label>
                      <input
                        id="sl-blockers"
                        type="text"
                        value={shiftBlockers}
                        onChange={(e) => setShiftBlockers(e.target.value)}
                        placeholder="Opsional..."
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                      />
                    </div>
                    <div>
                      <label
                        htmlFor="sl-waiting"
                        className="block text-xs font-semibold text-slate-700 mb-1"
                      >
                        Catatan Menunggu Part
                      </label>
                      <input
                        id="sl-waiting"
                        type="text"
                        value={shiftWaitingNote}
                        onChange={(e) => setShiftWaitingNote(e.target.value)}
                        placeholder="Kode part / nomor PR jika ada..."
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                      />
                    </div>
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <div>
                      <label
                        htmlFor="sl-next"
                        className="block text-xs font-semibold text-slate-700 mb-1"
                      >
                        Instruksi untuk Shift Berikutnya
                      </label>
                      <input
                        id="sl-next"
                        type="text"
                        value={shiftNextSteps}
                        onChange={(e) => setShiftNextSteps(e.target.value)}
                        placeholder="Langkah lanjutan..."
                        className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                      />
                    </div>
                    <div>
                      <label
                        htmlFor="sl-end"
                        className="block text-xs font-semibold text-slate-700 mb-1"
                      >
                        Selesai Shift (Opsional, WIB)
                      </label>
                      <input
                        id="sl-end"
                        type="datetime-local"
                        value={shiftEndedAt}
                        onChange={(e) => setShiftEndedAt(e.target.value)}
                        className="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs font-mono-tabular"
                      />
                    </div>
                  </div>

                  <div className="flex justify-end">
                    <button
                      type="submit"
                      disabled={busy || (!usePilotPersonnel && !currentUser)}
                      className="px-3.5 py-2 rounded-lg text-xs font-semibold bg-[#15803d] hover:bg-[#166534] text-white disabled:opacity-50"
                    >
                      Catat Log Handover Shift
                    </button>
                  </div>
                </form>
              )}

              <div className="space-y-2.5">
                <h4 className="text-xs font-bold text-[var(--muted)] uppercase tracking-wide">
                  Riwayat Serah-Terima Shift ({workOrder.shift_logs?.length ?? 0})
                </h4>
                {!workOrder.shift_logs || workOrder.shift_logs.length === 0 ? (
                  <p className="text-xs text-[var(--muted)] bg-slate-50 border border-slate-200 rounded-lg p-3">
                    Belum ada catatan serah-terima shift pada WO ini.
                  </p>
                ) : (
                  workOrder.shift_logs.map((log) => (
                    <div
                      key={log.id}
                      className="rounded-lg border border-slate-200 bg-white p-3.5 space-y-2"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="text-xs font-bold text-[#153c26] bg-emerald-50 border border-emerald-200 px-2 py-0.5 rounded">
                          {log.shift_code} · {log.operational_date}
                        </span>
                        <span className="text-[11px] text-slate-500 font-mono-tabular">
                          Dicatat: {formatWIB(log.recorded_at)}
                        </span>
                      </div>
                      <p className="text-xs text-slate-800">
                        {log.action_summary}
                      </p>
                      {log.blockers && (
                        <p className="text-xs text-amber-800 bg-amber-50 px-2.5 py-1.5 rounded border border-amber-200">
                          <span className="font-semibold">Kendala:</span>{" "}
                          {log.blockers}
                        </p>
                      )}
                      {log.waiting_parts_note && (
                        <p className="text-xs text-slate-700">
                          <span className="font-semibold">Waiting Part:</span>{" "}
                          {log.waiting_parts_note}
                        </p>
                      )}
                      {log.next_steps && (
                        <p className="text-xs text-slate-700">
                          <span className="font-semibold">
                            Langkah Lanjutan:
                          </span>{" "}
                          {log.next_steps}
                        </p>
                      )}
                      <div className="pt-1.5 border-t border-slate-100 flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-slate-600">
                        <span>
                          <strong>Pelaksana:</strong>{" "}
                          {log.performed_by_name ?? log.performed_by}
                        </span>
                        <span>
                          <strong>Penginput:</strong>{" "}
                          {log.recorded_by_name ?? log.recorded_by}
                        </span>
                        {log.performed_by !== log.recorded_by && (
                          <span className="text-emerald-700 font-semibold">
                            • Terpisah (ALCOA)
                          </span>
                        )}
                      </div>
                    </div>
                  ))
                )}
              </div>
            </div>
          )}

          {section === "materials" && (
            <div className="space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--line-subtle)] bg-[var(--surface-subtle)] p-3.5">
                <div>
                  <p className="text-xs font-bold text-[var(--ink)]">
                    Total Biaya Spare Part Terrekonsiliasi
                  </p>
                  <p className="text-lg font-bold font-mono-tabular text-emerald-800">
                    {formatCurrencyIDR(totalMaterialCost)}
                  </p>
                </div>
                <button
                  type="button"
                  onClick={() => onNavigateToParts(workOrder.id)}
                  className="px-3.5 py-2 rounded-lg text-xs font-semibold bg-[#081c12] hover:bg-[#153c26] text-white transition-colors"
                >
                  Kelola Request / Reconcile Part →
                </button>
              </div>

              {!workOrder.material_transactions ||
              workOrder.material_transactions.length === 0 ? (
                <p className="text-xs text-[var(--muted)] bg-slate-50 border border-slate-200 rounded-lg p-3">
                  Belum ada permintaan atau pemakaian spare part pada WO ini.
                </p>
              ) : (
                <div className="space-y-2">
                  {workOrder.material_transactions.map((tx) => (
                    <div
                      key={tx.id}
                      className="rounded-lg border border-slate-200 bg-white p-3 flex flex-wrap items-center justify-between gap-2"
                    >
                      <div>
                        <div className="flex items-center gap-2">
                          <MaterialTxBadge type={tx.tx_type} />
                          <span className="font-mono-tabular text-xs font-semibold text-slate-900">
                            {tx.part_code ?? tx.spare_part_id}
                          </span>
                          {tx.external_tx_no && (
                            <span className="font-mono-tabular text-[11px] text-slate-500">
                              #{tx.external_tx_no}
                            </span>
                          )}
                        </div>
                        <p className="text-xs text-slate-600 mt-1">
                          {tx.part_description} · Qty:{" "}
                          <strong className="font-mono-tabular">
                            {tx.quantity} {tx.unit ?? "PCS"}
                          </strong>
                        </p>
                      </div>
                      <div className="text-right">
                        <p className="text-xs font-bold font-mono-tabular text-slate-900">
                          {formatCurrencyIDR(
                            tx.quantity * tx.unit_cost_snapshot
                          )}
                        </p>
                        <p className="text-[11px] text-slate-500">
                          {tx.reconciled ? "Terrekonsiliasi" : "Menunggu Gudang"}
                        </p>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
