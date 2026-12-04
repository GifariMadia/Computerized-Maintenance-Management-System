"use client";

import { useMemo, useState, type FormEvent } from "react";
import { formatWIB } from "@/lib/api-client";
import {
  classifyInspectionValue,
  formatCurrencyIDR,
  type InspectionClassification,
  type InspectionTemplate,
  type ReconcileMaterialInput,
  type RequestMaterialInput,
  type SparePartItem,
  type SubmitInspectionReadingsInput,
  type WOMaterialTransaction,
  type WorkOrder,
} from "./maintenance-types";
import {
  ClassificationBadge,
  MaterialTxBadge,
  WorkOrderStatusBadge,
} from "./StatusBadges";

interface InspectionAndPartsTabProps {
  workOrders: WorkOrder[];
  templates: InspectionTemplate[];
  spareParts: SparePartItem[];
  materialTransactions: WOMaterialTransaction[];
  initialSelectedWoId?: string | null;
  busy: boolean;
  onSubmitInspection: (
    woId: string,
    input: SubmitInspectionReadingsInput
  ) => Promise<boolean>;
  onRequestMaterial: (
    woId: string,
    input: RequestMaterialInput
  ) => Promise<boolean>;
  onReconcileMaterial: (
    woId: string,
    input: ReconcileMaterialInput
  ) => Promise<boolean>;
}

interface ReadingDraft {
  param_name: string;
  unit: string;
  rawValue: string;
  notes: string;
}

function buildDraftsForTemplate(
  tpl?: InspectionTemplate | null
): ReadingDraft[] {
  if (!tpl) return [];
  return tpl.parameters.map((p) => ({
    param_name: p.param_name,
    unit: p.unit,
    rawValue: "",
    notes: "",
  }));
}

function formatParameterThresholds(
  spec: InspectionTemplate["parameters"][number]
): string {
  const parts: string[] = [];
  const hasMin = spec.normal_min !== undefined && spec.normal_min !== null;
  const hasMax = spec.normal_max !== undefined && spec.normal_max !== null;

  if (hasMin && hasMax) {
    parts.push(`Normal: ${spec.normal_min}–${spec.normal_max} ${spec.unit}`);
  } else if (hasMax) {
    parts.push(`Normal: ≤ ${spec.normal_max} ${spec.unit}`);
  } else if (hasMin) {
    parts.push(`Normal: ≥ ${spec.normal_min} ${spec.unit}`);
  }

  if (spec.warning_max !== undefined && spec.warning_max !== null) {
    parts.push(`Peringatan ≤ ${spec.warning_max}`);
  } else if (spec.warning_min !== undefined && spec.warning_min !== null) {
    parts.push(`Peringatan ≥ ${spec.warning_min}`);
  }

  const critUpper =
    spec.critical_max !== undefined && spec.critical_max !== null
      ? spec.critical_max
      : spec.critical_min !== undefined &&
          spec.critical_min !== null &&
          (!hasMax || spec.critical_min >= spec.normal_max!)
        ? spec.critical_min
        : null;

  const critLower =
    spec.critical_min !== undefined &&
    spec.critical_min !== null &&
    hasMin &&
    spec.critical_min <= spec.normal_min!
      ? spec.critical_min
      : null;

  if (critUpper !== null) {
    parts.push(`Kritis ≥ ${critUpper}`);
  }
  if (critLower !== null) {
    parts.push(`Kritis ≤ ${critLower}`);
  }

  return parts.join(" · ");
}

