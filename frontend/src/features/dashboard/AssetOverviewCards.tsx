"use client";

import type { ReactNode } from "react";
import {
  IconAlertTriangle,
  IconBoxes,
  IconClock,
  IconShieldCheck,
} from "./DashboardPrimitives";
import { SectionStatusBanner } from "./SectionStatusBanner";
import type { DashboardOverviewData, SectionState } from "./types";
import { formatNumericOnly } from "./types";

interface AssetOverviewCardsProps {
  state: SectionState<DashboardOverviewData>;
  onRetry?: () => void;
}

interface KpiCardConfig {
  id: string;
  label: string;
  value: number | null | undefined;
  unit: string;
  icon: ReactNode;
  iconBgClass: string;
  zeroSubtext: string;
  positiveSubtext: string;
  unavailableSubtext: string;
}

export function AssetOverviewCards({
  state,
  onRetry,
}: AssetOverviewCardsProps) {
  const summary = state.data?.summary;

  const cards: KpiCardConfig[] = [
    {
      id: "total-assets",
      label: "Total Aset Terdaftar",
      value: summary?.total_assets,
      unit: "aset",
      icon: <IconBoxes className="w-4 h-4" />,
      iconBgClass: "bg-slate-100 text-slate-700",
      zeroSubtext: "Belum ada master aset pada cakupan filter ini",
      positiveSubtext: "Aset tercatat aktif pada basis data CMMS",
      unavailableSubtext: "Data master aset tidak dapat diambil saat ini",
    },
    {
      id: "open-breakdowns",
      label: "Breakdown Aktif",
      value: summary?.open_breakdowns,
      unit: "kejadian",
      icon: <IconAlertTriangle className="w-4 h-4" />,
      iconBgClass: "bg-amber-50 text-amber-700",
      zeroSubtext: "Tidak ada gangguan berstatus OPEN / IN_PROGRESS",
      positiveSubtext: "Laporan breakdown aktif membutuhkan penanganan",
      unavailableSubtext: "Data laporan breakdown belum dapat dimuat",
    },
    {
      id: "overdue-wo",
      label: "Work Order Terlambat",
      value: summary?.overdue_work_orders,
      unit: "WO",
      icon: <IconClock className="w-4 h-4" />,
      iconBgClass: "bg-rose-50 text-rose-700",
      zeroSubtext: "Seluruh Work Order sesuai jadwal target",
      positiveSubtext: "Work Order melewati batas waktu penyelesaian",
      unavailableSubtext:
        "Menunggu penetapan aturan batas keterlambatan (SLA) WO",
    },
    {
      id: "pm-compliance",
      label: "PM Compliance",
      value: summary?.pm_compliance_pct,
      unit: "%",
      icon: <IconShieldCheck className="w-4 h-4" />,
      iconBgClass: "bg-emerald-50 text-emerald-700",
      zeroSubtext: "Belum ada jadwal PM terselesaikan pada periode ini",
      positiveSubtext: "Persentase kepatuhan jadwal Preventive Maintenance",
      unavailableSubtext:
        "Formula perhitungan menunggu persetujuan Engineering Manager",
    },
  ];

  return (
    <section
      id="ringkasan-kpi"
      aria-label="Ringkasan KPI Operasional"
      className="scroll-mt-4 space-y-3"
    >
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-1">
        <div>
          <h3 className="text-sm font-semibold text-slate-900">
            Ringkasan Aset &amp; Operasional
          </h3>
          <p className="text-xs text-slate-500">
            Indikator utama kondisi aset, gangguan aktif, dan kepatuhan jadwal
            pemeliharaan (URS 2.3).
          </p>
        </div>
        <span className="text-[11px] font-medium text-slate-500 self-start sm:self-auto">
          ALCOA+: nilai <code className="text-slate-700">0</code> dibedakan
          dari data belum tersedia
        </span>
      </div>

      <SectionStatusBanner
        state={state}
        subject="ringkasan aset"
        staleFallback="Sinkronisasi data operasional tertunda. Menampilkan data sah terakhir."
        onRetry={onRetry}
      />

      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-3.5">
        {cards.map((card) => {
          const isLoading = state.status === "LOADING";
          const isAvailable =
            !isLoading &&
            card.value !== null &&
            card.value !== undefined &&
            !Number.isNaN(card.value);
          const numericVal = isAvailable ? (card.value as number) : null;
          const isAlertZeroOrPositive =
            card.id === "open-breakdowns" &&
            numericVal !== null &&
            numericVal > 0;

          return (
            <article
              key={card.id}
              className="bg-white border border-slate-200 rounded-xl shadow-2xs p-4 flex flex-col justify-between gap-3 min-h-[144px] hover:border-slate-300 transition-colors"
            >
              <div className="flex items-start justify-between gap-2">
                <span className="text-xs font-medium text-slate-600 leading-snug">
                  {card.label}
                </span>
                <div
                  className={`w-8 h-8 rounded-lg flex items-center justify-center shrink-0 ${card.iconBgClass}`}
                >
                  {card.icon}
                </div>
              </div>

              {isLoading ? (
                <div className="space-y-2 py-1" aria-label="Memuat metrik">
                  <div className="h-7 w-24 rounded-md bg-slate-200 animate-pulse" />
                  <div className="h-3 w-36 rounded bg-slate-100 animate-pulse" />
                </div>
              ) : isAvailable && numericVal !== null ? (
                <div className="space-y-1">
                  <div className="flex items-baseline gap-1.5">
                    <span
                      className={`text-2xl font-bold tracking-tight tabular-nums ${
                        isAlertZeroOrPositive
                          ? "text-rose-700"
                          : "text-slate-900"
                      }`}
                    >
                      {formatNumericOnly(numericVal)}
                    </span>
                    <span className="text-xs font-medium text-slate-500">
                      {card.unit}
                    </span>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <span
                      className={`inline-block w-1.5 h-1.5 rounded-full ${
                        isAlertZeroOrPositive
                          ? "bg-rose-500"
                          : "bg-emerald-500"
                      }`}
                    />
                    <span className="text-[11px] font-medium text-slate-600">
                      {numericVal === 0 ? "Terkonfirmasi (0)" : "Terkonfirmasi"}
                    </span>
                  </div>
                </div>
              ) : (
                <div className="space-y-1.5">
                  <div className="flex items-center gap-2">
                    <span
                      className="text-2xl font-semibold text-slate-300 leading-none select-none"
                      aria-hidden="true"
                    >
                      —
                    </span>
                    <span className="inline-flex items-center px-2 py-0.5 rounded-md text-[11px] font-medium bg-slate-100 text-slate-600 border border-slate-200">
                      Data belum tersedia
                    </span>
                  </div>
                </div>
              )}

              <p className="text-[11px] text-slate-500 leading-relaxed pt-2 border-t border-slate-100">
                {isLoading
                  ? "Mengambil ringkasan dari basis data..."
                  : isAvailable && numericVal !== null
                  ? numericVal === 0
                    ? card.zeroSubtext
                    : card.positiveSubtext
                  : card.unavailableSubtext}
              </p>
            </article>
          );
        })}
      </div>
    </section>
  );
}
