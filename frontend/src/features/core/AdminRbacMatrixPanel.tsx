"use client";

import { useMemo, useState } from "react";
import type { DivisionCode, UserRole } from "@/lib/types";
import {
  ENGINEERING_DIVISIONS,
  ROLE_LABELS,
  fetchUserScopes,
  updateUserScopes,
  type AdminUserRbacRow,
  type DataSourceMode,
  type UserScopeEntry,
} from "./admin-core-api";

type ScopePermissionKey = "can_approve" | "can_verify" | "can_export";

interface AdminRbacMatrixPanelProps {
  users: AdminUserRbacRow[];
  mode: DataSourceMode;
  loading: boolean;
  onUsersChange: (nextUsers: AdminUserRbacRow[]) => void;
  onPilotScopeMutated?: (params: {
    user: AdminUserRbacRow;
    beforeScope: UserScopeEntry;
    afterScope: UserScopeEntry;
    reason: string;
  }) => void;
  onLiveScopeSaved?: () => Promise<void>;
}

const ROLE_BADGE_STYLES: Record<UserRole, string> = {
  ADMINISTRATOR: "bg-[#081c12] text-[#b7e84d] border-[#153c26]",
  MANAGER: "bg-emerald-50 text-emerald-800 border-emerald-200",
  SUPERVISOR: "bg-sky-50 text-sky-800 border-sky-200",
  TECHNICIAN: "bg-slate-100 text-slate-700 border-slate-200",
  INSPECTOR: "bg-amber-50 text-amber-800 border-amber-200",
  SPARE_PART_STAFF: "bg-violet-50 text-violet-800 border-violet-200",
};

const PERMISSION_LABELS: Record<ScopePermissionKey, string> = {
  can_approve: "Approve (Persetujuan)",
  can_verify: "Verify (Verifikasi)",
  can_export: "Export (Ekspor Laporan)",
};

interface FlattenedScopeRow {
  user: AdminUserRbacRow;
  scope: UserScopeEntry;
  scopeIndex: number;
}

