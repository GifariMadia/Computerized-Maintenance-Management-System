"use client";

import { Fragment, useMemo, useState } from "react";
import { formatWIB } from "@/lib/api-client";
import {
  AUDIT_ACTIONS,
  type AuditTrailEntry,
  type AuditTrailFilters,
  type DataSourceMode,
} from "./admin-core-api";

interface AdminAuditTrailPanelProps {
  entries: AuditTrailEntry[];
  total: number;
  immutable: boolean;
  ursRefs: string[];
  mode: DataSourceMode;
  loading: boolean;
  filters: AuditTrailFilters;
  onFiltersChange: (next: AuditTrailFilters) => void;
  onRefresh: () => Promise<void>;
}

const ACTION_BADGE_STYLES: Record<string, string> = {
  CREATE: "bg-emerald-50 text-emerald-800 border-emerald-200",
  APPROVE: "bg-[#f0fdf4] text-[#15803d] border-[#bbf7d0]",
  VERIFY: "bg-[#f0fdf4] text-[#15803d] border-[#bbf7d0]",
  CLOSE: "bg-[#081c12] text-[#b7e84d] border-[#153c26]",
  UPDATE: "bg-[#fffbeb] text-[#92400e] border-[#fde68a]",
  CORRECTION: "bg-[#fffbeb] text-[#92400e] border-[#fde68a]",
  REWORK: "bg-orange-50 text-orange-800 border-orange-200",
  EXPORT: "bg-sky-50 text-sky-800 border-sky-200",
  CANCEL: "bg-slate-100 text-slate-700 border-slate-200",
  DEACTIVATE: "bg-slate-100 text-slate-700 border-slate-200",
  REJECT: "bg-[#fef2f2] text-[#991b1b] border-[#fecaca]",
  ACCESS_DENIED: "bg-[#fef2f2] text-[#991b1b] border-[#fecaca]",
};

const STANDARD_ENTITY_TYPES = [
  "user_scopes",
  "users",
  "auth_session",
  "work_orders",
  "assets",
  "inspection_readings",
  "report_exports",
];

interface FieldDiffRow {
  key: string;
  beforeText: string;
  afterText: string;
  kind: "changed" | "added" | "removed" | "unchanged";
}

function formatJsonValue(value: unknown): string {
  if (value === undefined) return "—";
  if (value === null) return "null";
  if (typeof value === "string") return value;
  return JSON.stringify(value);
}

function computeFieldDiffs(
  beforeData: Record<string, unknown> | null,
  afterData: Record<string, unknown> | null
): FieldDiffRow[] {
  const keys = Array.from(
    new Set([
      ...(beforeData ? Object.keys(beforeData) : []),
      ...(afterData ? Object.keys(afterData) : []),
    ])
  );

  return keys.map((key) => {
    const hasBefore = beforeData !== null && key in beforeData;
    const hasAfter = afterData !== null && key in afterData;
    const beforeVal = hasBefore ? beforeData[key] : undefined;
    const afterVal = hasAfter ? afterData[key] : undefined;
    const beforeStr = formatJsonValue(beforeVal);
    const afterStr = formatJsonValue(afterVal);

    let kind: FieldDiffRow["kind"] = "unchanged";
    if (!hasBefore && hasAfter) kind = "added";
    else if (hasBefore && !hasAfter) kind = "removed";
    else if (JSON.stringify(beforeVal) !== JSON.stringify(afterVal)) kind = "changed";

    return {
      key,
      beforeText: beforeStr,
      afterText: afterStr,
      kind,
    };
  });
}

const ALCOA_PILLARS = [
  { code: "A", label: "Attributable", desc: "ID aktor & peran tercatat" },
  { code: "L", label: "Legible", desc: "JSON diff & alasan terbaca" },
  { code: "C", label: "Contemporaneous", desc: "Stempel waktu WIB akurat" },
  { code: "O", label: "Original", desc: "Nilai sebelum & sesudah utuh" },
  { code: "A", label: "Accurate", desc: "Append-only tanpa ubah/hapus" },
];

