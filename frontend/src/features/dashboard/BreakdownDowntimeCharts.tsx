"use client";

import { useState } from "react";
import {
  EmptyStatePanel,
  IconBarChart,
  IconInfo,
} from "./DashboardPrimitives";
import { SectionStatusBanner } from "./SectionStatusBanner";
import type {
  BreakdownDowntimeItem,
  DashboardBreakdownData,
  SectionState,
} from "./types";
import {
  DIVISION_DISPLAY_LABELS,
  formatNullableNumber,
  formatNumericOnly,
  getBreakdownItemKey,
} from "./types";

interface BreakdownDowntimeChartsProps {
  state: SectionState<DashboardBreakdownData>;
  onRetry?: () => void;
}

type LegendFilter = "ALL" | "WITH_DOWNTIME" | "MISSING_DOWNTIME";

export function BreakdownDowntimeCharts({
  state,
  onRetry,
}: BreakdownDowntimeChartsProps) {
  const [legendFilter, setLegendFilter] = useState<LegendFilter>("ALL");
  const [activeKey, setActiveKey] = useState<string | null>(null);

  const items: BreakdownDowntimeItem[] = state.data?.items ?? [];
  const isLoading = state.status === "LOADING";
  const isUnavailableOrError =
    state.status === "ERROR" || state.status === "DATA_UNAVAILABLE";
  const hasConfirmedData = !isLoading && !isUnavailableOrError;

  // Sort Pareto descending by incident_count then downtime_minutes for display clarity
  const sortedItems = [...items].sort((a, b) => {
    const incDiff = (b.incident_count ?? -1) - (a.incident_count ?? -1);
    if (incDiff !== 0) return incDiff;
    return (b.downtime_minutes ?? -1) - (a.downtime_minutes ?? -1);
  });

  const filteredItems = sortedItems.filter((item) => {
    const hasDowntime =
      item.downtime_minutes !== null &&
      item.downtime_minutes !== undefined &&
      !Number.isNaN(item.downtime_minutes);
    if (legendFilter === "WITH_DOWNTIME") return hasDowntime;
    if (legendFilter === "MISSING_DOWNTIME") return !hasDowntime;
    return true;
  });

  const totalIncidents = hasConfirmedData
    ? items.reduce((acc, item) => acc + (item.incident_count ?? 0), 0)
    : null;
  const allDowntimeValid =
    hasConfirmedData &&
    items.length > 0 &&
    items.every(
      (item) =>
        item.downtime_minutes !== null &&
        item.downtime_minutes !== undefined &&
        !Number.isNaN(item.downtime_minutes)
    );
  const totalDowntimeMinutes = allDowntimeValid
    ? items.reduce((acc, item) => acc + (item.downtime_minutes ?? 0), 0)
    : null;

  const maxMinutes = items.reduce((max, item) => {
    const val = item.downtime_minutes;
    return val !== null && val !== undefined && val > max ? val : max;
  }, 0);

  const uniqueAssets = hasConfirmedData
    ? new Set(items.map((item) => item.asset_code || item.label)).size
    : null;

  const cumulativeByKey = new Map<string, number>();
  if (totalIncidents !== null && totalIncidents > 0) {
    let running = 0;
    for (const item of sortedItems) {
      running += item.incident_count ?? 0;
      cumulativeByKey.set(
        getBreakdownItemKey(item),
        Math.round((running / totalIncidents) * 100)
      );
    }
  }

  return (
    <section
      id="breakdown-downtime"
      aria-label="Analisis Breakdown dan Downtime"
      className="scroll-mt-4 bg-white border border-slate-200 rounded-xl shadow-2xs p-4 sm:p-5 space-y-4"
    >
      {/* Header + Interactive Legend */}
      <div className="flex flex-col xl:flex-row xl:items-center xl:justify-between gap-3">
        <div className="flex items-start gap-2.5 min-w-0">
          <div className="w-8 h-8 rounded-lg bg-slate-100 text-slate-700 flex items-center justify-center shrink-0 mt-0.5">
            <IconBarChart className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <h3 className="text-sm font-semibold text-slate-900">
              Analisis Pareto Breakdown &amp; Downtime (URS 2.4)
            </h3>
            <p className="text-xs text-slate-500 mt-0.5">
              Peringkat aset berdasarkan frekuensi breakdown, durasi downtime
              (menit), dan persentase kumulatif Pareto.
            </p>
          </div>
        </div>

        <div
          role="group"
          aria-label="Filter Legenda Grafik Downtime"
          className="flex flex-wrap items-center gap-1.5 text-[11px] shrink-0"
        >
          <button
            type="button"
            onClick={() => setLegendFilter("ALL")}
            aria-pressed={legendFilter === "ALL"}
            className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md border whitespace-nowrap transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400 focus-visible:ring-offset-1 ${
              legendFilter === "ALL"
                ? "bg-slate-900 text-white border-slate-900 font-medium"
                : "bg-white text-slate-600 border-slate-200 hover:bg-slate-50"
            }`}
          >
            Semua ({hasConfirmedData ? items.length : "—"})
          </button>
          <button
            type="button"
            onClick={() =>
              setLegendFilter((prev) =>
                prev === "WITH_DOWNTIME" ? "ALL" : "WITH_DOWNTIME"
              )
            }
            aria-pressed={legendFilter === "WITH_DOWNTIME"}
            className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md border whitespace-nowrap transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400 focus-visible:ring-offset-1 ${
              legendFilter === "WITH_DOWNTIME"
                ? "bg-slate-900 text-white border-slate-900 font-medium"
                : "bg-white text-slate-600 border-slate-200 hover:bg-slate-50"
            }`}
          >
            <span className="inline-block w-2.5 h-2.5 rounded-xs bg-slate-800 border border-slate-700 shrink-0" />
            <span>Downtime Tersedia</span>
          </button>
          <button
            type="button"
            onClick={() =>
              setLegendFilter((prev) =>
                prev === "MISSING_DOWNTIME" ? "ALL" : "MISSING_DOWNTIME"
              )
            }
            aria-pressed={legendFilter === "MISSING_DOWNTIME"}
            className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md border whitespace-nowrap transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400 focus-visible:ring-offset-1 ${
              legendFilter === "MISSING_DOWNTIME"
                ? "bg-slate-900 text-white border-slate-900 font-medium"
                : "bg-white text-slate-600 border-slate-200 hover:bg-slate-50"
            }`}
          >
            <span className="inline-block w-2.5 h-2.5 rounded-xs border border-dashed border-slate-400 bg-slate-100 shrink-0" />
            <span>Downtime Belum Tersedia</span>
          </button>
        </div>
      </div>

      <SectionStatusBanner
        state={state}
        subject="breakdown & downtime"
        onRetry={onRetry}
      />

      {/* Summary Strip — strictly honors ALCOA (never displays 0 when API fails/unavailable) */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <div className="rounded-lg border border-slate-200 bg-slate-50/50 px-3.5 py-2.5">
          <p className="text-[11px] font-medium text-slate-500">
            Total Kejadian Breakdown
          </p>
          {isLoading ? (
            <div className="h-6 w-20 rounded bg-slate-200 animate-pulse mt-1" />
          ) : totalIncidents !== null ? (
            <p className="text-lg font-bold text-slate-900 tabular-nums mt-0.5">
              {formatNumericOnly(totalIncidents)}{" "}
              <span className="text-xs font-normal text-slate-500">
                kejadian
              </span>
            </p>
          ) : (
            <div className="flex items-center gap-2 mt-1">
              <span className="text-base font-semibold text-slate-300">—</span>
              <span className="text-[11px] font-medium text-slate-500">
                Data belum tersedia
              </span>
            </div>
          )}
        </div>

        <div className="rounded-lg border border-slate-200 bg-slate-50/50 px-3.5 py-2.5">
          <p className="text-[11px] font-medium text-slate-500">
            Total Durasi Downtime
          </p>
          {isLoading ? (
            <div className="h-6 w-24 rounded bg-slate-200 animate-pulse mt-1" />
          ) : totalDowntimeMinutes !== null ? (
            <p className="text-lg font-bold text-slate-900 tabular-nums mt-0.5">
              {formatNumericOnly(totalDowntimeMinutes)}{" "}
              <span className="text-xs font-normal text-slate-500">menit</span>
            </p>
          ) : (
            <div className="flex items-center gap-2 mt-1">
              <span className="text-base font-semibold text-slate-300">—</span>
              <span className="text-[11px] font-medium text-slate-500">
                {isUnavailableOrError
                  ? "Data belum tersedia"
                  : items.length === 0
                  ? "Belum ada catatan"
                  : "Sebagian timestamp belum lengkap"}
              </span>
            </div>
          )}
        </div>

        <div className="rounded-lg border border-slate-200 bg-slate-50/50 px-3.5 py-2.5">
          <p className="text-[11px] font-medium text-slate-500">
            Aset Terdampak
          </p>
          {isLoading ? (
            <div className="h-6 w-16 rounded bg-slate-200 animate-pulse mt-1" />
          ) : uniqueAssets !== null ? (
            <p className="text-lg font-bold text-slate-900 tabular-nums mt-0.5">
              {formatNumericOnly(uniqueAssets)}{" "}
              <span className="text-xs font-normal text-slate-500">aset</span>
            </p>
          ) : (
            <div className="flex items-center gap-2 mt-1">
              <span className="text-base font-semibold text-slate-300">—</span>
              <span className="text-[11px] font-medium text-slate-500">
                Data belum tersedia
              </span>
            </div>
          )}
        </div>
      </div>

      {/* Chart Area */}
      {isLoading ? (
        <div className="space-y-3 pt-1" aria-label="Memuat grafik breakdown">
          {[1, 2, 3, 4].map((idx) => (
            <div key={idx} className="space-y-1.5">
              <div className="flex justify-between">
                <div className="h-3.5 w-44 rounded bg-slate-200 animate-pulse" />
                <div className="h-3.5 w-28 rounded bg-slate-100 animate-pulse" />
              </div>
              <div className="h-4 w-full rounded bg-slate-100 animate-pulse" />
            </div>
          ))}
        </div>
      ) : isUnavailableOrError ? (
        <EmptyStatePanel
          compact
          icon={<IconBarChart className="w-4 h-4" />}
          badge="Data Tidak Tersedia"
          title="Grafik Pareto breakdown belum dapat dimuat"
          description="Gunakan tombol Coba Lagi pada pesan status di atas setelah layanan CMMS API kembali merespons."
        />
      ) : items.length === 0 ? (
        <EmptyStatePanel
          icon={<IconBarChart className="w-4 h-4" />}
          badge="0 Laporan Breakdown"
          title="Belum ada catatan breakdown atau downtime"
          description="Grafik Pareto frekuensi gangguan, durasi downtime (menit), dan persentase kumulatif akan tampil otomatis setelah laporan breakdown tercatat pada cakupan filter yang dipilih."
        />
      ) : filteredItems.length === 0 ? (
        <EmptyStatePanel
          compact
          icon={<IconBarChart className="w-4 h-4" />}
          title="Tidak ada item sesuai filter legenda"
          description="Pilih 'Semua' pada tombol legenda di kanan atas untuk menampilkan seluruh catatan breakdown."
        />
      ) : (
        <div className="space-y-3">
          {/* Axis Reference Header */}
          <div className="flex items-center justify-between text-[11px] text-slate-500 border-b border-slate-100 pb-1.5">
            <span>Aset / Grup Shift (Urutan Pareto)</span>
            <span>
              Skala sumbu downtime: 0 –{" "}
              {maxMinutes > 0 ? `${formatNumericOnly(maxMinutes)} menit` : "—"}
            </span>
          </div>

          <div
            className="space-y-2.5"
            role="list"
            aria-label="Grafik batang Pareto breakdown dan downtime"
          >
            {filteredItems.map((item, idx) => {
              const key = getBreakdownItemKey(item);
              const minutes = item.downtime_minutes;
              const isAvailable =
                minutes !== null &&
                minutes !== undefined &&
                !Number.isNaN(minutes);
              const widthPct =
                isAvailable && minutes > 0 && maxMinutes > 0
                  ? Math.max(2, Math.round((minutes / maxMinutes) * 100))
                  : 0;
              const cumulativePct = cumulativeByKey.get(key) ?? null;
              const sharePct =
                totalIncidents !== null &&
                totalIncidents > 0 &&
                item.incident_count !== null
                  ? Math.round((item.incident_count / totalIncidents) * 100)
                  : null;
              const isFocused = activeKey === key;

              return (
                <div
                  key={key}
                  role="listitem"
                  tabIndex={0}
                  onMouseEnter={() => setActiveKey(key)}
                  onMouseLeave={() => setActiveKey(null)}
                  onFocus={() => setActiveKey(key)}
                  onBlur={() => setActiveKey(null)}
                  className={`relative rounded-lg border p-2.5 transition-colors outline-none focus-visible:ring-2 focus-visible:ring-slate-400 ${
                    isFocused
                      ? "border-slate-300 bg-slate-50/80"
                      : "border-slate-100 bg-white hover:border-slate-200"
                  }`}
                >
                  <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-1 text-xs mb-1.5">
                    <div className="flex items-center gap-2 min-w-0">
                      <span className="w-5 h-5 rounded bg-slate-100 text-slate-600 text-[11px] font-semibold inline-flex items-center justify-center shrink-0 tabular-nums">
                        {idx + 1}
                      </span>
                      <span className="font-medium text-slate-900 truncate">
                        {item.label}
                      </span>
                      {item.asset_code && (
                        <span className="text-[11px] font-mono text-slate-500 bg-slate-100 px-1.5 py-0.2 rounded shrink-0">
                          {item.asset_code}
                        </span>
                      )}
                      {item.shift && (
                        <span className="text-[10px] text-slate-600 bg-slate-100 px-1.5 py-0.5 rounded shrink-0">
                          Shift {item.shift}
                        </span>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center gap-2 text-[11px] text-slate-600 tabular-nums shrink-0">
                      <span className="font-semibold text-slate-800">
                        {formatNullableNumber(item.incident_count, "kejadian")}
                      </span>
                      <span className="text-slate-300">·</span>
                      <span>
                        {isAvailable
                          ? formatNullableNumber(minutes, "menit")
                          : "Downtime belum tersedia"}
                      </span>
                      {cumulativePct !== null && (
                        <>
                          <span className="text-slate-300">·</span>
                          <span className="px-1.5 py-0.5 rounded bg-emerald-50 text-emerald-800 font-medium">
                            Kumulatif {cumulativePct}%
                          </span>
                        </>
                      )}
                    </div>
                  </div>

                  {isAvailable ? (
                    <div className="relative h-3 w-full rounded bg-slate-100 overflow-hidden">
                      <div
                        className="h-full rounded bg-slate-800 transition-all"
                        style={{ width: `${widthPct}%` }}
                      />
                    </div>
                  ) : (
                    <div
                      role="status"
                      className="h-5 rounded border border-dashed border-slate-300 bg-slate-50 px-2 flex items-center text-[11px] text-slate-500"
                    >
                      Durasi downtime belum tersedia (timestamp breakdown/WO
                      belum lengkap)
                    </div>
                  )}

                  {/* Interactive Hover / Focus Tooltip */}
                  {isFocused && (
                    <div
                      role="tooltip"
                      className="mt-2 rounded-md bg-slate-900 text-slate-100 px-3 py-2 text-[11px] flex flex-wrap items-center gap-x-4 gap-y-1 shadow-sm"
                    >
                      <span>
                        Divisi:{" "}
                        <strong className="text-white">
                          {item.division
                            ? DIVISION_DISPLAY_LABELS[item.division] ??
                              item.division
                            : "—"}
                        </strong>
                      </span>
                      <span>
                        Frekuensi:{" "}
                        <strong className="text-white">
                          {formatNullableNumber(
                            item.incident_count,
                            "kejadian"
                          )}
                          {sharePct !== null ? ` (${sharePct}%)` : ""}
                        </strong>
                      </span>
                      <span>
                        Downtime:{" "}
                        <strong className="text-white">
                          {formatNullableNumber(minutes, "menit")}
                        </strong>
                      </span>
                      {cumulativePct !== null && (
                        <span>
                          Pareto Kumulatif:{" "}
                          <strong className="text-emerald-300">
                            {cumulativePct}%
                          </strong>
                        </span>
                      )}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* Governance Footnote (Preserves Unresolved CANCELLED Business Decision) */}
      <div className="pt-2 border-t border-slate-100 flex items-start gap-2 text-[11px] text-slate-500">
        <IconInfo className="w-3.5 h-3.5 text-slate-400 shrink-0 mt-0.5" />
        <p className="leading-relaxed">
          Catatan tata kelola (P1-B): Perlakuan status breakdown{" "}
          <code className="text-slate-700">CANCELLED</code> pada Pareto dan
          agregasi downtime masih menunggu konfirmasi bisnis final; aturan query
          backend dipertahankan sesuai baseline saat ini.
        </p>
      </div>
    </section>
  );
}
