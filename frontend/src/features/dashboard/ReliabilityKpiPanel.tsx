"use client";

import {
  EmptyStatePanel,
  IconActivity,
  IconAlertTriangle,
  IconShieldCheck,
} from "./DashboardPrimitives";
import { SectionStatusBanner } from "./SectionStatusBanner";
import type { DashboardKpiData, KpiMetricItem, SectionState } from "./types";
import {
  formatDateWIB,
  formatNullableNumber,
  formatNumericOnly,
} from "./types";

interface ReliabilityKpiPanelProps {
  state: SectionState<DashboardKpiData>;
  onRetry?: () => void;
}

const PREFERRED_KPI_ORDER = ["MTBF", "MTTR", "PM_COMPLIANCE", "AVAILABILITY"];

function statusBadgeMeta(status: string): {
  label: string;
  className: string;
} {
  switch (status) {
    case "NORMAL":
      return {
        label: "NORMAL",
        className: "bg-emerald-50 text-emerald-800 border-emerald-200",
      };
    case "WARNING":
      return {
        label: "WARNING",
        className: "bg-amber-50 text-amber-800 border-amber-200",
      };
    case "CRITICAL":
      return {
        label: "CRITICAL",
        className: "bg-rose-50 text-rose-800 border-rose-200",
      };
    default:
      return {
        label: "DATA_UNAVAILABLE",
        className: "bg-slate-100 text-slate-600 border-slate-200",
      };
  }
}

function formatUnitDisplay(unit?: string | null): string {
  if (!unit) return "";
  if (unit.toLowerCase() === "hours") return "jam";
  return unit;
}

