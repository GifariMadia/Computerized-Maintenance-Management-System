"use client";

import { useState } from "react";
import type { DivisionCode, WorkOrderStatus } from "@/lib/types";
import {
  IconAlertTriangle,
  IconChevronDown,
  IconFilter,
  IconRefresh,
  IconX,
} from "./DashboardPrimitives";
import {
  getActiveFilterEntries,
  validateDateRange,
  type DashboardFilterOptions,
  type DashboardFilters,
  type WorkOrderType,
} from "./types";

interface DashboardFilterBarProps {
  filters: DashboardFilters;
  options?: DashboardFilterOptions;
  isRefreshing: boolean;
  dateRangeError?: string | null;
  onChange: (next: DashboardFilters) => void;
  onReset: () => void;
  onRefresh: () => void;
}

const DIVISION_OPTIONS: Array<{ value: DivisionCode; label: string }> = [
  { value: "MAINTENANCE", label: "Maintenance" },
  { value: "UTILITY", label: "Utility" },
  { value: "BUILDING", label: "Building Maintenance" },
  { value: "SPARE_PART", label: "Spare Part" },
];

const WO_STATUS_OPTIONS: Array<{ value: WorkOrderStatus; label: string }> = [
  { value: "OPEN", label: "Open" },
  { value: "IN_PROGRESS", label: "Sedang Dikerjakan" },
  { value: "WAITING_PART", label: "Menunggu Spare Part" },
  { value: "PENDING_VERIFICATION", label: "Menunggu Verifikasi" },
  { value: "REWORK", label: "Rework" },
  { value: "CLOSED", label: "Selesai (Closed)" },
  { value: "CANCELLED", label: "Dibatalkan" },
];

const WO_TYPE_OPTIONS: Array<{ value: WorkOrderType; label: string }> = [
  { value: "BREAKDOWN", label: "Breakdown" },
  { value: "PM", label: "Preventive Maintenance (PM)" },
  { value: "INSPECTION", label: "Inspeksi" },
  { value: "CORRECTIVE", label: "Corrective" },
];