export function InspectionAndPartsTab({
  workOrders,
  templates,
  spareParts,
  materialTransactions,
  initialSelectedWoId,
  busy,
  onSubmitInspection,
  onRequestMaterial,
  onReconcileMaterial,
}: InspectionAndPartsTabProps) {
  const activeWorkOrders = useMemo(
    () => workOrders.filter((w) => w.status !== "CANCELLED"),
    [workOrders]
  );

  // ============================================================================
  // Panel A: Field Inspection State (URS 4.6–4.7)
  // ============================================================================
  const defaultInspectionWo =
    activeWorkOrders.find((w) => w.wo_type === "INSPECTION")?.id ??
    activeWorkOrders[0]?.id ??
    "";

  const [inspWoId, setInspWoId] = useState("");
  const [templateId, setTemplateId] = useState("");
  const [draft, setDraft] = useState<{ key: string; rows: ReadingDraft[] }>();
  const [inspError, setInspError] = useState<string | null>(null);

  const inspectionWo = activeWorkOrders.find((wo) => wo.id === inspWoId)
    ?? activeWorkOrders.find((wo) => wo.id === defaultInspectionWo);
  const attachedTemplateId = inspectionWo?.inspection_template_id;
  const selectedTemplate = useMemo(
    () => attachedTemplateId
      ? templates.find((t) => t.id === attachedTemplateId)
      : templates.find((t) => t.id === templateId) ?? templates[0],
    [templates, templateId, attachedTemplateId]
  );
  const draftKey = `${inspectionWo?.id ?? ""}:${selectedTemplate?.id ?? ""}`;
  const readingDrafts = draft?.key === draftKey ? draft.rows : buildDraftsForTemplate(selectedTemplate);

  const updateReading = (index: number, update: Partial<ReadingDraft>) => {
    setDraft({
      key: draftKey,
      rows: readingDrafts.map((row, i) => i === index ? { ...row, ...update } : row),
    });
  };

  // Live automatic classification preview for every parameter
  const liveEvaluatedReadings = useMemo(() => {
    if (!selectedTemplate) return [];
    return readingDrafts.map((draft, idx) => {
      const spec = selectedTemplate.parameters[idx];
      const numeric = Number(draft.rawValue);
      const valid = draft.rawValue.trim() !== "" && Number.isFinite(numeric);
      const classification: InspectionClassification =
        spec && valid ? classifyInspectionValue(numeric, spec) : "NORMAL";
      return {
        draft,
        spec,
        numeric,
        valid,
        classification,
      };
    });
  }, [readingDrafts, selectedTemplate]);

  const liveOverall: InspectionClassification = useMemo(() => {
    if (liveEvaluatedReadings.some((r) => r.classification === "KRITIS")) {
      return "KRITIS";
    }
    if (liveEvaluatedReadings.some((r) => r.classification === "PERINGATAN")) {
      return "PERINGATAN";
    }
    return "NORMAL";
  }, [liveEvaluatedReadings]);
  const readingsComplete = liveEvaluatedReadings.length > 0 && liveEvaluatedReadings.every((r) => r.valid);

  const handleInspectionSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setInspError(null);
    if (!inspectionWo) {
      setInspError("Pilih Work Order target inspeksi terlebih dahulu.");
      return;
    }
    if (!selectedTemplate) {
      setInspError("Template inspeksi untuk Work Order ini belum tersedia.");
      return;
    }
    if (!readingsComplete) {
      setInspError("Pastikan seluruh nilai pengukuran berupa angka valid.");
      return;
    }

    await onSubmitInspection(inspectionWo.id, {
      template_id: selectedTemplate.id,
      readings: liveEvaluatedReadings.map((r) => ({
        param_name: r.draft.param_name,
        unit: r.draft.unit,
        value: r.numeric,
        notes: r.draft.notes.trim() || undefined,
      })),
    });
  };

  // ============================================================================
  // Panel B: Spare Part Request & Reconcile State (URS 4.8–4.9)
  // ============================================================================
  const [partsWoId, setPartsWoId] = useState(
    initialSelectedWoId ??
      activeWorkOrders.find((w) => w.status === "WAITING_PART")?.id ??
      activeWorkOrders[0]?.id ??
      ""
  );
  const [txMode, setTxMode] = useState<"REQUEST" | "ISSUE" | "RETURN">(
    "REQUEST"
  );
  const [selectedPartId, setSelectedPartId] = useState(spareParts[0]?.id ?? "");
  const [partQty, setPartQty] = useState("1");
  const [markWaitingPart, setMarkWaitingPart] = useState(true);
  const [resumeWoOnIssue, setResumeWoOnIssue] = useState(true);
  const [externalTxNo, setExternalTxNo] = useState("");
  const [warehouseRef, setWarehouseRef] = useState("GDG-ENG-PGD");
  const [partError, setPartError] = useState<string | null>(null);

  const selectedPartsWo = useMemo(
    () => workOrders.find((w) => w.id === partsWoId) ?? null,
    [workOrders, partsWoId]
  );

  const selectedSparePart = useMemo(
    () => spareParts.find((p) => p.id === selectedPartId) ?? spareParts[0],
    [spareParts, selectedPartId]
  );

  const woMaterialLedger = useMemo(() => {
    if (!partsWoId) return materialTransactions;
    const woOwn = selectedPartsWo?.material_transactions ?? [];
    if (woOwn.length > 0) return woOwn;
    return materialTransactions.filter((t) => t.work_order_id === partsWoId);
  }, [partsWoId, selectedPartsWo, materialTransactions]);

  const netMaterialCost = useMemo(() => {
    return woMaterialLedger.reduce((acc, tx) => {
      if (tx.tx_type === "ISSUE") return acc + tx.quantity * tx.unit_cost_snapshot;
      if (tx.tx_type === "RETURN") return acc - tx.quantity * tx.unit_cost_snapshot;
      return acc;
    }, 0);
  }, [woMaterialLedger]);

  const handleMaterialSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setPartError(null);
    if (!partsWoId || !selectedSparePart) {
      setPartError("Pilih Work Order dan Spare Part terlebih dahulu.");
      return;
    }
    const qty = Number.parseFloat(partQty);
    if (Number.isNaN(qty) || qty <= 0) {
      setPartError("Kuantitas material harus lebih dari 0.");
      return;
    }

    if (txMode === "REQUEST") {
      const ok = await onRequestMaterial(partsWoId, {
        spare_part_id: selectedSparePart.id,
        part_code: selectedSparePart.part_code,
        quantity: qty,
        warehouse_ref: warehouseRef.trim() || undefined,
        external_tx_no: externalTxNo.trim() || undefined,
        mark_waiting_part: markWaitingPart,
      });
      if (ok) {
        setExternalTxNo("");
        setPartQty("1");
      }
      return;
    }

    if (!externalTxNo.trim()) {
      setPartError(
        "Nomor transaksi gudang (external_tx_no) wajib diisi untuk mencegah duplikasi biaya."
      );
      return;
    }

    const ok = await onReconcileMaterial(partsWoId, {
      spare_part_id: selectedSparePart.id,
      part_code: selectedSparePart.part_code,
      tx_type: txMode,
      quantity: qty,
      external_tx_no: externalTxNo.trim(),
      warehouse_ref: warehouseRef.trim() || undefined,
      unit_cost_snapshot: selectedSparePart.unit_cost,
      resume_work_order: txMode === "ISSUE" ? resumeWoOnIssue : false,
    });
    if (ok) {
      setExternalTxNo("");
      setPartQty("1");
    }
  };

  return (
    <div className="grid grid-cols-1 xl:grid-cols-2 gap-5 items-start">
      {/* ==================================================================== */}
      {/* PANEL A: Field Inspection Reading Entry (URS 4.6–4.7)                */}
      {/* ==================================================================== */}
      <section className="bg-white border border-[var(--line-subtle)] rounded-xl shadow-xs overflow-hidden">
        <div className="px-4 py-3.5 border-b border-[var(--line-subtle)] bg-[var(--surface-subtle)] flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="text-sm font-bold text-[var(--ink)]">
              Inspeksi Lapangan &amp; Klasifikasi Otomatis
            </h3>
            <p className="text-xs text-[var(--muted)]">
              Klasifikasi real-time <strong>NORMAL</strong>,{" "}
              <strong>PERINGATAN</strong>, dan <strong>KRITIS</strong> berbasis
              batas ambang template.
            </p>
          </div>
          {readingsComplete && <ClassificationBadge classification={liveOverall} />}
        </div>

        <form onSubmit={handleInspectionSubmit} className="p-4 space-y-4">
          {inspError && (
            <div
              role="alert"
              className="rounded-lg bg-red-50 border border-red-200 px-3 py-2 text-xs text-red-800 font-medium"
            >
              {inspError}
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label
                htmlFor="insp-wo"
                className="block text-xs font-semibold text-slate-700 mb-1"
              >
                Work Order Inspeksi Target *
              </label>
              <select
                id="insp-wo"
                value={inspectionWo?.id ?? ""}
                onChange={(e) => {
                  setInspWoId(e.target.value);
                  setDraft(undefined);
                  setInspError(null);
                }}
                className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
              >
                {activeWorkOrders.map((wo) => (
                  <option key={wo.id} value={wo.id}>
                    {wo.wo_number} ({wo.wo_type}) — {wo.asset_code}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label
                htmlFor="insp-tpl"
                className="block text-xs font-semibold text-slate-700 mb-1"
              >
                Template Standar Parameter
              </label>
              <select
                id="insp-tpl"
                value={selectedTemplate?.id ?? ""}
                disabled={Boolean(attachedTemplateId)}
                onChange={(e) => {
                  setTemplateId(e.target.value);
                  setDraft(undefined);
                  setInspError(null);
                }}
                className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
              >
                {!selectedTemplate && <option value="">Template tidak tersedia</option>}
                {templates.map((tpl) => (
                  <option key={tpl.id} value={tpl.id}>
                    {tpl.inspection_type} ({tpl.frequency})
                  </option>
                ))}
              </select>
            </div>
          </div>

          {/* Live Parameter Inputs */}
          <div className="space-y-2.5">
            {liveEvaluatedReadings.map(
              ({ draft, spec, classification, valid }, idx) => (
                <div
                  key={draft.param_name}
                  className={`rounded-xl border p-3.5 transition-colors ${
                    classification === "KRITIS"
                      ? "bg-red-50/70 border-red-300"
                      : classification === "PERINGATAN"
                        ? "bg-amber-50/70 border-amber-300"
                        : "bg-slate-50/60 border-slate-200"
                  }`}
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <p className="text-xs font-bold text-slate-900">
                        {draft.param_name}
                      </p>
                      {spec && (
                        <p className="text-[11px] text-slate-500 font-mono-tabular mt-0.5">
                          {formatParameterThresholds(spec)}
                        </p>
                      )}
                    </div>
                    {valid && <ClassificationBadge classification={classification} />}
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5 mt-2.5">
                    <div>
                      <label
                        htmlFor={`insp-val-${idx}`}
                        className="block text-[11px] font-semibold text-slate-600 mb-0.5"
                      >
                        Nilai Ukur ({draft.unit})
                      </label>
                      <input
                        id={`insp-val-${idx}`}
                        type="number"
                        step="any"
                        required
                        value={draft.rawValue}
                        onChange={(e) => updateReading(idx, { rawValue: e.target.value })}
                        className="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-mono-tabular font-semibold"
                      />
                    </div>
                    <div className="sm:col-span-2">
                      <label
                        htmlFor={`insp-note-${idx}`}
                        className="block text-[11px] font-semibold text-slate-600 mb-0.5"
                      >
                        Catatan Lapangan (Opsional)
                      </label>
                      <input
                        id={`insp-note-${idx}`}
                        type="text"
                        value={draft.notes}
                        onChange={(e) => updateReading(idx, { notes: e.target.value })}
                        placeholder="Observasi visual / kondisi beban mesin..."
                        className="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs"
                      />
                    </div>
                  </div>
                </div>
              )
            )}
          </div>

          {liveOverall !== "NORMAL" && (
            <div
              className={`rounded-lg border px-3 py-2.5 text-xs font-medium ${
                liveOverall === "KRITIS"
                  ? "bg-red-50 border-red-300 text-red-900"
                  : "bg-amber-50 border-amber-300 text-amber-950"
              }`}
            >
              {liveOverall === "KRITIS"
                ? "Temuan KRITIS terdeteksi! Sistem akan menandai temuan membutuhkan tindak lanjut segera."
                : "Temuan PERINGATAN terdeteksi. Disarankan pemantauan berkala atau penjadwalan tindakan korektif."}
            </div>
          )}

          <div className="flex items-center justify-between gap-2 pt-1">
            <span className="text-[11px] text-slate-500">
              Endpoint: <code>POST /api/v1/inspections/{`{wo_id}`}/readings</code>
            </span>
            <button
              type="submit"
              disabled={busy}
              className="px-4 py-2 rounded-lg text-xs font-bold bg-[#15803d] hover:bg-[#166534] text-white transition-colors disabled:opacity-50"
            >
              Simpan Hasil Inspeksi
            </button>
          </div>
        </form>
      </section>

      {/* ==================================================================== */}
      {/* PANEL B: WO Spare Part Request & Reconcile (URS 4.8–4.9)             */}
      {/* ==================================================================== */}
      <section className="bg-white border border-[var(--line-subtle)] rounded-xl shadow-xs overflow-hidden">
        <div className="px-4 py-3.5 border-b border-[var(--line-subtle)] bg-[var(--surface-subtle)] flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="text-sm font-bold text-[var(--ink)]">
              Spare Part WO: Request &amp; Rekonsiliasi
            </h3>
            <p className="text-xs text-[var(--muted)]">
              Pengajuan <code>REQUEST</code> (status{" "}
              <code>WAITING_PART</code>) serta rekonsiliasi <code>ISSUE</code> /{" "}
              <code>RETURN</code> anti duplikasi biaya.
            </p>
          </div>
          {selectedPartsWo && (
            <WorkOrderStatusBadge status={selectedPartsWo.status} />
          )}
        </div>

        <div className="p-4 space-y-4">
          {partError && (
            <div
              role="alert"
              className="rounded-lg bg-red-50 border border-red-200 px-3 py-2 text-xs text-red-800 font-medium"
            >
              {partError}
            </div>
          )}

          {/* WO Selector + Mode Switcher */}
          <div className="space-y-3">
            <div>
              <label
                htmlFor="sp-wo-select"
                className="block text-xs font-semibold text-slate-700 mb-1"
              >
                Work Order Target *
              </label>
              <select
                id="sp-wo-select"
                value={partsWoId}
                onChange={(e) => setPartsWoId(e.target.value)}
                className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
              >
                {activeWorkOrders.map((wo) => (
                  <option key={wo.id} value={wo.id}>
                    {wo.wo_number} · [{wo.status}] · {wo.asset_code} —{" "}
                    {wo.asset_name}
                  </option>
                ))}
              </select>
            </div>

            <div
              className="grid grid-cols-3 gap-1.5 p-1 bg-slate-100 rounded-lg"
              role="tablist"
              aria-label="Jenis transaksi spare part"
            >
              {(["REQUEST", "ISSUE", "RETURN"] as const).map((mode) => (
                <button
                  key={mode}
                  type="button"
                  role="tab"
                  aria-selected={txMode === mode}
                  onClick={() => {
                    setTxMode(mode);
                    setPartError(null);
                  }}
                  className={`py-1.5 px-2 rounded-md text-xs font-bold transition-colors ${
                    txMode === mode
                      ? "bg-[#081c12] text-[#b7e84d] shadow-xs"
                      : "text-slate-600 hover:text-slate-900"
                  }`}
                >
                  {mode === "REQUEST"
                    ? "1. REQUEST"
                    : mode === "ISSUE"
                      ? "2. ISSUE (Pakai)"
                      : "3. RETURN (Retur)"}
                </button>
              ))}
            </div>
          </div>

          <form onSubmit={handleMaterialSubmit} className="space-y-3">
            <div>
              <label
                htmlFor="sp-item-select"
                className="block text-xs font-semibold text-slate-700 mb-1"
              >
                Pilih Spare Part
              </label>
              {process.env.NEXT_PUBLIC_CMMS_QA_MODE === "true" && (
                <p className="mb-2 text-xs text-amber-800">
                  Data awal berasal dari laporan 4 Juni 2026; lokasi dari daftar terpisah. Angka dapat berubah karena transaksi uji dan bukan stok atau harga gudang terkini.
                </p>
              )}
              <select
                id="sp-item-select"
                value={selectedPartId}
                onChange={(e) => setSelectedPartId(e.target.value)}
                className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
              >
                {spareParts.map((sp) => (
                  <option key={sp.id} value={sp.id}>
                    {sp.part_code} — {sp.description} (Stok:{" "}
                    {sp.available_stock} {sp.unit} ·{" "}
                    {formatCurrencyIDR(sp.unit_cost)})
                  </option>
                ))}
              </select>
              {selectedSparePart && (
                <p className="text-[11px] text-slate-500 mt-1 flex flex-wrap justify-between gap-1">
                  <span>
                    Lokasi: <strong>{selectedSparePart.warehouse_loc}</strong> ·
                    Stok:{" "}
                    <strong
                      className={
                        selectedSparePart.reorder_point !== null &&
                        selectedSparePart.reorder_point !== undefined &&
                        selectedSparePart.available_stock <=
                          selectedSparePart.reorder_point
                          ? "text-amber-700"
                          : "text-emerald-700"
                      }
                    >
                      {selectedSparePart.available_stock}{" "}
                      {selectedSparePart.unit}
                    </strong>
                  </span>
                  <span className="font-mono-tabular">
                    {process.env.NEXT_PUBLIC_CMMS_QA_MODE === "true"
                      ? "Data pilot, bukan sinkronisasi langsung"
                      : `Sinkron: ${formatWIB(selectedSparePart.inventory_synced_at)}`}
                  </span>
                </p>
              )}
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
              <div>
                <label
                  htmlFor="sp-qty"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  Jumlah ({selectedSparePart?.unit ?? "PCS"}) *
                </label>
                <input
                  id="sp-qty"
                  type="number"
                  min={0.1}
                  step="any"
                  required
                  value={partQty}
                  onChange={(e) => setPartQty(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-mono-tabular"
                />
              </div>
              <div>
                <label
                  htmlFor="sp-ext-tx"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  No. Dokumen Gudang{" "}
                  {txMode === "REQUEST" ? "(Opsional)" : "(Wajib) *"}
                </label>
                <input
                  id="sp-ext-tx"
                  type="text"
                  required={txMode !== "REQUEST"}
                  value={externalTxNo}
                  onChange={(e) => setExternalTxNo(e.target.value)}
                  placeholder={
                    txMode === "REQUEST"
                      ? "REQ-ERP-..."
                      : txMode === "ISSUE"
                        ? "ISS-ERP-2026-..."
                        : "RET-ERP-2026-..."
                  }
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-mono-tabular"
                />
              </div>
              <div>
                <label
                  htmlFor="sp-wh-ref"
                  className="block text-xs font-semibold text-slate-700 mb-1"
                >
                  Kode Gudang
                </label>
                <input
                  id="sp-wh-ref"
                  type="text"
                  value={warehouseRef}
                  onChange={(e) => setWarehouseRef(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                />
              </div>
            </div>

            {txMode === "REQUEST" && (
              <label className="flex items-center gap-2 text-xs text-slate-700 bg-amber-50 border border-amber-200 rounded-lg px-3 py-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={markWaitingPart}
                  onChange={(e) => setMarkWaitingPart(e.target.checked)}
                  className="h-4 w-4 accent-amber-600"
                />
                <span>
                  Ubah status WO otomatis ke <strong>WAITING_PART</strong>{" "}
                  sambil menunggu serah terima gudang
                </span>
              </label>
            )}

            {txMode === "ISSUE" && (
              <label className="flex items-center gap-2 text-xs text-slate-700 bg-emerald-50 border border-emerald-200 rounded-lg px-3 py-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={resumeWoOnIssue}
                  onChange={(e) => setResumeWoOnIssue(e.target.checked)}
                  className="h-4 w-4 accent-emerald-700"
                />
                <span>
                  Aktifkan kembali WO dari <strong>WAITING_PART</strong> ke{" "}
                  <strong>IN_PROGRESS</strong> setelah part diterima
                </span>
              </label>
            )}

            <div className="flex justify-end">
              <button
                type="submit"
                disabled={busy}
                className="px-4 py-2 rounded-lg text-xs font-bold bg-[#15803d] hover:bg-[#166534] text-white transition-colors disabled:opacity-50"
              >
                {txMode === "REQUEST"
                  ? "Ajukan Permintaan Part"
                  : txMode === "ISSUE"
                    ? "Rekonsiliasi Pemakaian (ISSUE)"
                    : "Rekonsiliasi Pengembalian (RETURN)"}
              </button>
            </div>
          </form>

          {/* Material Transaction Ledger */}
          <div className="pt-3 border-t border-slate-200 space-y-2.5">
            <div className="flex items-center justify-between">
              <h4 className="text-xs font-bold text-slate-700 uppercase tracking-wide">
                Riwayat Transaksi Material WO ({woMaterialLedger.length})
              </h4>
              <span className="text-xs font-bold font-mono-tabular text-emerald-800">
                Netto: {formatCurrencyIDR(Math.max(0, netMaterialCost))}
              </span>
            </div>

            {woMaterialLedger.length === 0 ? (
              <p className="text-xs text-slate-500 bg-slate-50 border border-slate-200 rounded-lg p-3">
                Belum ada transaksi spare part tercatat pada Work Order ini.
              </p>
            ) : (
              <div className="space-y-2 max-h-60 overflow-y-auto pr-1">
                {woMaterialLedger.map((tx) => (
                  <div
                    key={tx.id}
                    className="rounded-lg border border-slate-200 bg-slate-50/70 p-2.5 flex flex-wrap items-center justify-between gap-2 text-xs"
                  >
                    <div>
                      <div className="flex flex-wrap items-center gap-1.5">
                        <MaterialTxBadge type={tx.tx_type} />
                        <span className="font-mono-tabular font-bold text-slate-900">
                          {tx.part_code ?? tx.spare_part_id}
                        </span>
                        {tx.external_tx_no && (
                          <span className="font-mono-tabular text-[11px] text-slate-500">
                            #{tx.external_tx_no}
                          </span>
                        )}
                      </div>
                      <p className="text-[11px] text-slate-600 mt-0.5">
                        {tx.part_description} ·{" "}
                        <strong className="font-mono-tabular">
                          {tx.quantity} {tx.unit ?? "PCS"}
                        </strong>{" "}
                        · {formatWIB(tx.transacted_at)}
                      </p>
                    </div>
                    <div className="text-right">
                      <p className="font-mono-tabular font-bold text-slate-900">
                        {tx.tx_type === "RETURN" ? "-" : ""}
                        {formatCurrencyIDR(tx.quantity * tx.unit_cost_snapshot)}
                      </p>
                      <p className="text-[10px] text-slate-500">
                        {tx.reconciled ? "Terrekonsiliasi" : "Pending Gudang"}
                      </p>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      </section>
    </div>
  );
}