export function ReliabilityKpiPanel({
  state,
  onRetry,
}: ReliabilityKpiPanelProps) {
  const apiMetrics = state.data?.metrics ?? [];
  const isLoading = state.status === "LOADING";
  const isUnavailableOrError =
    state.status === "ERROR" || state.status === "DATA_UNAVAILABLE";

  // Preserve API-driven KPI list: render MTBF, MTTR, PM_COMPLIANCE, and AVAILABILITY only when provided by the API.
  const orderedMetrics: KpiMetricItem[] = [...apiMetrics].sort((a, b) => {
    const idxA = PREFERRED_KPI_ORDER.indexOf(a.code);
    const idxB = PREFERRED_KPI_ORDER.indexOf(b.code);
    const rankA = idxA === -1 ? 99 : idxA;
    const rankB = idxB === -1 ? 99 : idxB;
    if (rankA !== rankB) return rankA - rankB;
    return a.code.localeCompare(b.code);
  });

  const approvedCount = orderedMetrics.filter(
    (m) => m.definition_approved === true
  ).length;

  const gridColsClass =
    orderedMetrics.length >= 4
      ? "grid-cols-1 md:grid-cols-2 xl:grid-cols-4"
      : "grid-cols-1 md:grid-cols-2 xl:grid-cols-3";

  return (
    <section
      id="reliability-kpi"
      aria-label="Reliability KPIs"
      className="scroll-mt-4 bg-white border border-slate-200 rounded-xl shadow-2xs p-4 sm:p-5 space-y-4"
    >
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2.5">
        <div className="flex items-start gap-2.5 min-w-0">
          <div className="w-8 h-8 rounded-lg bg-slate-100 text-slate-700 flex items-center justify-center shrink-0 mt-0.5">
            <IconActivity className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <h3 className="text-sm font-semibold text-slate-900">
              Reliability KPIs &amp; Keterlacakan Versi (URS 2.4, 2.7)
            </h3>
            <p className="text-xs text-slate-500 mt-0.5">
              Indikator keandalan mesin disajikan langsung dari definisi KPI
              berversi dengan status persetujuan Engineering Manager.
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2 self-start sm:self-auto shrink-0">
          {!isLoading && orderedMetrics.length > 0 && (
            <span
              className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md border text-[11px] font-medium whitespace-nowrap ${
                approvedCount === orderedMetrics.length
                  ? "bg-emerald-50 text-emerald-800 border-emerald-200"
                  : "bg-amber-50 text-amber-800 border-amber-200"
              }`}
            >
              {approvedCount === orderedMetrics.length ? (
                <IconShieldCheck className="w-3.5 h-3.5 shrink-0" />
              ) : (
                <IconAlertTriangle className="w-3.5 h-3.5 shrink-0" />
              )}
              <span>
                {approvedCount}/{orderedMetrics.length} Definisi Disetujui EM
              </span>
            </span>
          )}
        </div>
      </div>

      <SectionStatusBanner
        state={state}
        subject="KPI keandalan"
        staleFallback="Data KPI belum terkini — menampilkan hasil perhitungan terakhir yang sah."
        onRetry={onRetry}
      />

      {isLoading ? (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3.5">
          {[1, 2, 3].map((idx) => (
            <div
              key={idx}
              className="rounded-xl border border-slate-200 p-4 space-y-3"
            >
              <div className="flex items-center justify-between gap-2">
                <div className="h-4 w-24 rounded bg-slate-200 animate-pulse" />
                <div className="h-5 w-24 rounded bg-slate-100 animate-pulse" />
              </div>
              <div className="h-7 w-28 rounded bg-slate-200 animate-pulse" />
              <div className="space-y-1.5 pt-2 border-t border-slate-100">
                <div className="h-3 w-full rounded bg-slate-100 animate-pulse" />
                <div className="h-3 w-3/4 rounded bg-slate-100 animate-pulse" />
                <div className="h-3 w-5/6 rounded bg-slate-100 animate-pulse" />
              </div>
            </div>
          ))}
        </div>
      ) : isUnavailableOrError ? (
        <EmptyStatePanel
          compact
          icon={<IconActivity className="w-4 h-4" />}
          badge="Data Tidak Tersedia"
          title="Definisi Reliability KPI belum dapat dimuat"
          description="Gunakan tombol Coba Lagi pada pesan status di atas setelah layanan CMMS API kembali merespons."
        />
      ) : orderedMetrics.length === 0 ? (
        <EmptyStatePanel
          icon={<IconActivity className="w-4 h-4" />}
          badge="Tidak Ada Definisi KPI Aktif"
          title="Tidak ada definisi KPI berlaku pada rentang tanggal yang dipilih"
          description="Sesuaikan filter tanggal akhir (minimal sesuai tanggal berlaku definisi KPI) atau reset filter untuk melihat definisi KPI aktif dari backend."
        />
      ) : (
        <div className={`grid ${gridColsClass} gap-3.5`}>
          {orderedMetrics.map((item) => {
            const isApproved = item.definition_approved === true;
            const effectiveStatus = isApproved
              ? item.status
              : "DATA_UNAVAILABLE";
            const badge = statusBadgeMeta(effectiveStatus);
            const hasNumericValue =
              isApproved &&
              item.value !== null &&
              item.value !== undefined &&
              !Number.isNaN(item.value);
            const displayUnit = formatUnitDisplay(item.unit);

            return (
              <article
                key={item.code}
                className="rounded-xl border border-slate-200 bg-slate-50/30 p-4 flex flex-col justify-between gap-3.5"
              >
                {/* Uniform Card Header: Code + Status Badge on Row 1, Description on Row 2 */}
                <div className="space-y-1">
                  <div className="flex items-center justify-between gap-2">
                    <p className="text-xs font-bold tracking-wide text-slate-900 truncate">
                      {item.code}
                    </p>
                    <span
                      className={`text-[10px] font-semibold px-2 py-0.5 rounded-md border shrink-0 whitespace-nowrap ${badge.className}`}
                    >
                      {badge.label}
                    </span>
                  </div>
                  <p className="text-[11px] text-slate-500 leading-snug">
                    {item.name ?? "Definisi KPI dari backend"}
                  </p>
                </div>

                {/* Primary Value */}
                <div>
                  {hasNumericValue ? (
                    <div className="flex items-baseline gap-1.5">
                      <span className="text-2xl font-bold text-slate-900 tracking-tight tabular-nums">
                        {formatNumericOnly(item.value as number)}
                      </span>
                      {displayUnit && (
                        <span className="text-xs font-medium text-slate-500">
                          {displayUnit}
                        </span>
                      )}
                    </div>
                  ) : (
                    <div className="space-y-1">
                      <div className="flex items-center gap-2">
                        <span
                          className="text-2xl font-semibold text-slate-300 leading-none select-none"
                          aria-hidden="true"
                        >
                          —
                        </span>
                        <span className="text-xs font-medium text-slate-600">
                          Data belum tersedia
                        </span>
                      </div>
                      <p className="text-[11px] text-slate-500 leading-relaxed">
                        {isApproved
                          ? "Belum ada data operasional memadai untuk menghitung nilai."
                          : "Nilai tidak dihitung sebelum formula & target disetujui EM."}
                      </p>
                    </div>
                  )}
                </div>

                {/* Governance & Version Metadata */}
                <div className="border-t border-slate-200/80 pt-3 space-y-1.5 text-[11px]">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-slate-500">
                      {isApproved ? "Target Resmi" : "Draft Target (Unapproved)"}
                    </span>
                    <span
                      className={`tabular-nums whitespace-nowrap shrink-0 ${
                        isApproved
                          ? "font-semibold text-slate-900"
                          : "font-medium text-slate-500 italic"
                      }`}
                    >
                      {item.target_value !== null &&
                      item.target_value !== undefined
                        ? formatNullableNumber(item.target_value, displayUnit)
                        : "Belum ditetapkan"}
                    </span>
                  </div>

                  {(item.warning_threshold !== null &&
                    item.warning_threshold !== undefined) ||
                  (item.critical_threshold !== null &&
                    item.critical_threshold !== undefined) ? (
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-slate-500">
                        {isApproved ? "Ambang Warn / Crit" : "Draft Warn / Crit"}
                      </span>
                      <span className="text-slate-500 tabular-nums whitespace-nowrap shrink-0">
                        {item.warning_threshold !== null &&
                        item.warning_threshold !== undefined
                          ? formatNumericOnly(item.warning_threshold)
                          : "—"}{" "}
                        /{" "}
                        {item.critical_threshold !== null &&
                        item.critical_threshold !== undefined
                          ? formatNumericOnly(item.critical_threshold)
                          : "—"}
                        {displayUnit ? ` ${displayUnit}` : ""}
                      </span>
                    </div>
                  ) : null}

                  <div className="flex items-center justify-between gap-2">
                    <span className="text-slate-500">Versi &amp; Berlaku</span>
                    <span className="font-medium text-slate-700 tabular-nums whitespace-nowrap shrink-0">
                      {item.version ? `v${item.version}` : "—"} ·{" "}
                      {formatDateWIB(item.effective_from)}
                    </span>
                  </div>

                  <div className="pt-1.5">
                    {isApproved ? (
                      <div className="inline-flex items-center gap-1.5 px-2 py-1 rounded-md bg-emerald-50 border border-emerald-200 text-emerald-800 font-medium w-full">
                        <IconShieldCheck className="w-3.5 h-3.5 shrink-0" />
                        <span className="truncate">
                          Disetujui
                          {item.approved_by ? ` (${item.approved_by})` : ""}
                        </span>
                      </div>
                    ) : (
                      <div className="inline-flex items-center gap-1.5 px-2 py-1 rounded-md bg-amber-50/90 border border-amber-200 text-amber-800 font-medium w-full">
                        <IconAlertTriangle className="w-3.5 h-3.5 shrink-0" />
                        <span>Menunggu persetujuan Engineering Manager</span>
                      </div>
                    )}
                  </div>
                </div>
              </article>
            );
          })}
        </div>
      )}
    </section>
  );
}
