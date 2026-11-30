"use client";

import Link from "next/link";
import {
  ASSET_STATUS_META,
  EmptyStatePanel,
  IconArrowRight,
  IconBoxes,
  IconWrench,
  WO_STATUS_META,
} from "./DashboardPrimitives";
import { SectionStatusBanner } from "./SectionStatusBanner";
import type { DashboardOverviewData, SectionState } from "./types";
import { formatNumericOnly } from "./types";

interface WorkOrderSummaryProps {
  state: SectionState<DashboardOverviewData>;
  onRetry?: () => void;
}

export function WorkOrderSummary({ state, onRetry }: WorkOrderSummaryProps) {
  const woItems = state.data?.work_orders_by_status ?? [];
  const assetItems = state.data?.assets_by_status ?? [];
  const isLoading = state.status === "LOADING";
  const isUnavailableOrError =
    state.status === "ERROR" || state.status === "DATA_UNAVAILABLE";
  const hasConfirmedData = !isLoading && !isUnavailableOrError;

  const allWOCountsValid = woItems.every((item) => item.count !== null);
  const allAssetCountsValid = assetItems.every((item) => item.count !== null);

  const totalWOs =
    hasConfirmedData && allWOCountsValid
      ? woItems.reduce((sum, item) => sum + (item.count ?? 0), 0)
      : null;
  const totalAssets =
    hasConfirmedData && allAssetCountsValid
      ? assetItems.reduce((sum, item) => sum + (item.count ?? 0), 0)
      : null;

  return (
    <section
      id="ringkasan-operasional"
      aria-label="Ringkasan Status Aset dan Work Order"
      className="scroll-mt-4 bg-white border border-slate-200 rounded-xl shadow-2xs p-4 sm:p-5 space-y-4"
    >
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div className="flex items-start gap-2.5 min-w-0">
          <div className="w-8 h-8 rounded-lg bg-slate-100 text-slate-700 flex items-center justify-center shrink-0 mt-0.5">
            <IconWrench className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <h3 className="text-sm font-semibold text-slate-900">
              Distribusi Status Aset &amp; Work Order
            </h3>
            <p className="text-xs text-slate-500 mt-0.5">
              Sebaran kondisi mesin dan progres Work Order aktif beserta tautan
              drill-down operasional (URS 2.3).
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2 shrink-0">
          <Link
            href="/maintenance"
            className="h-8 px-3 text-xs font-medium rounded-lg border border-slate-300 bg-white text-slate-700 hover:bg-slate-50 hover:border-slate-400 transition-colors inline-flex items-center gap-1.5 whitespace-nowrap focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400 focus-visible:ring-offset-1"
          >
            <span>Daftar Work Order</span>
            <IconArrowRight className="w-3.5 h-3.5 text-slate-400 shrink-0" />
          </Link>
          <Link
            href="/assets"
            className="h-8 px-3 text-xs font-medium rounded-lg border border-slate-300 bg-white text-slate-700 hover:bg-slate-50 hover:border-slate-400 transition-colors inline-flex items-center gap-1.5 whitespace-nowrap focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400 focus-visible:ring-offset-1"
          >
            <span>Kartu Mesin</span>
            <IconArrowRight className="w-3.5 h-3.5 text-slate-400 shrink-0" />
          </Link>
        </div>
      </div>

      <SectionStatusBanner
        state={state}
        subject="ringkasan operasional"
        onRetry={onRetry}
      />

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {/* Column 1: Asset Status Distribution */}
        <div className="rounded-lg border border-slate-200/90 bg-slate-50/40 p-4 space-y-3">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <IconBoxes className="w-4 h-4 text-slate-600 shrink-0" />
              <h4 className="text-xs font-semibold text-slate-800">
                Status Kondisi Aset
              </h4>
            </div>
            <span className="text-[11px] font-medium text-slate-500 tabular-nums whitespace-nowrap">
              {isLoading
                ? "Memuat..."
                : totalAssets !== null
                ? `${formatNumericOnly(totalAssets)} aset`
                : "Data belum tersedia"}
            </span>
          </div>

          {isLoading ? (
            <div className="space-y-2.5">
              {[1, 2, 3].map((idx) => (
                <div
                  key={idx}
                  className="h-11 rounded-lg bg-slate-100 animate-pulse"
                />
              ))}
            </div>
          ) : isUnavailableOrError ? (
            <EmptyStatePanel
              compact
              icon={<IconBoxes className="w-4 h-4" />}
              badge="Data Tidak Tersedia"
              title="Distribusi status aset belum dapat dimuat"
              description="Status aset tidak ditampilkan sebagai 0 saat koneksi API bermasalah. Coba muat ulang setelah layanan tersedia."
            />
          ) : assetItems.length === 0 ? (
            <EmptyStatePanel
              compact
              icon={<IconBoxes className="w-4 h-4" />}
              badge="0 Catatan Aset"
              title="Belum ada aset terdaftar"
              description="Distribusi status aset (Aktif, Breakdown, Pemeliharaan, Standby) akan tampil otomatis setelah data aset dimasukkan melalui Modul 2."
            />
          ) : (
            <div className="space-y-2">
              {assetItems.map((item) => {
                const meta = ASSET_STATUS_META[item.status] ?? {
                  label: item.status,
                  badgeClass: "bg-slate-100 text-slate-700 border-slate-200",
                  barClass: "bg-slate-500",
                  dotClass: "bg-slate-400",
                };
                const count = item.count;
                const pct =
                  totalAssets !== null && totalAssets > 0 && count !== null
                    ? Math.round((count / totalAssets) * 100)
                    : 0;

                return (
                  <Link
                    key={item.status}
                    href={`/assets?status=${encodeURIComponent(item.status)}`}
                    className="block rounded-lg bg-white border border-slate-200 p-2.5 hover:border-slate-300 transition-colors space-y-1.5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span
                        className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md border text-[11px] font-medium ${meta.badgeClass}`}
                      >
                        <span
                          className={`w-1.5 h-1.5 rounded-full ${meta.dotClass}`}
                        />
                        {meta.label}
                      </span>
                      <span className="text-xs font-semibold text-slate-900 tabular-nums">
                        {count !== null ? formatNumericOnly(count) : "—"}
                        {count !== null && (
                          <>
                            {" "}
                            <span className="font-normal text-slate-500">
                              ({pct}%)
                            </span>
                          </>
                        )}
                      </span>
                    </div>
                    <div className="h-1.5 w-full rounded-full bg-slate-100 overflow-hidden">
                      <div
                        className={`h-full rounded-full ${meta.barClass}`}
                        style={{
                          width: `${
                            count !== null
                              ? Math.max(pct, count > 0 ? 3 : 0)
                              : 0
                          }%`,
                        }}
                      />
                    </div>
                  </Link>
                );
              })}
            </div>
          )}
        </div>

        {/* Column 2: Work Order Status Distribution */}
        <div className="rounded-lg border border-slate-200/90 bg-slate-50/40 p-4 space-y-3">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <IconWrench className="w-4 h-4 text-slate-600 shrink-0" />
              <h4 className="text-xs font-semibold text-slate-800">
                Status Work Order
              </h4>
            </div>
            <span className="text-[11px] font-medium text-slate-500 tabular-nums whitespace-nowrap">
              {isLoading
                ? "Memuat..."
                : totalWOs !== null
                ? `${formatNumericOnly(totalWOs)} WO`
                : "Data belum tersedia"}
            </span>
          </div>

          {isLoading ? (
            <div className="grid grid-cols-2 gap-2.5">
              {[1, 2, 3, 4].map((idx) => (
                <div
                  key={idx}
                  className="h-16 rounded-lg bg-slate-100 animate-pulse"
                />
              ))}
            </div>
          ) : isUnavailableOrError ? (
            <EmptyStatePanel
              compact
              icon={<IconWrench className="w-4 h-4" />}
              badge="Data Tidak Tersedia"
              title="Distribusi Work Order belum dapat dimuat"
              description="Status Work Order tidak ditampilkan sebagai 0 saat koneksi API bermasalah. Coba muat ulang setelah layanan tersedia."
            />
          ) : woItems.length === 0 ? (
            <EmptyStatePanel
              compact
              icon={<IconWrench className="w-4 h-4" />}
              badge="0 Work Order"
              title="Belum ada catatan Work Order"
              description="Distribusi Work Order per status (Open, In Progress, Waiting Part, Closed) akan muncul saat transaksi pemeliharaan tercatat di Modul 3."
            />
          ) : (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              {woItems.map((item) => {
                const meta = WO_STATUS_META[item.status] ?? {
                  label: item.status,
                  badgeClass: "bg-slate-100 text-slate-700 border-slate-200",
                  barClass: "bg-slate-500",
                  dotClass: "bg-slate-400",
                };
                const count = item.count;
                const pct =
                  totalWOs !== null && totalWOs > 0 && count !== null
                    ? Math.round((count / totalWOs) * 100)
                    : 0;

                return (
                  <Link
                    key={item.status}
                    href={`/maintenance?status=${encodeURIComponent(
                      item.status
                    )}`}
                    className="rounded-lg bg-white border border-slate-200 p-3 hover:border-slate-300 transition-colors flex flex-col justify-between gap-2 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span
                        className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md border text-[11px] font-medium ${meta.badgeClass}`}
                      >
                        <span
                          className={`w-1.5 h-1.5 rounded-full ${meta.dotClass}`}
                        />
                        {meta.label}
                      </span>
                    </div>
                    <div className="flex items-baseline justify-between gap-2">
                      <span className="text-lg font-bold text-slate-900 tabular-nums">
                        {count !== null ? formatNumericOnly(count) : "—"}
                        <span className="text-xs font-normal text-slate-500 ml-1">
                          WO
                        </span>
                      </span>
                      {count !== null && (
                        <span className="text-[11px] text-slate-500 tabular-nums">
                          {pct}%
                        </span>
                      )}
                    </div>
                  </Link>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </section>
  );
}