export function DashboardFilterBar({
  filters,
  options,
  isRefreshing,
  dateRangeError,
  onChange,
  onReset,
  onRefresh,
}: DashboardFilterBarProps) {
  const [showAdvanced, setShowAdvanced] = useState(false);

  const updateField = <K extends keyof DashboardFilters>(
    key: K,
    value: DashboardFilters[K]
  ) => {
    onChange({ ...filters, [key]: value });
  };

  const dateError =
    dateRangeError ?? validateDateRange(filters.dateFrom, filters.dateTo);
  const dateInputBorder = dateError
    ? "border-rose-400 focus:border-rose-500 focus:ring-rose-200"
    : "border-slate-300 focus:border-slate-500 focus:ring-slate-200";

  const activeFilters = getActiveFilterEntries(filters);
  const hasActiveFilters = activeFilters.length > 0;

  const areas = options?.areas ?? [];
  const lines = options?.lines ?? [];
  const assetCategories = options?.assetCategories ?? [];
  const shifts = options?.shifts ?? [];
  const advancedAvailableCount = [areas, lines, assetCategories, shifts].filter(
    (list) => list.length > 0
  ).length;

  return (
    <section
      id="filter-bar"
      aria-label="Filter Dashboard"
      className="bg-white border border-slate-200 rounded-xl shadow-2xs p-4 sm:p-5 space-y-4"
    >
      {/* Top Toolbar Header */}
      <div className="flex flex-col lg:flex-row lg:items-center lg:justify-between gap-3">
        <div className="flex items-start gap-2.5 min-w-0">
          <div className="w-8 h-8 rounded-lg bg-slate-100 text-slate-700 flex items-center justify-center shrink-0 mt-0.5">
            <IconFilter className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-sm font-semibold text-slate-900">
                Filter Cakupan &amp; Periode
              </h3>
              {hasActiveFilters && (
                <span className="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-50 text-emerald-800 border border-emerald-200">
                  {activeFilters.length} filter aktif
                </span>
              )}
            </div>
            <p className="text-xs text-slate-500 mt-0.5">
              Seluruh panel diperbarui serentak berdasarkan cakupan divisi,
              periode WIB, dan kategori Work Order.
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2 shrink-0">
          <button
            type="button"
            onClick={() => setShowAdvanced((prev) => !prev)}
            aria-expanded={showAdvanced}
            aria-controls="advanced-dashboard-filters"
            className="h-9 px-3 text-xs font-medium rounded-lg border border-slate-200 bg-slate-50 text-slate-700 hover:bg-slate-100 transition-colors inline-flex items-center gap-1.5 whitespace-nowrap focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400 focus-visible:ring-offset-1"
          >
            <span>Filter Lanjutan</span>
            <span className="text-[10px] px-1.5 py-0.2 rounded bg-white border border-slate-200 text-slate-500">
              {advancedAvailableCount}/4
            </span>
            <IconChevronDown
              className={`w-3.5 h-3.5 text-slate-500 transition-transform ${
                showAdvanced ? "rotate-180" : ""
              }`}
            />
          </button>

          <button
            type="button"
            onClick={onReset}
            disabled={!hasActiveFilters}
            className="h-9 px-3 text-xs font-medium rounded-lg border border-slate-300 bg-white text-slate-700 hover:bg-slate-50 disabled:opacity-45 disabled:cursor-not-allowed transition-colors whitespace-nowrap focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400 focus-visible:ring-offset-1"
          >
            Reset Filter
          </button>

          <button
            type="button"
            onClick={onRefresh}
            disabled={isRefreshing || Boolean(dateError)}
            className="h-9 px-3.5 text-xs font-medium rounded-lg bg-slate-900 text-white hover:bg-slate-800 disabled:opacity-50 disabled:cursor-not-allowed transition-colors inline-flex items-center gap-1.5 whitespace-nowrap focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-500 focus-visible:ring-offset-1"
          >
            <IconRefresh
              className={`w-3.5 h-3.5 ${isRefreshing ? "animate-spin" : ""}`}
            />
            <span>{isRefreshing ? "Memuat..." : "Muat Ulang"}</span>
          </button>
        </div>
      </div>

      {dateError && (
        <div
          id="filter-date-error"
          role="alert"
          className="rounded-lg border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-800 flex items-center gap-2"
        >
          <IconAlertTriangle className="w-4 h-4 text-rose-600 shrink-0" />
          <span>{dateError}</span>
        </div>
      )}

      {/* Primary Working Filters (5 Equal-Height Controls) */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
        <div>
          <label
            htmlFor="filter-date-from"
            className="block text-xs font-medium text-slate-700 mb-1.5"
          >
            Tanggal Mulai (WIB)
          </label>
          <input
            id="filter-date-from"
            type="date"
            value={filters.dateFrom}
            aria-invalid={Boolean(dateError)}
            aria-describedby={dateError ? "filter-date-error" : undefined}
            onChange={(e) => updateField("dateFrom", e.target.value)}
            className={`w-full h-9 rounded-lg border px-2.5 text-xs text-slate-900 bg-white focus:outline-none focus:ring-2 transition-colors ${dateInputBorder}`}
          />
        </div>

        <div>
          <label
            htmlFor="filter-date-to"
            className="block text-xs font-medium text-slate-700 mb-1.5"
          >
            Tanggal Akhir (WIB)
          </label>
          <input
            id="filter-date-to"
            type="date"
            value={filters.dateTo}
            aria-invalid={Boolean(dateError)}
            aria-describedby={dateError ? "filter-date-error" : undefined}
            onChange={(e) => updateField("dateTo", e.target.value)}
            className={`w-full h-9 rounded-lg border px-2.5 text-xs text-slate-900 bg-white focus:outline-none focus:ring-2 transition-colors ${dateInputBorder}`}
          />
        </div>

        <div>
          <label
            htmlFor="filter-division"
            className="block text-xs font-medium text-slate-700 mb-1.5"
          >
            Divisi
          </label>
          <select
            id="filter-division"
            value={filters.division}
            onChange={(e) =>
              updateField("division", e.target.value as DivisionCode | "")
            }
            className={`w-full h-9 rounded-lg border px-2.5 text-xs text-slate-900 bg-white focus:outline-none focus:ring-2 focus:ring-slate-200 focus:border-slate-500 transition-colors ${
              filters.division
                ? "border-emerald-500 bg-emerald-50/30 font-medium"
                : "border-slate-300"
            }`}
          >
            <option value="">Semua Divisi</option>
            {(options?.divisions ?? DIVISION_OPTIONS).map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        </div>

        <div>
          <label
            htmlFor="filter-wo-type"
            className="block text-xs font-medium text-slate-700 mb-1.5"
          >
            Jenis Work Order
          </label>
          <select
            id="filter-wo-type"
            value={filters.woType}
            onChange={(e) =>
              updateField("woType", e.target.value as WorkOrderType | "")
            }
            className={`w-full h-9 rounded-lg border px-2.5 text-xs text-slate-900 bg-white focus:outline-none focus:ring-2 focus:ring-slate-200 focus:border-slate-500 transition-colors ${
              filters.woType
                ? "border-emerald-500 bg-emerald-50/30 font-medium"
                : "border-slate-300"
            }`}
          >
            <option value="">Semua Jenis WO</option>
            {WO_TYPE_OPTIONS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        </div>

        <div className="sm:col-span-2 lg:col-span-1">
          <label
            htmlFor="filter-wo-status"
            className="block text-xs font-medium text-slate-700 mb-1.5"
          >
            Status Work Order
          </label>
          <select
            id="filter-wo-status"
            value={filters.woStatus}
            onChange={(e) =>
              updateField("woStatus", e.target.value as WorkOrderStatus | "")
            }
            className={`w-full h-9 rounded-lg border px-2.5 text-xs text-slate-900 bg-white focus:outline-none focus:ring-2 focus:ring-slate-200 focus:border-slate-500 transition-colors ${
              filters.woStatus
                ? "border-emerald-500 bg-emerald-50/30 font-medium"
                : "border-slate-300"
            }`}
          >
            <option value="">Semua Status WO</option>
            {WO_STATUS_OPTIONS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        </div>
      </div>

      {/* Collapsible Secondary Dimensions (URS 2.1) */}
      {showAdvanced && (
        <div
          id="advanced-dashboard-filters"
          className="pt-3 border-t border-slate-100 space-y-2.5"
        >
          <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-1">
            <p className="text-xs font-medium text-slate-700">
              Dimensi Filter Lanjutan (URS 2.1)
            </p>
            {advancedAvailableCount === 0 && (
              <p className="text-[11px] text-slate-500">
                Opsi master Area, Lini, Kategori Aset, dan Shift aktif otomatis
                setelah endpoint master data Track 3/4 tersedia.
              </p>
            )}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
            <div>
              <label
                htmlFor="filter-area"
                className="block text-xs font-medium text-slate-600 mb-1.5"
              >
                Area Plant
              </label>
              <select
                id="filter-area"
                value={filters.area}
                disabled={areas.length === 0}
                onChange={(e) => updateField("area", e.target.value)}
                className="w-full h-9 rounded-lg border border-slate-300 px-2.5 text-xs text-slate-900 bg-white disabled:bg-slate-50 disabled:text-slate-400 disabled:border-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-200"
              >
                <option value="">
                  {areas.length === 0 ? "Menunggu master area" : "Semua Area"}
                </option>
                {areas.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label
                htmlFor="filter-line"
                className="block text-xs font-medium text-slate-600 mb-1.5"
              >
                Lini Produksi
              </label>
              <select
                id="filter-line"
                value={filters.line}
                disabled={lines.length === 0}
                onChange={(e) => updateField("line", e.target.value)}
                className="w-full h-9 rounded-lg border border-slate-300 px-2.5 text-xs text-slate-900 bg-white disabled:bg-slate-50 disabled:text-slate-400 disabled:border-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-200"
              >
                <option value="">
                  {lines.length === 0 ? "Menunggu master lini" : "Semua Lini"}
                </option>
                {lines.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label
                htmlFor="filter-asset-category"
                className="block text-xs font-medium text-slate-600 mb-1.5"
              >
                Kategori Aset
              </label>
              <select
                id="filter-asset-category"
                value={filters.assetCategory}
                disabled={assetCategories.length === 0}
                onChange={(e) => updateField("assetCategory", e.target.value)}
                className="w-full h-9 rounded-lg border border-slate-300 px-2.5 text-xs text-slate-900 bg-white disabled:bg-slate-50 disabled:text-slate-400 disabled:border-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-200"
              >
                <option value="">
                  {assetCategories.length === 0
                    ? "Menunggu kategori aset"
                    : "Semua Kategori"}
                </option>
                {assetCategories.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label
                htmlFor="filter-shift"
                className="block text-xs font-medium text-slate-600 mb-1.5"
              >
                Shift Operasional
              </label>
              <select
                id="filter-shift"
                value={filters.shift}
                disabled={shifts.length === 0}
                onChange={(e) => updateField("shift", e.target.value)}
                className="w-full h-9 rounded-lg border border-slate-300 px-2.5 text-xs text-slate-900 bg-white disabled:bg-slate-50 disabled:text-slate-400 disabled:border-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-200"
              >
                <option value="">
                  {shifts.length === 0
                    ? "Menunggu master shift"
                    : "Semua Shift"}
                </option>
                {shifts.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </div>
          </div>
        </div>
      )}

      {/* Active Filter Chips Bar */}
      {hasActiveFilters && (
        <div className="pt-3 border-t border-slate-100 flex flex-wrap items-center gap-1.5">
          <span className="text-[11px] font-medium text-slate-500 mr-1">
            Cakupan aktif:
          </span>
          {activeFilters.map((entry) => (
            <button
              key={entry.key}
              type="button"
              onClick={() => updateField(entry.key, "" as never)}
              title={`Hapus filter ${entry.label}`}
              className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md bg-slate-100 hover:bg-slate-200/80 border border-slate-200 text-[11px] text-slate-700 transition-colors"
            >
              <span className="text-slate-500">{entry.label}:</span>
              <span className="font-semibold text-slate-900">
                {entry.displayValue}
              </span>
              <IconX className="w-3 h-3 text-slate-500" />
            </button>
          ))}
        </div>
      )}
    </section>
  );
}