export function AdminRbacMatrixPanel({
  users,
  mode,
  loading,
  onUsersChange,
  onPilotScopeMutated,
  onLiveScopeSaved,
}: AdminRbacMatrixPanelProps) {
  const [search, setSearch] = useState("");
  const [divisionFilter, setDivisionFilter] = useState<DivisionCode | "ALL">("ALL");
  const [roleFilter, setRoleFilter] = useState<UserRole | "ALL">("ALL");
  const [changeReason, setChangeReason] = useState("");
  const [savingCellKey, setSavingCellKey] = useState<string | null>(null);
  const [syncingUserId, setSyncingUserId] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{
    tone: "success" | "error" | "info";
    message: string;
  } | null>(null);

  const divisionStats = useMemo(() => {
    return ENGINEERING_DIVISIONS.map((div) => {
      const matchingScopes = users.flatMap((u) =>
        u.scopes.filter((s) => s.division_code === div.code)
      );
      const userCount = new Set(
        users
          .filter((u) => u.scopes.some((s) => s.division_code === div.code))
          .map((u) => u.id)
      ).size;
      const approvers = matchingScopes.filter((s) => s.can_approve).length;
      const verifiers = matchingScopes.filter((s) => s.can_verify).length;
      return {
        ...div,
        userCount,
        scopeCount: matchingScopes.length,
        approvers,
        verifiers,
      };
    });
  }, [users]);

  const rows = useMemo<FlattenedScopeRow[]>(() => {
    const q = search.trim().toLowerCase();
    const list: FlattenedScopeRow[] = [];

    for (const user of users) {
      if (roleFilter !== "ALL" && user.role !== roleFilter) continue;

      if (q) {
        const userText = `${user.full_name} ${user.username} ${user.employee_id} ${user.email}`.toLowerCase();
        const scopeText = user.scopes
          .map((s) => `${s.division_name} ${s.area_name ?? ""} ${s.area_code ?? ""}`)
          .join(" ")
          .toLowerCase();
        if (!userText.includes(q) && !scopeText.includes(q)) continue;
      }

      user.scopes.forEach((scope, idx) => {
        if (divisionFilter !== "ALL" && scope.division_code !== divisionFilter) {
          return;
        }
        list.push({ user, scope, scopeIndex: idx });
      });
    }

    return list;
  }, [users, search, divisionFilter, roleFilter]);

  const handleTogglePermission = async (
    user: AdminUserRbacRow,
    scopeIndex: number,
    permission: ScopePermissionKey
  ) => {
    const cellKey = `${user.id}:${scopeIndex}:${permission}`;
    setSavingCellKey(cellKey);
    setFeedback(null);

    const previousUsers = users;
    const beforeScope = user.scopes[scopeIndex];
    const nextValue = !beforeScope[permission];
    const updatedScopes = user.scopes.map((sc, idx) =>
      idx === scopeIndex ? { ...sc, [permission]: nextValue } : sc
    );

    const optimisticUsers = users.map((u) =>
      u.id === user.id ? { ...u, scopes: updatedScopes } : u
    );
    onUsersChange(optimisticUsers);

    const effectiveReason =
      changeReason.trim() ||
      `Ubah izin ${permission} (${nextValue ? "Aktif" : "Nonaktif"}) untuk ${user.username} pada divisi ${beforeScope.division_code}`;

    try {
      const outcome = await updateUserScopes(user.id, updatedScopes, effectiveReason);
      if (!outcome.ok) {
        onUsersChange(previousUsers);
        setFeedback({ tone: "error", message: outcome.message });
        return;
      }

      const confirmedUsers = previousUsers.map((u) =>
        u.id === user.id ? { ...u, scopes: outcome.scopes } : u
      );
      onUsersChange(confirmedUsers);
      setFeedback({
        tone: outcome.mode === "live" ? "success" : "info",
        message: `${user.full_name} (${beforeScope.division_name} · ${PERMISSION_LABELS[permission]}): ${outcome.message}`,
      });

      if (outcome.mode === "pilot_fallback" && onPilotScopeMutated) {
        onPilotScopeMutated({
          user,
          beforeScope,
          afterScope: updatedScopes[scopeIndex],
          reason: effectiveReason,
        });
      } else if (outcome.mode === "live" && onLiveScopeSaved) {
        await onLiveScopeSaved();
      }
    } finally {
      setSavingCellKey(null);
    }
  };

  const handleSyncUserScopes = async (user: AdminUserRbacRow) => {
    setSyncingUserId(user.id);
    setFeedback(null);
    try {
      const result = await fetchUserScopes(user.id);
      if (result.data) {
        const nextUsers = users.map((u) =>
          u.id === user.id ? { ...u, scopes: result.data ?? u.scopes } : u
        );
        onUsersChange(nextUsers);
        setFeedback({
          tone: "success",
          message: `Cakupan ${user.full_name} berhasil disinkronkan dari GET /api/v1/core/users/${user.id}/scopes.`,
        });
      } else {
        setFeedback({
          tone: result.mode === "auth_required" ? "error" : "info",
          message:
            result.notice ??
            `Menggunakan data cakupan lokal untuk ${user.full_name} (backend offline).`,
        });
      }
    } finally {
      setSyncingUserId(null);
    }
  };

  return (
    <div className="space-y-5">
      {/* Ringkasan 4 Divisi Engineering */}
      <section aria-labelledby="rbac-divisions-heading">
        <div className="flex flex-wrap items-center justify-between gap-2 mb-3">
          <div>
            <h3
              id="rbac-divisions-heading"
              className="font-display text-base font-bold text-[#0f172a]"
            >
              Cakupan 4 Divisi Engineering (URS 1.2)
            </h3>
            <p className="text-xs text-[#475569] mt-0.5">
              Klik kartu divisi untuk menyaring matriks hak akses Peran × Divisi × Area.
            </p>
          </div>
          <span
            className={`text-[11px] font-medium px-2.5 py-1 rounded-full border ${
              mode === "live"
                ? "bg-[#f0fdf4] text-[#15803d] border-[#bbf7d0]"
                : "bg-[#fffbeb] text-[#92400e] border-[#fde68a]"
            }`}
          >
            {mode === "live"
              ? "Sumber: API Backend Live"
              : mode === "auth_required"
                ? "Perlu Sesi Admin (Pratinjau Pilot)"
                : "Sumber: Mode Pilot Lokal"}
          </span>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-3">
          {divisionStats.map((div) => {
            const active = divisionFilter === div.code;
            return (
              <button
                key={div.code}
                type="button"
                onClick={() => setDivisionFilter(active ? "ALL" : div.code)}
                aria-pressed={active}
                className={`text-left rounded-xl border p-4 transition-colors shadow-xs ${
                  active
                    ? "bg-[#f0fdf4] border-[#15803d] ring-1 ring-[#15803d]/30"
                    : "bg-white border-[#e2e8f0] hover:border-[#80bc00]"
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono-tabular text-[11px] font-semibold text-[#15803d]">
                    {div.code}
                  </span>
                  <span className="font-mono-tabular text-xs font-bold text-[#0f172a]">
                    {div.userCount} akun
                  </span>
                </div>
                <p className="font-display text-sm font-bold text-[#0f172a] mt-1">
                  {div.name}
                </p>
                <p className="text-[11px] text-[#64748b] mt-0.5 line-clamp-1">
                  {div.description}
                </p>
                <div className="mt-2.5 pt-2 border-t border-[#e2e8f0] flex items-center gap-3 text-[11px] font-mono-tabular text-[#475569]">
                  <span>Approve: {div.approvers}</span>
                  <span>Verify: {div.verifiers}</span>
                </div>
              </button>
            );
          })}
        </div>
      </section>

      {/* Toolbar Filter & Alasan ALCOA */}
      <section className="bg-white border border-[#e2e8f0] rounded-xl p-4 shadow-xs space-y-3">
        <div className="grid grid-cols-1 md:grid-cols-12 gap-3">
          <label className="md:col-span-5 block">
            <span className="block text-[11px] font-semibold text-[#475569] mb-1">
              Cari Pengguna / NIK / Area
            </span>
            <input
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Contoh: gifari, BT-ENG-1018, Line 2..."
              className="w-full rounded-lg border border-[#cbd5e1] px-3 py-2 text-xs text-[#0f172a]"
            />
          </label>

          <label className="md:col-span-3 block">
            <span className="block text-[11px] font-semibold text-[#475569] mb-1">
              Filter Divisi
            </span>
            <select
              value={divisionFilter}
              onChange={(e) => setDivisionFilter(e.target.value as DivisionCode | "ALL")}
              className="w-full rounded-lg border border-[#cbd5e1] bg-white px-3 py-2 text-xs text-[#0f172a]"
            >
              <option value="ALL">Semua 4 Divisi</option>
              {ENGINEERING_DIVISIONS.map((div) => (
                <option key={div.code} value={div.code}>
                  {div.name} ({div.code})
                </option>
              ))}
            </select>
          </label>

          <label className="md:col-span-4 block">
            <span className="block text-[11px] font-semibold text-[#475569] mb-1">
              Filter Peran (Role)
            </span>
            <select
              value={roleFilter}
              onChange={(e) => setRoleFilter(e.target.value as UserRole | "ALL")}
              className="w-full rounded-lg border border-[#cbd5e1] bg-white px-3 py-2 text-xs text-[#0f172a]"
            >
              <option value="ALL">Semua Peran</option>
              {(Object.keys(ROLE_LABELS) as UserRole[]).map((role) => (
                <option key={role} value={role}>
                  {ROLE_LABELS[role]} ({role})
                </option>
              ))}
            </select>
          </label>
        </div>

        <label className="block pt-2 border-t border-[#e2e8f0]">
          <span className="block text-[11px] font-semibold text-[#475569] mb-1">
            Alasan Perubahan Hak Akses (Opsional · Dicatat di Audit Trail ALCOA saat Toggle)
          </span>
          <input
            type="text"
            value={changeReason}
            onChange={(e) => setChangeReason(e.target.value)}
            placeholder="Contoh: Penugasan verifikasi WO sementara selama cuti Supervisor Line 2..."
            className="w-full rounded-lg border border-[#cbd5e1] px-3 py-1.5 text-xs text-[#0f172a]"
          />
        </label>

        {feedback && (
          <div
            role="status"
            className={`rounded-lg border px-3 py-2 text-xs flex items-center justify-between gap-2 ${
              feedback.tone === "success"
                ? "bg-[#f0fdf4] border-[#bbf7d0] text-[#166534]"
                : feedback.tone === "error"
                  ? "bg-[#fef2f2] border-[#fecaca] text-[#991b1b]"
                  : "bg-[#fffbeb] border-[#fde68a] text-[#92400e]"
            }`}
          >
            <span>{feedback.message}</span>
            <button
              type="button"
              onClick={() => setFeedback(null)}
              className="text-[11px] font-semibold underline shrink-0"
            >
              Tutup
            </button>
          </div>
        )}
      </section>

      {/* Tabel Matriks RBAC Multi-Dimensi */}
      <section
        aria-labelledby="rbac-matrix-table-heading"
        className="bg-white border border-[#e2e8f0] rounded-xl shadow-xs overflow-hidden"
      >
        <div className="p-4 border-b border-[#e2e8f0] flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3
              id="rbac-matrix-table-heading"
              className="font-display text-sm font-bold text-[#0f172a]"
            >
              Matriks Peran × Divisi × Area ({rows.length} baris cakupan)
            </h3>
            <p className="text-[11px] text-[#64748b] mt-0.5">
              Setiap perubahan toggle memanggil{" "}
              <code className="font-mono-tabular">PUT /api/v1/core/users/{"{id}"}/scopes</code>{" "}
              dengan header <code className="font-mono-tabular">Idempotency-Key</code>.
            </p>
          </div>
          {(search || divisionFilter !== "ALL" || roleFilter !== "ALL") && (
            <button
              type="button"
              onClick={() => {
                setSearch("");
                setDivisionFilter("ALL");
                setRoleFilter("ALL");
              }}
              className="text-xs font-semibold text-[#15803d] hover:underline"
            >
              Reset Filter
            </button>
          )}
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="bg-[#f8faf9] border-b border-[#e2e8f0] text-[#475569]">
                <th scope="col" className="py-2.5 px-4 font-semibold">Pengguna &amp; NIK</th>
                <th scope="col" className="py-2.5 px-4 font-semibold">Peran</th>
                <th scope="col" className="py-2.5 px-4 font-semibold">Divisi &amp; Area</th>
                <th scope="col" className="py-2.5 px-3 font-semibold text-center">Approve</th>
                <th scope="col" className="py-2.5 px-3 font-semibold text-center">Verify</th>
                <th scope="col" className="py-2.5 px-3 font-semibold text-center">Export</th>
                <th scope="col" className="py-2.5 px-4 font-semibold text-right">Sinkron</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#e2e8f0]">
              {loading && rows.length === 0 ? (
                <tr>
                  <td colSpan={7} className="py-8 px-4 text-center text-[#64748b]">
                    Memuat matriks RBAC...
                  </td>
                </tr>
              ) : rows.length === 0 ? (
                <tr>
                  <td colSpan={7} className="py-8 px-4 text-center text-[#64748b]">
                    Tidak ada cakupan pengguna yang sesuai dengan filter pencarian.
                  </td>
                </tr>
              ) : (
                rows.map(({ user, scope, scopeIndex }) => {
                  const isSyncing = syncingUserId === user.id;
                  return (
                    <tr
                      key={`${user.id}-${scope.id}-${scopeIndex}`}
                      className="hover:bg-[#f8faf9] transition-colors"
                    >
                      <td className="py-3 px-4">
                        <div className="font-semibold text-[#0f172a]">{user.full_name}</div>
                        <div className="font-mono-tabular text-[11px] text-[#64748b]">
                          {user.employee_id} · @{user.username}
                        </div>
                      </td>

                      <td className="py-3 px-4 whitespace-nowrap">
                        <span
                          className={`inline-block text-[11px] font-semibold px-2 py-0.5 rounded-full border ${
                            ROLE_BADGE_STYLES[user.role]
                          }`}
                        >
                          {ROLE_LABELS[user.role]}
                        </span>
                      </td>

                      <td className="py-3 px-4">
                        <div className="font-semibold text-[#0f172a]">
                          {scope.division_name}
                        </div>
                        <div className="text-[11px] text-[#64748b]">
                          {scope.area_name ?? "Seluruh Area Divisi"}{" "}
                          {scope.area_code && (
                            <span className="font-mono-tabular text-[#475569]">
                              ({scope.area_code})
                            </span>
                          )}
                        </div>
                      </td>

                      {(["can_approve", "can_verify", "can_export"] as const).map(
                        (perm) => {
                          const enabled = scope[perm];
                          const isSaving =
                            savingCellKey === `${user.id}:${scopeIndex}:${perm}`;
                          const isUserSaving =
                            savingCellKey !== null &&
                            savingCellKey.startsWith(`${user.id}:`);
                          return (
                            <td key={perm} className="py-3 px-3 text-center">
                              <button
                                type="button"
                                role="switch"
                                aria-checked={enabled}
                                aria-label={`${PERMISSION_LABELS[perm]} untuk ${user.full_name} divisi ${scope.division_name}`}
                                disabled={isUserSaving || isSyncing}
                                onClick={() =>
                                  handleTogglePermission(user, scopeIndex, perm)
                                }
                                className={`relative inline-flex h-6 w-11 shrink-0 items-center rounded-full border transition-colors ${
                                  enabled
                                    ? "bg-[#15803d] border-[#166534]"
                                    : "bg-slate-200 border-slate-300"
                                } ${isUserSaving ? "opacity-60" : ""}`}
                              >
                                <span
                                  aria-hidden="true"
                                  className={`inline-block h-4 w-4 rounded-full bg-white shadow-xs transition-transform ${
                                    enabled ? "translate-x-5" : "translate-x-1"
                                  }`}
                                />
                              </button>
                              <div className="text-[10px] font-mono-tabular mt-1 text-[#64748b]">
                                {isSaving ? "Menyimpan..." : enabled ? "Ya" : "Tidak"}
                              </div>
                            </td>
                          );
                        }
                      )}

                      <td className="py-3 px-4 text-right whitespace-nowrap">
                        <button
                          type="button"
                          disabled={isSyncing}
                          onClick={() => handleSyncUserScopes(user)}
                          className="px-2.5 py-1 rounded-lg border border-[#cbd5e1] bg-white text-[11px] font-semibold text-[#334155] hover:bg-[#f3f5f4] disabled:opacity-50"
                        >
                          {isSyncing ? "Sinkron..." : "Sync GET"}
                        </button>
                      </td>
                    </tr>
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
