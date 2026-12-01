"use client";

import { useState } from "react";
import {
  EmptyStatePanel,
  IconInfo,
  IconPackage,
  IconWallet,
} from "./DashboardPrimitives";
import { SectionStatusBanner } from "./SectionStatusBanner";
import type {
  DashboardCostData,
  DashboardSparePartData,
  SectionState,
  SparePartTrendItem,
} from "./types";
import {
  DIVISION_DISPLAY_LABELS,
  formatNullableNumber,
  formatNumericOnly,
  getCostItemKey,
} from "./types";

interface CostAndSparePartChartsProps {
  costState: SectionState<DashboardCostData>;
  sparePartState: SectionState<DashboardSparePartData>;
  onRetryCost?: () => void;
  onRetrySparePart?: () => void;
}

function TrendMiniList({
  title,
  emptyLabel,
  items,
  isLoading,
  isUnavailableOrError,
}: {
  title: string;
  emptyLabel: string;
  items: SparePartTrendItem[];
  isLoading: boolean;
  isUnavailableOrError: boolean;
}) {
  const [hoveredPeriod, setHoveredPeriod] = useState<string | null>(null);
  const maxAbs = items.reduce((max, item) => {
    const val = item.net_warehouse_issue;
    if (val === null || val === undefined) return max;
    return Math.abs(val) > max ? Math.abs(val) : max;
  }, 0);

  return (
    <div className="rounded-lg border border-slate-200 bg-slate-50/40 p-3.5 space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-1">
        <p className="text-xs font-semibold text-slate-800 whitespace-nowrap">
          {title}
        </p>
        <span className="text-[10px] font-medium text-slate-500 whitespace-nowrap">
          transacted_at (WIB)
        </span>
      </div>

      {isLoading ? (
        <div className="space-y-2">
          {[1, 2, 3].map((i) => (
            <div key={i} className="h-5 rounded bg-slate-100 animate-pulse" />
          ))}
        </div>
      ) : isUnavailableOrError ? (
        <div className="rounded-md border border-dashed border-slate-200 bg-white/80 px-3 py-4 text-center">
          <p className="text-[11px] font-medium text-slate-600">
            Data tren belum tersedia
          </p>
          <p className="text-[11px] text-slate-400 mt-0.5">
            Muat ulang setelah koneksi API pulih.
          </p>
        </div>
      ) : items.length === 0 ? (
        <div className="rounded-md border border-dashed border-slate-200 bg-white/80 px-3 py-4 text-center">
          <p className="text-[11px] font-medium text-slate-600">{emptyLabel}</p>
          <p className="text-[11px] text-slate-400 mt-0.5">
            Otomatis terisi saat transaksi ISSUE / RETURN tercatat.
          </p>
        </div>
      ) : (
        <div className="space-y-2">
          {items.map((t) => {
            const val = t.net_warehouse_issue;
            const hasVal = val !== null && val !== undefined && !Number.isNaN(val);
            const widthPct =
              hasVal && maxAbs > 0
                ? Math.max(4, Math.round((Math.abs(val) / maxAbs) * 100))
                : 0;
            const isNegative = hasVal && val < 0;
            const isHovered = hoveredPeriod === t.period_label;

            return (
              <div
                key={t.period_label}
                tabIndex={0}
                onMouseEnter={() => setHoveredPeriod(t.period_label)}
                onMouseLeave={() => setHoveredPeriod(null)}
                onFocus={() => setHoveredPeriod(t.period_label)}
                onBlur={() => setHoveredPeriod(null)}
                className="space-y-1 rounded p-1 -mx-1 hover:bg-white transition-colors outline-none focus-visible:ring-2 focus-visible:ring-slate-400"
              >
                <div className="flex items-center justify-between text-xs tabular-nums">
                  <span className="font-medium text-slate-700">
                    {t.period_label}
                  </span>
                  <span
                    className={`font-semibold ${
                      isNegative ? "text-amber-700" : "text-slate-900"
                    }`}
                  >
                    {formatNullableNumber(val)}
                  </span>
                </div>
                {hasVal && (
                  <div className="h-1.5 w-full rounded-full bg-slate-200/80 overflow-hidden">
                    <div
                      className={`h-full rounded-full ${
                        isNegative ? "bg-amber-500" : "bg-emerald-600"
                      }`}
                      style={{ width: `${widthPct}%` }}
                    />
                  </div>
                )}
                {isHovered && hasVal && (
                  <p className="text-[10px] text-slate-500">
                    Periode {t.period_label}: Net Warehouse Issue{" "}
                    {formatNumericOnly(val)}
                    {isNegative
                      ? " (retur melebihi pengeluaran pada periode ini)"
                      : ""}
                  </p>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

export function CostAndSparePartCharts({
  costState,
  sparePartState,
  onRetryCost,
  onRetrySparePart,
}: CostAndSparePartChartsProps) {
  const costSummary = costState.data?.summary;
  const costItems = costState.data?.items ?? [];
  const costLoading = costState.status === "LOADING";
  const costUnavailableOrError =
    costState.status === "ERROR" || costState.status === "DATA_UNAVAILABLE";
  const currency = costSummary?.currency?.trim() || null;

  const sparePartSummary = sparePartState.data?.summary;
  const sparePartMonthlyTrends = sparePartState.data?.monthly_trends ?? [];
  const sparePartYearlyTrends = sparePartState.data?.yearly_trends ?? [];
  const sparePartItems = sparePartState.data?.items ?? [];
  const sparePartLoading = sparePartState.status === "LOADING";
  const sparePartUnavailableOrError =
    sparePartState.status === "ERROR" ||
    sparePartState.status === "DATA_UNAVAILABLE";

  const costCards = [
    {
      id: "budget",
      label: "Anggaran Pemeliharaan (Budget)",
      value: costSummary?.budget_amount,
      unavailableNote: costUnavailableOrError
        ? "Gagal memuat data anggaran dari backend"
        : "Belum ada pagu anggaran pada cakupan ini",
      emphasis: true,
    },
    {
      id: "planned",
      label: "Planned Maintenance Cost",
      value: costSummary?.planned_cost,
      unavailableNote: "Formula biaya aktual menunggu persetujuan",
      emphasis: false,
    },
    {
      id: "unplanned",
      label: "Unplanned Maintenance Cost",
      value: costSummary?.unplanned_cost,
      unavailableNote: "Formula biaya aktual menunggu persetujuan",
      emphasis: false,
    },
    {
      id: "breakdown",
      label: "Breakdown Cost",
      value: costSummary?.breakdown_cost,
      unavailableNote: "Formula biaya aktual menunggu persetujuan",
      emphasis: false,
    },
  ];

  const totalNetIssue = sparePartSummary?.total_net_warehouse_issue;
  const hasTotalNetIssue =
    !sparePartUnavailableOrError &&
    totalNetIssue !== null &&
    totalNetIssue !== undefined &&
    !Number.isNaN(totalNetIssue);

  return (
    <div
      id="biaya-dan-sparepart"
      className="scroll-mt-4 grid grid-cols-1 xl:grid-cols-2 gap-4 items-start"
    >
      {/* Panel A: Maintenance Cost Analytics */}
      <section
        aria-label="Biaya Pemeliharaan dan Anggaran"
        className="bg-white border border-slate-200 rounded-xl shadow-2xs p-4 sm:p-5 space-y-4"
      >
        <div className="flex items-start justify-between gap-2.5">
          <div className="flex items-start gap-2.5 min-w-0">
            <div className="w-8 h-8 rounded-lg bg-slate-100 text-slate-700 flex items-center justify-center shrink-0 mt-0.5">
              <IconWallet className="w-4 h-4" />
            </div>
            <div className="min-w-0">
              <h3 className="text-sm font-semibold text-slate-900">
                Biaya Pemeliharaan vs Anggaran (URS 2.5, 2.9)
              </h3>
              <p className="text-xs text-slate-500 mt-0.5">
                Pemantauan pagu anggaran serta perbandingan biaya Planned,
                Unplanned, dan Breakdown.
              </p>
            </div>
          </div>
          {currency && (
            <span className="text-[11px] font-semibold px-2 py-0.5 rounded-md bg-slate-100 text-slate-700 border border-slate-200 shrink-0">
              {currency}
            </span>
          )}
        </div>

        <SectionStatusBanner
          state={costState}
          subject="biaya pemeliharaan"
          onRetry={onRetryCost}
        />

        {/* Cost KPI Grid */}
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          {costCards.map((card) => {
            const hasVal =
              !costLoading &&
              !costUnavailableOrError &&
              card.value !== null &&
              card.value !== undefined &&
              !Number.isNaN(card.value);

            return (
              <div
                key={card.id}
                className={`rounded-lg border p-3.5 flex flex-col justify-between gap-2 min-h-[100px] ${
                  card.emphasis
                    ? "border-slate-300 bg-slate-50/70"
                    : "border-slate-200 bg-white"
                }`}
              >
                <p className="text-xs font-medium text-slate-600">
                  {card.label}
                </p>

                {costLoading ? (
                  <div className="space-y-1.5">
                    <div className="h-6 w-28 rounded bg-slate-200 animate-pulse" />
                    <div className="h-3 w-36 rounded bg-slate-100 animate-pulse" />
                  </div>
                ) : hasVal ? (
                  <p className="text-lg font-bold text-slate-900 tabular-nums">
                    {currency ? `${currency} ` : ""}
                    {formatNumericOnly(card.value as number)}
                  </p>
                ) : (
                  <div className="space-y-1">
                    <div className="flex items-center gap-2">
                      <span
                        className="text-lg font-semibold text-slate-300 leading-none select-none"
                        aria-hidden="true"
                      >
                        —
                      </span>
                      <span className="inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-medium bg-slate-100 text-slate-600 border border-slate-200 whitespace-nowrap">
                        Data belum tersedia
                      </span>
                    </div>
                    <p className="text-[11px] text-slate-500">
                      {card.unavailableNote}
                    </p>
                  </div>
                )}
              </div>
            );
          })}
        </div>

        {/* Cost Period Breakdown */}
        {costLoading ? (
          <div className="space-y-2">
            {[1, 2, 3].map((i) => (
              <div key={i} className="h-9 rounded bg-slate-100 animate-pulse" />
            ))}
          </div>
        ) : costUnavailableOrError ? (
          <EmptyStatePanel
            compact
            icon={<IconWallet className="w-4 h-4" />}
            badge="Data Tidak Tersedia"
            title="Rincian biaya pemeliharaan belum dapat dimuat"
            description="Gunakan tombol Coba Lagi pada pesan status di atas setelah layanan CMMS API kembali merespons."
          />
        ) : costItems.length === 0 ? (
          <EmptyStatePanel
            compact
            icon={<IconWallet className="w-4 h-4" />}
            badge="0 Data Periode Biaya"
            title="Belum ada rincian anggaran atau tren biaya"
            description="Tabel anggaran per periode dan divisi akan tampil setelah data anggaran pemeliharaan dimasukkan. Alokasi biaya aktual tetap null hingga aturan bisnis disetujui."
          />
        ) : (
          <>
            {/* Desktop / Tablet Table */}
            <div className="hidden sm:block overflow-x-auto rounded-lg border border-slate-200">
              <table className="w-full text-xs text-left border-collapse">
                <thead className="bg-slate-50 border-b border-slate-200 text-slate-600">
                  <tr>
                    <th className="py-2.5 px-3 font-semibold">Periode</th>
                    <th className="py-2.5 px-3 font-semibold">Divisi</th>
                    <th className="py-2.5 px-3 font-semibold text-right">
                      Budget
                    </th>
                    <th className="py-2.5 px-3 font-semibold text-right">
                      Planned
                    </th>
                    <th className="py-2.5 px-3 font-semibold text-right">
                      Unplanned
                    </th>
                    <th className="py-2.5 px-3 font-semibold text-right">
                      Breakdown
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {costItems.map((row) => (
                    <tr
                      key={getCostItemKey(row)}
                      className="hover:bg-slate-50/70 transition-colors"
                    >
                      <td className="py-2.5 px-3 font-medium text-slate-900 tabular-nums">
                        {row.period_label}
                      </td>
                      <td className="py-2.5 px-3 text-slate-700">
                        {row.division
                          ? DIVISION_DISPLAY_LABELS[row.division] ??
                            row.division
                          : "—"}
                      </td>
                      <td className="py-2.5 px-3 text-right font-medium text-slate-900 tabular-nums">
                        {row.budget_amount !== null
                          ? formatNumericOnly(row.budget_amount)
                          : "—"}
                      </td>
                      <td className="py-2.5 px-3 text-right text-slate-500 tabular-nums">
                        {row.planned_cost !== null
                          ? formatNumericOnly(row.planned_cost)
                          : "—"}
                      </td>
                      <td className="py-2.5 px-3 text-right text-slate-500 tabular-nums">
                        {row.unplanned_cost !== null
                          ? formatNumericOnly(row.unplanned_cost)
                          : "—"}
                      </td>
                      <td className="py-2.5 px-3 text-right text-slate-500 tabular-nums">
                        {row.breakdown_cost !== null
                          ? formatNumericOnly(row.breakdown_cost)
                          : "—"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {/* Mobile Card List */}
            <div className="sm:hidden space-y-2.5">
              {costItems.map((row) => (
                <div
                  key={getCostItemKey(row)}
                  className="rounded-lg border border-slate-200 p-3 space-y-2 text-xs"
                >
                  <div className="flex items-center justify-between">
                    <span className="font-semibold text-slate-900 tabular-nums">
                      {row.period_label}
                    </span>
                    <span className="px-2 py-0.5 rounded bg-slate-100 text-slate-700 text-[11px]">
                      {row.division
                        ? DIVISION_DISPLAY_LABELS[row.division] ?? row.division
                        : "—"}
                    </span>
                  </div>
                  <div className="grid grid-cols-2 gap-1.5 text-[11px] pt-1 border-t border-slate-100">
                    <div>
                      <span className="text-slate-500">Budget:</span>{" "}
                      <span className="font-semibold text-slate-900 tabular-nums">
                        {formatNullableNumber(row.budget_amount)}
                      </span>
                    </div>
                    <div>
                      <span className="text-slate-500">Planned:</span>{" "}
                      <span className="text-slate-700 tabular-nums">
                        {row.planned_cost !== null
                          ? formatNumericOnly(row.planned_cost)
                          : "—"}
                      </span>
                    </div>
                    <div>
                      <span className="text-slate-500">Unplanned:</span>{" "}
                      <span className="text-slate-700 tabular-nums">
                        {row.unplanned_cost !== null
                          ? formatNumericOnly(row.unplanned_cost)
                          : "—"}
                      </span>
                    </div>
                    <div>
                      <span className="text-slate-500">Breakdown:</span>{" "}
                      <span className="text-slate-700 tabular-nums">
                        {row.breakdown_cost !== null
                          ? formatNumericOnly(row.breakdown_cost)
                          : "—"}
                      </span>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          </>
        )}
      </section>

      {/* Panel B: Spare Part Analytics — Net Warehouse Issue */}
      <section
        aria-label="Analisis Spare Part Net Warehouse Issue"
        className="bg-white border border-slate-200 rounded-xl shadow-2xs p-4 sm:p-5 space-y-4"
      >
        <div className="flex items-start gap-2.5">
          <div className="w-8 h-8 rounded-lg bg-slate-100 text-slate-700 flex items-center justify-center shrink-0 mt-0.5">
            <IconPackage className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <h3 className="text-sm font-semibold text-slate-900">
              Analisis Spare Part — Net Warehouse Issue (URS 2.6)
            </h3>
            <p className="text-xs text-slate-500 mt-0.5">
              Selisih transaksi gudang (Total ISSUE − Total RETURN) berdasarkan{" "}
              <code className="text-slate-700">transacted_at</code> serta status
              stok terhadap reorder point.
            </p>
          </div>
        </div>

        {/* Mandatory Approved Terminology Governance Notice */}
        <div
          role="note"
          className="rounded-lg border border-sky-200 bg-sky-50/70 px-3.5 py-2.5 text-xs text-sky-950 flex items-start gap-2"
        >
          <IconInfo className="w-4 h-4 text-sky-700 shrink-0 mt-0.5" />
          <p className="leading-relaxed">
            Net Warehouse Issue menunjukkan selisih transaksi ISSUE dan RETURN.
            Angka ini tidak merepresentasikan konsumsi aktual maupun stok aktual
            di ruang divisi.
          </p>
        </div>

        <SectionStatusBanner
          state={sparePartState}
          subject="analisis spare part"
          staleFallback="Data persediaan spare part belum terkini."
          onRetry={onRetrySparePart}
        />

        {/* Total Net Warehouse Issue Summary Card */}
        <div className="rounded-lg border border-slate-300 bg-slate-50/70 p-3.5 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
          <div>
            <p className="text-xs font-semibold text-slate-800">
              Total Net Warehouse Issue
            </p>
            <p className="text-[11px] text-slate-500 mt-0.5">
              Rumus: Total ISSUE Quantity − Total RETURN Quantity · Basis
              tanggal:{" "}
              <code className="text-slate-700">
                {sparePartSummary?.date_basis ?? "transacted_at"}
              </code>{" "}
              (WIB)
            </p>
          </div>

          {sparePartLoading ? (
            <div className="h-7 w-28 rounded bg-slate-200 animate-pulse" />
          ) : hasTotalNetIssue ? (
            <p className="text-xl font-bold text-slate-900 tabular-nums shrink-0">
              {formatNumericOnly(totalNetIssue as number)}
            </p>
          ) : (
            <div className="flex items-center gap-2 shrink-0">
              <span
                className="text-xl font-semibold text-slate-300 leading-none select-none"
                aria-hidden="true"
              >
                —
              </span>
              <span className="inline-flex items-center px-2 py-0.5 rounded text-[11px] font-medium bg-white text-slate-600 border border-slate-200 whitespace-nowrap">
                {sparePartUnavailableOrError
                  ? "Data belum tersedia"
                  : "Belum ada transaksi"}
              </span>
            </div>
          )}
        </div>

        {/* Monthly & Yearly Trends */}
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <TrendMiniList
            title="Tren Bulanan"
            emptyLabel="Belum ada tren bulanan"
            items={sparePartMonthlyTrends}
            isLoading={sparePartLoading}
            isUnavailableOrError={sparePartUnavailableOrError}
          />
          <TrendMiniList
            title="Tren Tahunan"
            emptyLabel="Belum ada tren tahunan"
            items={sparePartYearlyTrends}
            isLoading={sparePartLoading}
            isUnavailableOrError={sparePartUnavailableOrError}
          />
        </div>

        {/* Per-Item Breakdown */}
        {sparePartLoading ? (
          <div className="space-y-2">
            {[1, 2, 3].map((idx) => (
              <div
                key={idx}
                className="h-10 rounded bg-slate-100 animate-pulse"
              />
            ))}
          </div>
        ) : sparePartUnavailableOrError ? (
          <EmptyStatePanel
            compact
            icon={<IconPackage className="w-4 h-4" />}
            badge="Data Tidak Tersedia"
            title="Rincian spare part belum dapat dimuat"
            description="Gunakan tombol Coba Lagi pada pesan status di atas setelah layanan CMMS API kembali merespons."
          />
        ) : sparePartItems.length === 0 ? (
          <EmptyStatePanel
            compact
            icon={<IconPackage className="w-4 h-4" />}
            badge="0 Item Katalog Spare Part"
            title="Belum ada rincian per-item spare part"
            description="Daftar katalog spare part beserta Net Warehouse Issue, stok gudang, dan reorder point akan tampil setelah data spare part & transaksi WO tercatat."
          />
        ) : (
          <>
            {/* Desktop / Tablet Table */}
            <div className="hidden sm:block overflow-x-auto rounded-lg border border-slate-200">
              <table className="w-full text-xs text-left border-collapse">
                <thead className="bg-slate-50 border-b border-slate-200 text-slate-600">
                  <tr>
                    <th className="py-2.5 px-3 font-semibold">Part</th>
                    <th className="py-2.5 px-3 font-semibold text-right">
                      Net Warehouse Issue
                    </th>
                    <th className="py-2.5 px-3 font-semibold text-right">
                      Stok / ROP
                    </th>
                    <th className="py-2.5 px-3 font-semibold text-right">
                      Teoretis
                    </th>
                    <th className="py-2.5 px-3 font-semibold">Status</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {sparePartItems.map((item) => (
                    <tr
                      key={item.part_code}
                      className="hover:bg-slate-50/70 transition-colors"
                    >
                      <td className="py-2.5 px-3">
                        <p className="font-medium text-slate-900">
                          {item.part_name}
                        </p>
                        <p className="text-[11px] font-mono text-slate-500">
                          {item.part_code}
                        </p>
                      </td>
                      <td className="py-2.5 px-3 text-right font-semibold text-slate-900 tabular-nums">
                        {item.net_warehouse_issue_qty !== null
                          ? formatNullableNumber(
                              item.net_warehouse_issue_qty,
                              item.unit
                            )
                          : "—"}
                      </td>
                      <td className="py-2.5 px-3 text-right text-slate-700 tabular-nums">
                        {item.current_stock !== null
                          ? formatNumericOnly(item.current_stock)
                          : "—"}{" "}
                        /{" "}
                        {item.reorder_point !== null
                          ? formatNumericOnly(item.reorder_point)
                          : "—"}
                      </td>
                      <td className="py-2.5 px-3 text-right text-slate-500 tabular-nums">
                        {item.theoretical_qty !== null
                          ? formatNullableNumber(
                              item.theoretical_qty,
                              item.unit
                            )
                          : "—"}
                      </td>
                      <td className="py-2.5 px-3">
                        <span className="inline-block px-2 py-0.5 rounded-md border border-slate-200 bg-slate-100 text-slate-600 text-[10px] font-semibold">
                          {item.stockout_risk
                            ? "STOCKOUT_RISK"
                            : item.movement_category ?? "DATA_UNAVAILABLE"}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {/* Mobile Card List */}
            <div className="sm:hidden space-y-2.5">
              {sparePartItems.map((item) => (
                <div
                  key={item.part_code}
                  className="rounded-lg border border-slate-200 p-3 space-y-2 text-xs"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="font-semibold text-slate-900">
                        {item.part_name}
                      </p>
                      <p className="text-[11px] font-mono text-slate-500">
                        {item.part_code}
                      </p>
                    </div>
                    <span className="px-2 py-0.5 rounded bg-slate-100 text-slate-600 text-[10px] font-semibold shrink-0">
                      {item.stockout_risk
                        ? "STOCKOUT_RISK"
                        : item.movement_category ?? "DATA_UNAVAILABLE"}
                    </span>
                  </div>
                  <div className="grid grid-cols-2 gap-1.5 text-[11px] pt-1.5 border-t border-slate-100 tabular-nums">
                    <div>
                      <span className="text-slate-500">Net Issue:</span>{" "}
                      <span className="font-semibold text-slate-900">
                        {item.net_warehouse_issue_qty !== null
                          ? formatNullableNumber(
                              item.net_warehouse_issue_qty,
                              item.unit
                            )
                          : "—"}
                      </span>
                    </div>
                    <div>
                      <span className="text-slate-500">Stok / ROP:</span>{" "}
                      <span className="text-slate-700">
                        {item.current_stock !== null
                          ? formatNumericOnly(item.current_stock)
                          : "—"}{" "}
                        /{" "}
                        {item.reorder_point !== null
                          ? formatNumericOnly(item.reorder_point)
                          : "—"}
                      </span>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          </>
        )}
      </section>
    </div>
  );
}
