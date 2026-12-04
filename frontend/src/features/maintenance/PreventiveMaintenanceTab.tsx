"use client";

import { useEffect, useState, type FormEvent } from "react";
import { formatWIB } from "@/lib/api-client";
import {
  formatDateID,
  type PMPlan,
  type PMSchedule,
  type PMScheduleStatus,
  type ReschedulePMInput,
} from "./maintenance-types";
import { PMScheduleStatusBadge } from "./StatusBadges";

interface PreventiveMaintenanceTabProps {
  pmPlans: PMPlan[];
  pmSchedules: PMSchedule[];
  busy: boolean;
  onReschedulePM: (
    scheduleId: string,
    input: ReschedulePMInput
  ) => Promise<boolean>;
  onStartPM: (scheduleId: string) => Promise<void>;
  onOpenLinkedWO: (woId: string) => void;
}

export function PreventiveMaintenanceTab({
  pmPlans,
  pmSchedules,
  busy,
  onReschedulePM,
  onStartPM,
  onOpenLinkedWO,
}: PreventiveMaintenanceTabProps) {
  const [statusFilter, setStatusFilter] = useState<PMScheduleStatus | "">("");
  const [rescheduleTarget, setRescheduleTarget] = useState<PMSchedule | null>(
    null
  );
  const [newDate, setNewDate] = useState("");
  const [reason, setReason] = useState("");
  const [formError, setFormError] = useState<string | null>(null);
  const [showPlans, setShowPlans] = useState(false);

  useEffect(() => {
    if (!rescheduleTarget) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setRescheduleTarget(null);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [rescheduleTarget]);

  const counts = {
    SCHEDULED: pmSchedules.filter((s) => s.status === "SCHEDULED").length,
    IN_PROGRESS: pmSchedules.filter((s) => s.status === "IN_PROGRESS").length,
    COMPLETED: pmSchedules.filter((s) => s.status === "COMPLETED").length,
    RESCHEDULED: pmSchedules.filter((s) => s.status === "RESCHEDULED").length,
  };

  const filtered = statusFilter
    ? pmSchedules.filter((s) => s.status === statusFilter)
    : pmSchedules;

  const openRescheduleModal = (sched: PMSchedule) => {
    setRescheduleTarget(sched);
    setNewDate(sched.planned_date);
    setReason("");
    setFormError(null);
  };

  const handleRescheduleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!rescheduleTarget) return;
    setFormError(null);
    if (!newDate) {
      setFormError("Tanggal rencana baru wajib dipilih.");
      return;
    }
    if (!reason.trim()) {
      setFormError(
        "Alasan penjadwalan ulang wajib diisi untuk audit trail PM."
      );
      return;
    }
    const ok = await onReschedulePM(rescheduleTarget.id, {
      planned_date: newDate,
      reason: reason.trim(),
    });
    if (ok) {
      setRescheduleTarget(null);
    }
  };

  return (
    <div className="space-y-5">
      {/* KPI Strip */}
      <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
        {(
          [
            { key: "SCHEDULED", label: "Scheduled", color: "border-t-sky-500" },
            {
              key: "IN_PROGRESS",
              label: "In Progress",
              color: "border-t-emerald-600",
            },
            {
              key: "COMPLETED",
              label: "Completed",
              color: "border-t-slate-500",
            },
            {
              key: "RESCHEDULED",
              label: "Rescheduled",
              color: "border-t-amber-500",
            },
          ] as const
        ).map((item) => {
          const active = statusFilter === item.key;
          return (
            <button
              key={item.key}
              type="button"
              onClick={() => setStatusFilter(active ? "" : item.key)}
              aria-pressed={active}
              className={`text-left rounded-xl border bg-white p-4 border-t-4 shadow-xs transition-all ${item.color} ${
                active
                  ? "ring-2 ring-[#527a00] border-[#527a00]/40 bg-[#f0fdf4]/40"
                  : "border-[var(--line-subtle)]"
              }`}
            >
              <p className="text-xs font-semibold text-[var(--muted)]">
                {item.label}
              </p>
              <p className="text-2xl font-bold font-mono-tabular mt-1 text-[var(--ink)]">
                {counts[item.key]}
              </p>
            </button>
          );
        })}
      </div>

      {/* PM Schedule List */}
      <section className="bg-white border border-[var(--line-subtle)] rounded-xl shadow-xs overflow-hidden">
        <div className="px-4 py-3 border-b border-[var(--line-subtle)] bg-[var(--surface-subtle)] flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="text-sm font-bold text-[var(--ink)]">
              Jadwal Preventive Maintenance Tahunan
            </h3>
            <p className="text-xs text-[var(--muted)]">
              Kelola jadwal kalender/jam operasi, penjadwalan ulang dengan
              alasan wajib, dan penerbitan WO PM.
            </p>
          </div>
          <div className="flex items-center gap-2">
            {statusFilter && (
              <button
                type="button"
                onClick={() => setStatusFilter("")}
                className="px-2.5 py-1.5 rounded-lg text-xs font-semibold border border-slate-300 text-slate-700 hover:bg-slate-50"
              >
                Reset Filter
              </button>
            )}
            <button
              type="button"
              onClick={() => setShowPlans((v) => !v)}
              className="px-3 py-1.5 rounded-lg text-xs font-semibold border border-emerald-300 bg-emerald-50 text-emerald-900 hover:bg-emerald-100"
            >
              {showPlans
                ? "Sembunyikan Master Rencana PM"
                : `Lihat Master Rencana PM (${pmPlans.length})`}
            </button>
          </div>
        </div>

        <div className="divide-y divide-slate-100">
          {filtered.length === 0 ? (
            <div className="p-8 text-center text-xs text-slate-500">
              Tidak ada jadwal PM untuk filter status yang dipilih.
            </div>
          ) : (
            filtered.map((sched) => {
              const plan = pmPlans.find((p) => p.id === sched.pm_plan_id);
              const dateShifted =
                sched.original_planned_date !== sched.planned_date;
              const canStart =
                sched.status === "SCHEDULED" || sched.status === "RESCHEDULED";
              const canReschedule =
                sched.status !== "COMPLETED" && sched.status !== "SKIPPED";

              return (
                <div
                  key={sched.id}
                  className="p-4 flex flex-col lg:flex-row lg:items-center justify-between gap-4 hover:bg-slate-50/70 transition-colors"
                >
                  <div className="space-y-1.5 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <PMScheduleStatusBadge status={sched.status} />
                      <span className="font-mono-tabular text-xs font-bold text-[#081c12]">
                        {sched.asset_code ?? sched.asset_id}
                      </span>
                      <span className="text-xs font-semibold text-slate-800">
                        {sched.asset_name}
                      </span>
                      {sched.wo_number && (
                        <span className="font-mono-tabular text-[11px] px-2 py-0.5 rounded bg-emerald-50 text-emerald-800 border border-emerald-200 font-semibold">
                          {sched.wo_number}
                        </span>
                      )}
                    </div>

                    <p className="text-sm font-bold text-slate-900">
                      {sched.plan_title ??
                        sched.pm_plan_title ??
                        plan?.title ??
                        "Jadwal Preventive Maintenance"}
                    </p>

                    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-slate-600">
                      <span className="font-mono-tabular">
                        <strong>Tanggal Rencana:</strong>{" "}
                        {formatDateID(sched.planned_date)}
                      </span>
                      {dateShifted && (
                        <span className="font-mono-tabular text-amber-800 bg-amber-50 px-2 py-0.5 rounded border border-amber-200 text-[11px]">
                          Jadwal Awal: {formatDateID(sched.original_planned_date)}
                        </span>
                      )}
                      {sched.target_op_hours && (
                        <span className="font-mono-tabular text-[11px] text-slate-500">
                          Target Jam Operasi: {sched.target_op_hours} jam
                        </span>
                      )}
                      <span className="text-[11px] text-slate-500">
                        {sched.area_name ?? "Site Pulogadung"}
                      </span>
                    </div>

                    {sched.reschedule_reason && (
                      <div className="rounded-lg bg-amber-50/80 border border-amber-200 px-3 py-2 text-xs text-amber-950 mt-1">
                        <span className="font-semibold">
                          Alasan Reschedule:
                        </span>{" "}
                        {sched.reschedule_reason}
                        {sched.rescheduled_at && (
                          <span className="block text-[11px] text-amber-800 mt-0.5">
                            Diubah oleh{" "}
                            {sched.rescheduled_by_name ?? sched.rescheduled_by}{" "}
                            · {formatWIB(sched.rescheduled_at)}
                          </span>
                        )}
                      </div>
                    )}

                    {!!sched.reschedule_history?.length && (
                      <details className="text-xs text-slate-700 mt-2">
                        <summary className="cursor-pointer font-semibold">Riwayat perubahan jadwal ({sched.reschedule_history.length})</summary>
                        <ol className="mt-2 space-y-2">
                          {sched.reschedule_history.map((change) => (
                            <li key={change.id} className="rounded-lg border border-slate-200 p-2">
                              <p>{formatDateID(change.old_planned_date)} → {formatDateID(change.new_planned_date)}</p>
                              <p>Alasan: {change.reason}</p>
                              <p className="text-slate-500">Oleh {change.rescheduled_by} · {formatWIB(change.rescheduled_at)}</p>
                            </li>
                          ))}
                        </ol>
                      </details>
                    )}

                    {plan && plan.checklist_template.length > 0 && (
                      <p className="text-[11px] text-slate-500">
                        Checklist standar: {plan.checklist_template.length} poin
                        {plan.safety_requirements
                          ? ` · K3/APD: ${plan.safety_requirements}`
                          : ""}
                      </p>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-2 shrink-0">
                    {canReschedule && (
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => openRescheduleModal(sched)}
                        className="px-3 py-1.5 rounded-lg text-xs font-semibold border border-amber-400 bg-amber-50 hover:bg-amber-100 text-amber-950 transition-colors disabled:opacity-50"
                      >
                        Reschedule
                      </button>
                    )}

                    {canStart && (
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => void onStartPM(sched.id)}
                        className="px-3.5 py-1.5 rounded-lg text-xs font-semibold bg-[#15803d] hover:bg-[#166534] text-white transition-colors disabled:opacity-50"
                      >
                        Mulai PM (Buat WO)
                      </button>
                    )}

                    {sched.work_order_id && (
                      <button
                        type="button"
                        onClick={() => onOpenLinkedWO(sched.work_order_id!)}
                        className="px-3 py-1.5 rounded-lg text-xs font-semibold bg-[#081c12] hover:bg-[#153c26] text-white transition-colors"
                      >
                        Buka WO →
                      </button>
                    )}
                  </div>
                </div>
              );
            })
          )}
        </div>
      </section>

      {/* Master PM Plans Reference (Collapsible) */}
      {showPlans && (
        <section className="bg-white border border-[var(--line-subtle)] rounded-xl p-4 space-y-3 shadow-xs">
          <h4 className="text-sm font-bold text-[var(--ink)]">
            Master Rencana PM Tahunan ({pmPlans.length})
          </h4>
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            {pmPlans.map((plan) => (
              <div
                key={plan.id}
                className="rounded-lg border border-slate-200 bg-slate-50/60 p-3.5 space-y-2"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono-tabular text-[11px] font-bold text-emerald-800">
                    {plan.asset_code}
                  </span>
                  <span className="text-[11px] px-2 py-0.5 rounded bg-white border border-slate-200 font-semibold">
                    Setiap {plan.interval_value} {plan.interval_unit}
                  </span>
                </div>
                <p className="text-xs font-bold text-slate-900">{plan.title}</p>
                {plan.work_instruction && (
                  <p className="text-[11px] text-slate-600">
                    {plan.work_instruction}
                  </p>
                )}
                {plan.standard_materials.length > 0 && (
                  <p className="text-[11px] text-slate-500">
                    Material standar:{" "}
                    {plan.standard_materials
                      .map((m) => `${m.part_code} (${m.qty} ${m.unit})`)
                      .join(", ")}
                  </p>
                )}
              </div>
            ))}
          </div>
        </section>
      )}

      {/* Reschedule Modal */}
      {rescheduleTarget && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/55 p-4"
          role="dialog"
          aria-modal="true"
          aria-labelledby="reschedule-pm-title"
          onClick={(e) => {
            if (e.target === e.currentTarget) setRescheduleTarget(null);
          }}
        >
          <div className="w-full max-w-md rounded-xl bg-white shadow-2xl border border-slate-200 overflow-hidden">
            <div className="bg-[#081c12] text-white px-5 py-3.5 flex items-center justify-between">
              <div>
                <h3 id="reschedule-pm-title" className="text-sm font-bold">
                  Reschedule Jadwal PM
                </h3>
                <p className="text-[11px] text-[#b9d8c8]">
                  {rescheduleTarget.asset_code} ·{" "}
                  {rescheduleTarget.asset_name}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setRescheduleTarget(null)}
                aria-label="Tutup modal reschedule PM"
                className="text-slate-300 hover:text-white text-sm font-bold px-2 py-1"
              >
                ✕
              </button>
            </div>

            <form onSubmit={handleRescheduleSubmit} className="p-5 space-y-4">
              {formError && (
                <div
                  role="alert"
                  className="rounded-lg bg-red-50 border border-red-200 px-3 py-2 text-xs text-red-800 font-medium"
                >
                  {formError}
                </div>
              )}

              <div className="rounded-lg bg-slate-50 border border-slate-200 p-3 text-xs text-slate-700">
                <p className="font-semibold text-slate-900">
                  {rescheduleTarget.plan_title ??
                    rescheduleTarget.pm_plan_title ??
                    "Jadwal Preventive Maintenance"}
                </p>
                <p className="mt-1 font-mono-tabular text-[11px]">
                  Jadwal Awal:{" "}
                  {formatDateID(rescheduleTarget.original_planned_date)} · Saat
                  Ini: {formatDateID(rescheduleTarget.planned_date)}
                </p>
              </div>

              <div>
                <label
                  htmlFor="pm-new-date"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  Tanggal Rencana Baru *
                </label>
                <input
                  id="pm-new-date"
                  type="date"
                  required
                  value={newDate}
                  onChange={(e) => setNewDate(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-mono-tabular"
                />
              </div>

              <div>
                <label
                  htmlFor="pm-resched-reason"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  Alasan Penjadwalan Ulang (Wajib ALCOA) *
                </label>
                <textarea
                  id="pm-resched-reason"
                  rows={3}
                  required
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                  placeholder="Contoh: Penyesuaian jendela shutdown produksi batch QA..."
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                />
              </div>

              <div className="flex justify-end gap-2">
                <button
                  type="button"
                  onClick={() => setRescheduleTarget(null)}
                  className="px-3.5 py-2 rounded-lg text-xs font-semibold border border-slate-300 text-slate-700 hover:bg-slate-50"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={busy}
                  className="px-4 py-2 rounded-lg text-xs font-bold bg-amber-700 hover:bg-amber-800 text-white disabled:opacity-50"
                >
                  Simpan Reschedule
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
