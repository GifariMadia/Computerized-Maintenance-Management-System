"use client";

import { useState } from "react";
import { IconFileText, IconInfo } from "./DashboardPrimitives";
import { getActiveFilterEntries, type DashboardFilters } from "./types";

interface FlexibleReportBuilderProps {
  filters: DashboardFilters;
}

type ExportFormat = "PDF" | "EXCEL" | "CSV";

const FORMAT_DETAILS: Record<
  ExportFormat,
  { title: string; subtitle: string }
> = {
  PDF: {
    title: "Laporan PDF",
    subtitle: "Format cetak & tanda tangan GxP (ALCOA)",
  },
  EXCEL: {
    title: "Workbook Excel (.xlsx)",
    subtitle: "Analitik multi-sheet & tabel mentah",
  },
  CSV: {
    title: "Data CSV",
    subtitle: "Ekstrak tabular untuk audit & BI",
  },
};

export function FlexibleReportBuilder({
  filters,
}: FlexibleReportBuilderProps) {
  const [selectedFormat, setSelectedFormat] = useState<ExportFormat | null>(
    null
  );

  const activeFilterEntries = getActiveFilterEntries(filters);

  return (
    <section
      id="pelaporan-ekspor"
      aria-label="Pelaporan Fleksibel dan Ekspor"
      className="scroll-mt-4 bg-white border border-slate-200 rounded-xl shadow-2xs p-4 sm:p-5 space-y-4"
    >
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2.5">
        <div className="flex items-start gap-2.5 min-w-0">
          <div className="w-8 h-8 rounded-lg bg-slate-100 text-slate-700 flex items-center justify-center shrink-0 mt-0.5">
            <IconFileText className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <h3 className="text-sm font-semibold text-slate-900">
              Pelaporan Fleksibel, Ekspor &amp; Shift Report (URS 5.1–5.5)
            </h3>
            <p className="text-xs text-slate-500 mt-0.5">
              Ekspor PDF, Excel, dan CSV mengikuti cakupan filter dashboard
              aktif dengan jejak revisi berversi (ALCOA+).
            </p>
          </div>
        </div>
        <span className="inline-flex items-center px-2.5 py-1 rounded-md bg-amber-50 text-amber-800 border border-amber-200 text-[11px] font-medium self-start sm:self-auto shrink-0 whitespace-nowrap">
          Menunggu Export Engine (Tahap Berikutnya)
        </span>
      </div>

      {/* Active Filter Scope Summary */}
      <div className="rounded-lg bg-slate-50/80 border border-slate-200 p-3.5 text-xs text-slate-700 space-y-2">
        <div className="flex items-center justify-between gap-2">
          <p className="font-semibold text-slate-800">
            Cakupan Filter Laporan ({activeFilterEntries.length} aktif)
          </p>
          <span className="text-[11px] text-slate-500">
            Sinkron dengan Filter Dashboard
          </span>
        </div>
        {activeFilterEntries.length === 0 ? (
          <p className="text-slate-500">
            Tidak ada filter aktif — laporan mencakup seluruh divisi &amp;
            periode sesuai hak akses pengguna.
          </p>
        ) : (
          <div className="flex flex-wrap gap-1.5">
            {activeFilterEntries.map((entry) => (
              <span
                key={entry.key}
                className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-md bg-white border border-slate-200 text-[11px]"
              >
                <span className="text-slate-500">{entry.label}:</span>
                <span className="font-semibold text-slate-900">
                  {entry.displayValue}
                </span>
              </span>
            ))}
          </div>
        )}
      </div>

      {/* Format Actions */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
        {(["PDF", "EXCEL", "CSV"] as ExportFormat[]).map((fmt) => {
          const isSelected = selectedFormat === fmt;
          const meta = FORMAT_DETAILS[fmt];
          return (
            <button
              key={fmt}
              type="button"
              onClick={() => setSelectedFormat(fmt)}
              aria-pressed={isSelected}
              className={`text-left rounded-lg border p-3 transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400 focus-visible:ring-offset-1 ${
                isSelected
                  ? "border-slate-400 bg-slate-100/80"
                  : "border-slate-200 bg-white hover:border-slate-300 hover:bg-slate-50"
              }`}
            >
              <div className="flex items-start justify-between gap-2">
                <span className="text-xs font-semibold text-slate-800 leading-snug">
                  {meta.title}
                </span>
                <span className="text-[10px] font-medium px-1.5 py-0.5 rounded bg-slate-100 text-slate-500 border border-slate-200 shrink-0 whitespace-nowrap">
                  Belum Aktif
                </span>
              </div>
              <p className="text-[11px] text-slate-500 mt-1">{meta.subtitle}</p>
            </button>
          );
        })}
      </div>

      {selectedFormat && (
        <div
          role="status"
          className="rounded-lg border border-amber-200 bg-amber-50/90 px-3.5 py-2.5 text-xs text-amber-900 flex items-start gap-2"
        >
          <IconInfo className="w-4 h-4 text-amber-700 shrink-0 mt-0.5" />
          <p className="leading-relaxed">
            Ekspor <span className="font-semibold">{selectedFormat}</span> belum
            dapat dijalankan pada sesi preview ini karena layanan backend export
            engine (URS 5.2–5.3) dijadwalkan pada tahap implementasi berikutnya.
            Parameter filter di atas sudah siap diteruskan ke endpoint ekspor.
          </p>
        </div>
      )}
    </section>
  );
}