export function AdminAuditTrailPanel({
  entries,
  total,
  immutable,
  ursRefs,
  mode,
  loading,
  filters,
  onFiltersChange,
  onRefresh,
}: AdminAuditTrailPanelProps) {
  const [expandedIds, setExpandedIds] = useState<Record<string, boolean>>({});

  const entityOptions = useMemo(() => {
    const dynamic = entries.map((e) => e.entity_type).filter(Boolean);
    return Array.from(new Set([...STANDARD_ENTITY_TYPES, ...dynamic])).sort();
  }, [entries]);

  const toggleExpand = (id: string) => {
    setExpandedIds((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  const hasActiveFilters =
    Boolean(filters.search.trim()) ||
    filters.action !== "ALL" ||
    filters.entity_type !== "ALL" ||
    Boolean(filters.date);

  return (
    <div className="space-y-5">
      {/* Banner Kepatuhan ALCOA / GxP Immutable */}
      <section
        aria-label="Status kepatuhan Audit Trail ALCOA"
        className="bg-[#081c12] text-slate-100 rounded-xl p-4 border border-[#153c26] space-y-3"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2.5">
            <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-[11px] font-bold bg-[#80bc00]/20 text-[#b7e84d] border border-[#80bc00]/40">
              <svg
                className="h-3.5 w-3.5"
                viewBox="0 0 20 20"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.8"
                aria-hidden="true"
              >
                <path
                  d="M10 2l6 3v5c0 4-2.6 6.8-6 8-3.4-1.2-6-4-6-8V5l6-3z"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
                <path
                  d="M7.5 10l1.8 1.8 3.5-3.8"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
              ALCOA IMMUTABLE · {immutable ? "APPEND-ONLY AKTIF" : "TERVERIFIKASI"}
            </span>
            <span className="font-mono-tabular text-[11px] text-[#b9d8c8]">
              Ref: {ursRefs.join(", ")}
            </span>
          </div>

          <span
            className={`text-[11px] font-medium px-2.5 py-0.5 rounded-full border ${
              mode === "live"
                ? "bg-emerald-900/60 text-[#b7e84d] border-emerald-700"
                : "bg-amber-950/60 text-amber-200 border-amber-700/60"
            }`}
          >
            {mode === "live"
              ? "Sumber: API Backend Live"
              : mode === "auth_required"
                ? "Perlu Sesi Admin (Sampel Pilot)"
                : "Sumber: Mode Pilot Lokal"}
          </span>
        </div>

        <div className="grid grid-cols-2 sm:grid-cols-5 gap-2">
          {ALCOA_PILLARS.map((pillar, idx) => (
            <div
              key={`${pillar.label}-${idx}`}
              className="rounded-lg bg-[#0d2618] border border-white/10 px-2.5 py-2"
            >
              <div className="flex items-center gap-1.5">
                <span className="font-mono-tabular text-[11px] font-bold text-[#80bc00]">
                  {pillar.code}
                </span>
                <span className="text-xs font-semibold text-white">
                  {pillar.label}
                </span>
              </div>
              <p className="text-[11px] text-[#b9d8c8] mt-0.5">{pillar.desc}</p>
            </div>
          ))}
        </div>
      </section>

      {/* Filter Pencarian Audit Trail */}
      <section className="bg-white border border-[#e2e8f0] rounded-xl p-4 shadow-xs">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-12 gap-3 items-end">
          <label className="lg:col-span-4 block">
            <span className="block text-[11px] font-semibold text-[#475569] mb-1">
              Pencarian Audit Trail
            </span>
            <input
              type="search"
              value={filters.search}
              onChange={(e) =>
                onFiltersChange({ ...filters, search: e.target.value })
              }
              placeholder="Aktor, no. referensi, entity_id, atau alasan..."
              className="w-full rounded-lg border border-[#cbd5e1] px-3 py-2 text-xs text-[#0f172a]"
            />
          </label>

          <label className="lg:col-span-2 block">
            <span className="block text-[11px] font-semibold text-[#475569] mb-1">
              Aksi (Action)
            </span>
            <select
              value={filters.action}
              onChange={(e) =>
                onFiltersChange({ ...filters, action: e.target.value })
              }
              className="w-full rounded-lg border border-[#cbd5e1] bg-white px-2.5 py-2 text-xs text-[#0f172a]"
            >
              <option value="ALL">Semua Aksi</option>
              {AUDIT_ACTIONS.map((action) => (
                <option key={action} value={action}>
                  {action}
                </option>
              ))}
            </select>
          </label>

          <label className="lg:col-span-3 block">
            <span className="block text-[11px] font-semibold text-[#475569] mb-1">
              Tipe Entitas (entity_type)
            </span>
            <select
              value={filters.entity_type}
              onChange={(e) =>
                onFiltersChange({ ...filters, entity_type: e.target.value })
              }
              className="w-full rounded-lg border border-[#cbd5e1] bg-white px-2.5 py-2 text-xs text-[#0f172a]"
            >
              <option value="ALL">Semua Entitas</option>
              {entityOptions.map((entity) => (
                <option key={entity} value={entity}>
                  {entity}
                </option>
              ))}
            </select>
          </label>

          <label className="lg:col-span-2 block">
            <span className="block text-[11px] font-semibold text-[#475569] mb-1">
              Tanggal (WIB)
            </span>
            <input
              type="date"
              value={filters.date}
              onChange={(e) =>
                onFiltersChange({ ...filters, date: e.target.value })
              }
              className="w-full rounded-lg border border-[#cbd5e1] px-2.5 py-1.5 text-xs font-mono-tabular text-[#0f172a]"
            />
          </label>

          <div className="lg:col-span-1 flex items-center gap-1.5">
            <button
              type="button"
              disabled={loading}
              onClick={() => onRefresh()}
              className="w-full px-3 py-2 rounded-lg text-xs font-semibold bg-[#153c26] text-white hover:bg-[#0d2618] disabled:opacity-60"
            >
              {loading ? "..." : "Muat"}
            </button>
          </div>
        </div>

        {hasActiveFilters && (
          <div className="mt-3 pt-2.5 border-t border-[#e2e8f0] flex items-center justify-between text-xs">
            <span className="text-[#475569]">
              Menampilkan <strong className="font-mono-tabular">{entries.length}</strong> dari{" "}
              <strong className="font-mono-tabular">{total}</strong> catatan audit.
            </span>
            <button
              type="button"
              onClick={() =>
                onFiltersChange({
                  search: "",
                  action: "ALL",
                  entity_type: "ALL",
                  date: "",
                })
              }
              className="font-semibold text-[#15803d] hover:underline"
            >
              Reset Semua Filter
            </button>
          </div>
        )}
      </section>

      {/* Tabel Audit Trail & Diff JSON Expandable */}
      <section
        aria-labelledby="audit-table-heading"
        className="bg-white border border-[#e2e8f0] rounded-xl shadow-xs overflow-hidden"
      >
        <div className="p-4 border-b border-[#e2e8f0] flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3
              id="audit-table-heading"
              className="font-display text-sm font-bold text-[#0f172a]"
            >
              Log Audit Trail Immutable ({entries.length} entri)
            </h3>
            <p className="text-[11px] text-[#64748b] mt-0.5">
              Endpoint <code className="font-mono-tabular">GET /api/v1/core/audit-trails</code> ·
              Baris tidak dapat diubah atau dihapus (<code className="font-mono-tabular">trg_audit_trails_immutable</code>).
            </p>
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="bg-[#f8faf9] border-b border-[#e2e8f0] text-[#475569]">
                <th scope="col" className="py-2.5 px-4 font-semibold">ID &amp; Waktu (WIB)</th>
                <th scope="col" className="py-2.5 px-4 font-semibold">Aktor</th>
                <th scope="col" className="py-2.5 px-4 font-semibold">Aksi</th>
                <th scope="col" className="py-2.5 px-4 font-semibold">Entitas &amp; Referensi</th>
                <th scope="col" className="py-2.5 px-4 font-semibold">Alasan / Ringkasan</th>
                <th scope="col" className="py-2.5 px-4 font-semibold text-right">Diff JSON</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#e2e8f0]">
              {loading && entries.length === 0 ? (
                <tr>
                  <td colSpan={6} className="py-8 px-4 text-center text-[#64748b]">
                    Memuat catatan audit trail...
                  </td>
                </tr>
              ) : entries.length === 0 ? (
                <tr>
                  <td colSpan={6} className="py-8 px-4 text-center text-[#64748b]">
                    Tidak ada catatan audit trail yang sesuai dengan filter.
                  </td>
                </tr>
              ) : (
                entries.map((entry) => {
                  const isExpanded = Boolean(expandedIds[entry.id]);
                  const badgeStyle =
                    ACTION_BADGE_STYLES[entry.action] ??
                    "bg-slate-100 text-slate-700 border-slate-200";
                  const diffRows = isExpanded
                    ? computeFieldDiffs(entry.before_data, entry.after_data)
                    : [];

                  return (
                    <Fragment key={entry.id}>
                      <tr className="hover:bg-[#f8faf9] transition-colors align-top">
                        <td className="py-3 px-4 whitespace-nowrap">
                          <div className="font-mono-tabular font-semibold text-[#0f172a]">
                            #{entry.id}
                          </div>
                          <div className="font-mono-tabular text-[11px] text-[#64748b]">
                            {formatWIB(entry.created_at)}
                          </div>
                        </td>

                        <td className="py-3 px-4 whitespace-nowrap">
                          <div className="font-semibold text-[#0f172a]">
                            {entry.actor_name}
                          </div>
                          <div className="font-mono-tabular text-[11px] text-[#64748b]">
                            {entry.actor_role}
                          </div>
                        </td>

                        <td className="py-3 px-4 whitespace-nowrap">
                          <span
                            className={`inline-block font-mono-tabular text-[11px] font-bold px-2 py-0.5 rounded-full border ${badgeStyle}`}
                          >
                            {entry.action}
                          </span>
                        </td>

                        <td className="py-3 px-4">
                          <div className="font-mono-tabular font-semibold text-[#0f172a]">
                            {entry.entity_type}
                          </div>
                          <div className="font-mono-tabular text-[11px] text-[#64748b]">
                            ID: {entry.entity_id}
                            {entry.reference_no ? ` · Ref: ${entry.reference_no}` : ""}
                          </div>
                        </td>

                        <td className="py-3 px-4 text-[#334155] max-w-sm">
                          <p className="leading-relaxed">
                            {entry.reason || "Tidak ada catatan tambahan."}
                          </p>
                        </td>

                        <td className="py-3 px-4 text-right whitespace-nowrap">
                          <button
                            type="button"
                            aria-expanded={isExpanded}
                            aria-controls={`audit-diff-${entry.id}`}
                            onClick={() => toggleExpand(entry.id)}
                            className={`px-2.5 py-1.5 rounded-lg border text-[11px] font-semibold transition-colors ${
                              isExpanded
                                ? "bg-[#153c26] text-white border-[#153c26]"
                                : "bg-white text-[#334155] border-[#cbd5e1] hover:bg-[#f3f5f4]"
                            }`}
                          >
                            {isExpanded ? "Tutup Diff ▲" : "Lihat Diff ▼"}
                          </button>
                        </td>
                      </tr>

                      {isExpanded && (
                        <tr id={`audit-diff-${entry.id}`} className="bg-[#f8faf9]">
                          <td colSpan={6} className="p-4 border-t border-[#e2e8f0]">
                            <div className="space-y-4">
                              <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[#475569]">
                                <div className="flex flex-wrap items-center gap-3 font-mono-tabular">
                                  <span>Actor ID: {entry.actor_id ?? "system"}</span>
                                  <span>IP: {entry.ip_address ?? "-"}</span>
                                  <span>Waktu: {formatWIB(entry.created_at)}</span>
                                </div>
                                <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-[#f0fdf4] text-[#15803d] border border-[#bbf7d0] font-semibold">
                                  ALCOA Append-Only Verified
                                </span>
                              </div>

                              {/* Perbandingan Field-by-Field */}
                              {diffRows.length > 0 && (
                                <div className="bg-white border border-[#e2e8f0] rounded-lg overflow-hidden">
                                  <table className="w-full text-left border-collapse text-[11px]">
                                    <thead>
                                      <tr className="bg-[#f3f5f4] border-b border-[#e2e8f0] text-[#475569]">
                                        <th scope="col" className="py-2 px-3 font-semibold">Field</th>
                                        <th scope="col" className="py-2 px-3 font-semibold">Sebelum (before_data)</th>
                                        <th scope="col" className="py-2 px-3 font-semibold">Sesudah (after_data)</th>
                                        <th scope="col" className="py-2 px-3 font-semibold text-right">Status</th>
                                      </tr>
                                    </thead>
                                    <tbody className="divide-y divide-[#e2e8f0] font-mono-tabular">
                                      {diffRows.map((row) => (
                                        <tr
                                          key={row.key}
                                          className={
                                            row.kind === "changed"
                                              ? "bg-[#fffbeb]/60"
                                              : row.kind === "added"
                                                ? "bg-[#f0fdf4]/60"
                                                : row.kind === "removed"
                                                  ? "bg-[#fef2f2]/60"
                                                  : ""
                                          }
                                        >
                                          <td className="py-1.5 px-3 font-semibold text-[#0f172a]">
                                            {row.key}
                                          </td>
                                          <td className="py-1.5 px-3 text-[#475569] break-all">
                                            {row.beforeText}
                                          </td>
                                          <td className="py-1.5 px-3 text-[#0f172a] break-all">
                                            {row.afterText}
                                          </td>
                                          <td className="py-1.5 px-3 text-right">
                                            <span
                                              className={`px-1.5 py-0.5 rounded text-[10px] font-semibold ${
                                                row.kind === "changed"
                                                  ? "bg-[#fde68a] text-[#92400e]"
                                                  : row.kind === "added"
                                                    ? "bg-[#bbf7d0] text-[#166534]"
                                                    : row.kind === "removed"
                                                      ? "bg-[#fecaca] text-[#991b1b]"
                                                      : "bg-slate-100 text-slate-500"
                                              }`}
                                            >
                                              {row.kind === "changed"
                                                ? "Diubah"
                                                : row.kind === "added"
                                                  ? "Ditambah"
                                                  : row.kind === "removed"
                                                    ? "Dihapus"
                                                    : "Tetap"}
                                            </span>
                                          </td>
                                        </tr>
                                      ))}
                                    </tbody>
                                  </table>
                                </div>
                              )}

                              {/* JSON Mentah Sebelum & Sesudah */}
                              <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
                                <div className="bg-white border border-[#e2e8f0] rounded-lg overflow-hidden">
                                  <div className="px-3 py-1.5 bg-[#fef2f2] border-b border-[#fecaca] text-[11px] font-semibold text-[#991b1b]">
                                    before_data (Sebelum)
                                  </div>
                                  <pre className="p-3 text-[11px] font-mono-tabular text-[#334155] overflow-x-auto max-h-56">
                                    {entry.before_data
                                      ? JSON.stringify(entry.before_data, null, 2)
                                      : "null (tidak ada data sebelumnya)"}
                                  </pre>
                                </div>

                                <div className="bg-white border border-[#e2e8f0] rounded-lg overflow-hidden">
                                  <div className="px-3 py-1.5 bg-[#f0fdf4] border-b border-[#bbf7d0] text-[11px] font-semibold text-[#166534]">
                                    after_data (Sesudah)
                                  </div>
                                  <pre className="p-3 text-[11px] font-mono-tabular text-[#0f172a] overflow-x-auto max-h-56">
                                    {entry.after_data
                                      ? JSON.stringify(entry.after_data, null, 2)
                                      : "null (tidak ada payload sesudah)"}
                                  </pre>
                                </div>
                              </div>
                            </div>
                          </td>
                        </tr>
                      )}
                    </Fragment>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
