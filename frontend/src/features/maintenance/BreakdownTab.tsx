"use client";

import { useEffect, useState, type FormEvent } from "react";
import { formatWIB } from "@/lib/api-client";
import {
  localWibInputToIso,
  toLocalDateTimeInputValue,
  type AssetReference,
  type BreakdownReport,
  type CreateBreakdownInput,
  type OperatingCondition,
  type WorkOrderPriority,
} from "./maintenance-types";
import { PILOT_PERSONNEL } from "./pilot-seed";
import { PhotoInput } from "./PhotoInput";
import { BreakdownPhotoPanel } from "./BreakdownPhotoPanel";
import {
  BREAKDOWN_STATUS_META,
  K3HazardBadge,
  OPERATING_CONDITION_META,
  OperatingConditionBadge,
  PriorityBadge,
} from "./StatusBadges";

interface BreakdownTabProps {
  breakdowns: BreakdownReport[];
  assets: AssetReference[];
  usePilotPersonnel: boolean;
  busy: boolean;
  onCreateBreakdown: (input: CreateBreakdownInput, photo: File | null) => Promise<boolean>;
  onCreateWOFromBreakdown: (bd: BreakdownReport) => Promise<void>;
  onOpenLinkedWO: (woId: string) => void;
}

export function BreakdownTab({
  breakdowns,
  assets,
  usePilotPersonnel,
  busy,
  onCreateBreakdown,
  onCreateWOFromBreakdown,
  onOpenLinkedWO,
}: BreakdownTabProps) {
  const [modalOpen, setModalOpen] = useState(false);
  const [onlyK3, setOnlyK3] = useState(false);

  // Form state
  const [selectedAssetId, setSelectedAssetId] = useState<string>("");
  const effectiveAssetId = assets.some((a) => a.id === selectedAssetId)
    ? selectedAssetId
    : (assets[0]?.id ?? "");
  const [workRequestRef, setWorkRequestRef] = useState("");
  const [symptom, setSymptom] = useState("");
  const [problemCategory, setProblemCategory] = useState("Mekanikal");
  const [operatingCondition, setOperatingCondition] =
    useState<OperatingCondition>("STOPPED");
  const [impactDescription, setImpactDescription] = useState("");
  const [priority, setPriority] = useState<WorkOrderPriority>("HIGH");
  const [isSafetyHazard, setIsSafetyHazard] = useState(false);
  const [occurredAtLocal, setOccurredAtLocal] = useState(() =>
    toLocalDateTimeInputValue(new Date().toISOString())
  );
  const [reportedBy, setReportedBy] = useState(PILOT_PERSONNEL[0].id);
  const [formError, setFormError] = useState<string | null>(null);
  const [beforePhoto, setBeforePhoto] = useState<File | null>(null);

  useEffect(() => {
    if (!modalOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setModalOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [modalOpen]);

  const k3Count = breakdowns.filter((b) => b.is_safety_hazard).length;
  const stoppedCount = breakdowns.filter(
    (b) => b.operating_condition === "STOPPED" && b.status !== "RESOLVED"
  ).length;
  const openCount = breakdowns.filter(
    (b) => b.status === "OPEN" || b.status === "IN_PROGRESS"
  ).length;

  const visibleBreakdowns = onlyK3
    ? breakdowns.filter((b) => b.is_safety_hazard)
    : breakdowns;

  const openModal = () => {
    setOccurredAtLocal(toLocalDateTimeInputValue(new Date().toISOString()));
    setFormError(null);
    setModalOpen(true);
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setFormError(null);
    if (!symptom.trim()) {
      setFormError("Gejala kerusakan (symptom) wajib diisi.");
      return;
    }

    const ok = await onCreateBreakdown({
      asset_id: effectiveAssetId,
      work_request_ref: workRequestRef.trim() || undefined,
      symptom: symptom.trim(),
      problem_category: problemCategory,
      operating_condition: operatingCondition,
      impact_description: impactDescription.trim() || undefined,
      priority: isSafetyHazard ? "EMERGENCY" : priority,
      is_safety_hazard: isSafetyHazard,
      occurred_at: localWibInputToIso(occurredAtLocal),
      reported_by: usePilotPersonnel ? reportedBy : undefined,
    }, beforePhoto);

    if (ok) {
      setModalOpen(false);
      setSymptom("");
      setWorkRequestRef("");
      setImpactDescription("");
      setIsSafetyHazard(false);
      setBeforePhoto(null);
    }
  };

  return (
    <div className="space-y-5">
      {/* Summary Strip */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <div className="bg-white border border-[var(--line-subtle)] rounded-xl p-4 shadow-xs">
          <p className="text-xs font-semibold text-[var(--muted)]">
            Laporan Breakdown Aktif
          </p>
          <p className="text-2xl font-bold font-mono-tabular mt-1 text-[var(--ink)]">
            {openCount}
          </p>
          <p className="text-[11px] text-[var(--muted-soft)] mt-0.5">
            Dari total {breakdowns.length} laporan tercatat
          </p>
        </div>

        <div className="bg-white border border-red-200 rounded-xl p-4 shadow-xs">
          <p className="text-xs font-semibold text-red-800">
            Kondisi Aset STOPPED
          </p>
          <p className="text-2xl font-bold font-mono-tabular mt-1 text-red-700">
            {stoppedCount}
          </p>
          <p className="text-[11px] text-red-700/80 mt-0.5">
            Downtime unplanned aktif berjalan
          </p>
        </div>

        <div className="bg-red-50/70 border border-red-300 rounded-xl p-4 shadow-xs flex items-center justify-between gap-3">
          <div>
            <p className="text-xs font-bold text-red-900">
              Eskalasi Bahaya K3
            </p>
            <p className="text-2xl font-bold font-mono-tabular mt-1 text-red-800">
              {k3Count}
            </p>
            <p className="text-[11px] text-red-800/80 mt-0.5">
              Otomatis catat waktu eskalasi K3
            </p>
          </div>
          <button
            type="button"
            onClick={() => setOnlyK3((v) => !v)}
            aria-pressed={onlyK3}
            className={`px-3 py-1.5 rounded-lg text-xs font-semibold border transition-colors ${
              onlyK3
                ? "bg-red-700 text-white border-red-800"
                : "bg-white text-red-800 border-red-300 hover:bg-red-100"
            }`}
          >
            {onlyK3 ? "Tampilkan Semua" : "Filter K3"}
          </button>
        </div>
      </div>

      {/* Action Header */}
      <div className="bg-white border border-[var(--line-subtle)] rounded-xl p-4 flex flex-wrap items-center justify-between gap-3 shadow-xs">
        <div>
          <h3 className="text-sm font-bold text-[var(--ink)]">
            Daftar Pelaporan Breakdown &amp; Eskalasi K3
          </h3>
          <p className="text-xs text-[var(--muted)] mt-0.5">
            Pencatatan waktu kejadian aktual (ALCOA Contemporaneous) terpisah
            dari waktu input sistem WIB.
          </p>
        </div>
        <button
          type="button"
          onClick={openModal}
          disabled={busy || assets.length === 0}
          title={assets.length === 0 ? "Tidak ada aset yang tersedia untuk dipilih." : undefined}
          className="px-4 py-2 rounded-lg text-xs font-bold bg-red-700 hover:bg-red-800 text-white shadow-xs transition-colors disabled:opacity-50"
        >
          + Laporkan Breakdown
        </button>
      </div>

      {/* Breakdown List */}
      <div className="space-y-3">
        {visibleBreakdowns.length === 0 ? (
          <div className="bg-white border border-[var(--line-subtle)] rounded-xl p-8 text-center text-xs text-slate-500">
            Belum ada laporan breakdown yang sesuai filter.
          </div>
        ) : (
          visibleBreakdowns.map((bd) => {
            const statusMeta =
              BREAKDOWN_STATUS_META[bd.status] ?? BREAKDOWN_STATUS_META.OPEN;
            return (
              <article
                key={bd.id}
                className={`rounded-xl border bg-white p-4 shadow-xs transition-colors ${
                  bd.is_safety_hazard
                    ? "border-red-300 ring-1 ring-red-200/70"
                    : "border-[var(--line-subtle)]"
                }`}
              >
                {bd.is_safety_hazard && (
                  <div className="mb-3 rounded-lg bg-red-50 border border-red-200 px-3 py-2 flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <K3HazardBadge escalatedAt={bd.k3_escalated_at} />
                      <span className="text-xs font-semibold text-red-900">
                        Potensi bahaya keselamatan kerja dilaporkan. Hubungi
                        Supervisor dan K3 sesuai prosedur; notifikasi otomatis belum tersedia.
                      </span>
                    </div>
                    <span className="text-[11px] font-mono-tabular text-red-800">
                      Waktu penandaan: {formatWIB(bd.k3_escalated_at)}
                    </span>
                  </div>
                )}

                <div className="flex flex-col lg:flex-row lg:items-start justify-between gap-3">
                  <div className="space-y-2 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-mono-tabular text-xs font-bold text-[#081c12]">
                        {bd.report_no}
                      </span>
                      <span
                        className={`text-[11px] font-semibold px-2 py-0.5 rounded border ${statusMeta.className}`}
                      >
                        {statusMeta.label}
                      </span>
                      <PriorityBadge priority={bd.priority} />
                      <OperatingConditionBadge
                        condition={bd.operating_condition}
                      />
                      {bd.work_request_ref && (
                        <span className="font-mono-tabular text-[11px] px-2 py-0.5 rounded bg-slate-100 text-slate-600">
                          Ref: {bd.work_request_ref}
                        </span>
                      )}
                    </div>

                    <div>
                      <p className="text-sm font-bold text-slate-900">
                        {bd.asset_code ?? bd.asset_id} —{" "}
                        {bd.asset_name ?? "Aset Engineering"}
                      </p>
                      <p className="text-xs text-slate-500">
                        {bd.area_name ?? "Site Pulogadung"} · Kategori:{" "}
                        {bd.problem_category ?? "Umum"}
                      </p>
                    </div>

                    <p className="text-xs text-slate-800 bg-slate-50 border border-slate-200 rounded-lg p-3">
                      <span className="font-semibold text-slate-900">
                        Gejala:{" "}
                      </span>
                      {bd.symptom}
                    </p>

                    {bd.impact_description && (
                      <p className="text-xs text-slate-600">
                        <span className="font-semibold">Dampak Operasi:</span>{" "}
                        {bd.impact_description}
                      </p>
                    )}

                    <div className="flex flex-wrap gap-x-5 gap-y-1 text-[11px] text-slate-500 pt-1">
                      <span>
                        <strong>Pelapor:</strong>{" "}
                        {bd.reported_by_name ?? bd.reported_by}
                      </span>
                      <span className="font-mono-tabular">
                        <strong>Kejadian Aktual (ALCOA):</strong>{" "}
                        {formatWIB(bd.occurred_at)}
                      </span>
                      <span className="font-mono-tabular">
                        <strong>Input Sistem:</strong>{" "}
                        {formatWIB(bd.recorded_at)}
                      </span>
                    </div>
                  </div>

                  <div className="flex lg:flex-col items-end justify-end gap-2 shrink-0">
                    {bd.linked_wo_id ? (
                      <button
                        type="button"
                        onClick={() => onOpenLinkedWO(bd.linked_wo_id!)}
                        className="px-3 py-1.5 rounded-lg text-xs font-semibold bg-[#081c12] hover:bg-[#153c26] text-white transition-colors"
                      >
                        Buka {bd.linked_wo_number ?? "Work Order"} →
                      </button>
                    ) : (
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => void onCreateWOFromBreakdown(bd)}
                        className="px-3 py-1.5 rounded-lg text-xs font-semibold bg-[#15803d] hover:bg-[#166534] text-white transition-colors disabled:opacity-50"
                      >
                        + Buat WO Breakdown
                      </button>
                    )}
                  </div>
                </div>
                <BreakdownPhotoPanel reportId={bd.id} simulated={usePilotPersonnel} canAdd={bd.status !== "RESOLVED" && bd.status !== "CANCELLED"} />
              </article>
            );
          })
        )}
      </div>

      {/* Modal Laporkan Breakdown */}
      {modalOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/55 p-4"
          role="dialog"
          aria-modal="true"
          aria-labelledby="report-breakdown-title"
          onClick={(e) => {
            if (e.target === e.currentTarget) setModalOpen(false);
          }}
        >
          <div className="w-full max-w-xl max-h-[90vh] flex flex-col rounded-xl bg-white shadow-2xl border border-slate-200 overflow-hidden">
            <div className="bg-[#081c12] text-white px-5 py-3.5 flex items-center justify-between">
              <div>
                <h3 id="report-breakdown-title" className="text-sm font-bold">
                  Laporkan Breakdown Aset
                </h3>
                <p className="text-[11px] text-[#b9d8c8]">
                  Isi kondisi operasi, waktu kejadian aktual WIB, dan tandai
                  bahaya K3 bila diperlukan.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setModalOpen(false)}
                aria-label="Tutup modal laporkan breakdown"
                className="text-slate-300 hover:text-white text-sm font-bold px-2 py-1"
              >
                ✕
              </button>
            </div>

            <form
              onSubmit={handleSubmit}
              className="p-5 space-y-3.5 overflow-y-auto"
            >
              {formError && (
                <div
                  role="alert"
                  className="rounded-lg bg-red-50 border border-red-200 px-3 py-2 text-xs text-red-800 font-medium"
                >
                  {formError}
                </div>
              )}

              <div>
                <label
                  htmlFor="bd-asset"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  Aset / Mesin Terdampak *
                </label>
                <select
                  id="bd-asset"
                  value={effectiveAssetId}
                  onChange={(e) => setSelectedAssetId(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                >
                  {assets.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.asset_code} — {a.name} ({a.area_name})
                    </option>
                  ))}
                </select>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label
                    htmlFor="bd-occurred-at"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Waktu Kejadian Aktual (WIB) *
                  </label>
                  <input
                    id="bd-occurred-at"
                    type="datetime-local"
                    required
                    value={occurredAtLocal}
                    onChange={(e) => setOccurredAtLocal(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs font-mono-tabular"
                  />
                </div>
                <div>
                  <label
                    htmlFor="bd-reporter"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Dilaporkan Oleh
                  </label>
                  {usePilotPersonnel ? (
                    <select id="bd-reporter" value={reportedBy} onChange={(e) => setReportedBy(e.target.value)} className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs">
                      {PILOT_PERSONNEL.map((p) => <option key={p.id} value={p.id}>{p.full_name} ({p.employee_id})</option>)}
                    </select>
                  ) : (
                    <p id="bd-reporter" className="rounded-lg bg-slate-50 p-2 text-xs text-slate-700">Menggunakan akun yang sedang masuk.</p>
                  )}
                </div>
              </div>

              <div>
                <label
                  htmlFor="bd-symptom"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  Gejala / Deskripsi Kerusakan (Symptom) *
                </label>
                <textarea
                  id="bd-symptom"
                  rows={3}
                  required
                  value={symptom}
                  onChange={(e) => setSymptom(e.target.value)}
                  placeholder="Contoh: Motor utama trip MCB saat beban 70%, tercium bau panas dari panel kontrol..."
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                />
              </div>

              <div>
                <p className="block text-xs font-semibold text-slate-700 mb-1">Foto sebelum perbaikan (opsional)</p>
                <PhotoInput value={beforePhoto} onChange={setBeforePhoto} disabled={busy} />
              </div>

              <div>
                <span className="block text-xs font-semibold text-slate-700 mb-1.5">
                  Kondisi Operasi Aset *
                </span>
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                  {(
                    ["STOPPED", "LIMITED_OPERATION", "STILL_RUNNING"] as const
                  ).map((cond) => {
                    const meta = OPERATING_CONDITION_META[cond];
                    const selected = operatingCondition === cond;
                    return (
                      <button
                        key={cond}
                        type="button"
                        onClick={() => setOperatingCondition(cond)}
                        aria-pressed={selected}
                        className={`text-left rounded-lg border p-2.5 transition-all ${
                          selected
                            ? "border-[#153c26] bg-emerald-50/70 ring-1 ring-[#153c26]"
                            : "border-slate-200 bg-white hover:bg-slate-50"
                        }`}
                      >
                        <p className="text-[11px] font-bold text-slate-900">
                          {cond}
                        </p>
                        <p className="text-[10px] text-slate-600 mt-0.5">
                          {meta.description}
                        </p>
                      </button>
                    );
                  })}
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <div>
                  <label
                    htmlFor="bd-priority"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Prioritas
                  </label>
                  <select
                    id="bd-priority"
                    value={isSafetyHazard ? "EMERGENCY" : priority}
                    disabled={isSafetyHazard}
                    onChange={(e) =>
                      setPriority(e.target.value as WorkOrderPriority)
                    }
                    className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                  >
                    <option value="EMERGENCY">EMERGENCY</option>
                    <option value="HIGH">HIGH</option>
                    <option value="MEDIUM">MEDIUM</option>
                    <option value="LOW">LOW</option>
                  </select>
                </div>
                <div>
                  <label
                    htmlFor="bd-category"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    Kategori Masalah
                  </label>
                  <select
                    id="bd-category"
                    value={problemCategory}
                    onChange={(e) => setProblemCategory(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                  >
                    <option value="Mekanikal">Mekanikal</option>
                    <option value="Elektrikal / Pemanas">
                      Elektrikal / Pemanas
                    </option>
                    <option value="Instrumentasi & Kontrol">
                      Instrumentasi &amp; Kontrol
                    </option>
                    <option value="Utility / HVAC">Utility / HVAC</option>
                    <option value="Fasilitas Gedung">Fasilitas Gedung</option>
                  </select>
                </div>
                <div>
                  <label
                    htmlFor="bd-wr-ref"
                    className="block text-xs font-semibold text-slate-700 mb-1"
                  >
                    No. Work Request
                  </label>
                  <input
                    id="bd-wr-ref"
                    type="text"
                    value={workRequestRef}
                    onChange={(e) => setWorkRequestRef(e.target.value)}
                    placeholder="WR-PRD-..."
                    className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                  />
                </div>
              </div>

              <div>
                <label
                  htmlFor="bd-impact"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  Dampak ke Produksi / Kualitas GMP
                </label>
                <input
                  id="bd-impact"
                  type="text"
                  value={impactDescription}
                  onChange={(e) => setImpactDescription(e.target.value)}
                  placeholder="Contoh: Batch pengemasan tertunda, perlu pembersihan line..."
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                />
              </div>

              {/* Toggle Bahaya K3 */}
              <div
                className={`rounded-xl border p-3.5 transition-colors ${
                  isSafetyHazard
                    ? "bg-red-50 border-red-400"
                    : "bg-slate-50 border-slate-200"
                }`}
              >
                <label className="flex items-start gap-3 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={isSafetyHazard}
                    onChange={(e) => setIsSafetyHazard(e.target.checked)}
                    className="mt-0.5 h-4 w-4 rounded border-red-400 accent-red-600"
                  />
                  <div className="flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-xs font-bold text-slate-900">
                        Terdapat Potensi Bahaya K3 / Keselamatan Kerja
                      </span>
                      {isSafetyHazard && <K3HazardBadge />}
                    </div>
                    <p className="text-[11px] text-slate-600 mt-0.5">
                      Mengaktifkan opsi ini akan otomatis menaikkan prioritas ke{" "}
                      <strong>EMERGENCY</strong>. Hubungi Supervisor dan K3 sesuai prosedur;
                      notifikasi otomatis belum tersedia.
                    </p>
                  </div>
                </label>
              </div>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setModalOpen(false)}
                  className="px-3.5 py-2 rounded-lg text-xs font-semibold border border-slate-300 text-slate-700 hover:bg-slate-50"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={busy || !effectiveAssetId}
                  className="px-4 py-2 rounded-lg text-xs font-bold bg-red-700 hover:bg-red-800 text-white disabled:opacity-50"
                >
                  Kirim Laporan Breakdown
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
