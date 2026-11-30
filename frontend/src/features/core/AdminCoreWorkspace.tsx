"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { AdminAuditTrailPanel } from "./AdminAuditTrailPanel";
import { AdminRbacMatrixPanel } from "./AdminRbacMatrixPanel";
import { OAuthSessionPanel } from "./OAuthSessionPanel";
import { WibClock } from "./WibClock";
import {
  DEFAULT_SESSION_POLICY,
  PILOT_AUDIT_TRAILS,
  PILOT_LOGIN_LOGS,
  PILOT_OAUTH_PROVIDERS_PAYLOAD,
  PILOT_USERS_RBAC,
  fetchAuditTrails,
  fetchLoginLogs,
  fetchOAuthProviders,
  fetchUsersRbac,
  filterAuditTrailsLocally,
  type AdminUserRbacRow,
  type AuditTrailEntry,
  type AuditTrailFilters,
  type DataSourceMode,
  type LoginLogEntry,
  type OAuthProvidersPayload,
  type SessionPolicy,
  type UserScopeEntry,
} from "./admin-core-api";

type AdminTabId = "oauth" | "rbac" | "audit";

const TABS: ReadonlyArray<{
  id: AdminTabId;
  label: string;
  urs: string;
  shortDesc: string;
}> = [
  {
    id: "oauth",
    label: "OAuth2 / SSO & Keamanan Sesi",
    urs: "URS 1.1",
    shortDesc: "Penyedia OIDC/PKCE, kebijakan lockout & log login",
  },
  {
    id: "rbac",
    label: "Matriks RBAC & Cakupan Divisi",
    urs: "URS 1.2",
    shortDesc: "Peran × 4 Divisi Engineering × Area",
  },
  {
    id: "audit",
    label: "Audit Trail Immutable (ALCOA)",
    urs: "URS 1.4",
    shortDesc: "Jejak perubahan append-only & diff JSON",
  },
];

const INITIAL_AUDIT_FILTERS: AuditTrailFilters = {
  search: "",
  action: "ALL",
  entity_type: "ALL",
  date: "",
};

export function AdminCoreWorkspace() {
  const [activeTab, setActiveTab] = useState<AdminTabId>("oauth");
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);

  // Tab 1 state
  const [oauthPayload, setOauthPayload] = useState<OAuthProvidersPayload>(
    PILOT_OAUTH_PROVIDERS_PAYLOAD
  );
  const [oauthMode, setOauthMode] = useState<DataSourceMode>("pilot_fallback");
  const [loginLogs, setLoginLogs] = useState<LoginLogEntry[]>(PILOT_LOGIN_LOGS);
  const [loginLogsMode, setLoginLogsMode] = useState<DataSourceMode>("pilot_fallback");
  const [sessionPolicy, setSessionPolicy] = useState<SessionPolicy>(
    DEFAULT_SESSION_POLICY
  );

  // Tab 2 state
  const [users, setUsers] = useState<AdminUserRbacRow[]>(PILOT_USERS_RBAC);
  const [rbacMode, setRbacMode] = useState<DataSourceMode>("pilot_fallback");

  // Tab 3 state
  const [auditFilters, setAuditFilters] = useState<AuditTrailFilters>(
    INITIAL_AUDIT_FILTERS
  );
  const [auditEntries, setAuditEntries] = useState<AuditTrailEntry[]>(PILOT_AUDIT_TRAILS);
  const [auditTotal, setAuditTotal] = useState<number>(PILOT_AUDIT_TRAILS.length);
  const [auditImmutable, setAuditImmutable] = useState<boolean>(true);
  const [auditUrsRefs, setAuditUrsRefs] = useState<string[]>([
    "1.4",
    "ALCOA-1.1",
    "ALCOA-1.4",
  ]);
  const [auditMode, setAuditMode] = useState<DataSourceMode>("pilot_fallback");
  const [localPilotAuditEntries, setLocalPilotAuditEntries] = useState<
    AuditTrailEntry[]
  >([]);

  const [initialLoading, setInitialLoading] = useState<boolean>(true);
  const [auditLoading, setAuditLoading] = useState<boolean>(false);

  const loadOAuthAndLogs = useCallback(async () => {
    const [providersRes, logsRes] = await Promise.all([
      fetchOAuthProviders(),
      fetchLoginLogs("ALL"),
    ]);
    setOauthPayload(providersRes.data);
    setOauthMode(providersRes.mode);
    setLoginLogs(logsRes.data.items);
    setLoginLogsMode(logsRes.mode);
    setSessionPolicy(logsRes.data.policy);
  }, []);

  const loadRbac = useCallback(async () => {
    const usersRes = await fetchUsersRbac();
    setUsers(usersRes.data);
    setRbacMode(usersRes.mode);
  }, []);

  const loadAudit = useCallback(async (filters: AuditTrailFilters) => {
    setAuditLoading(true);
    try {
      const auditRes = await fetchAuditTrails(filters);
      setAuditEntries(auditRes.data.items);
      setAuditTotal(auditRes.data.total);
      setAuditImmutable(auditRes.data.immutable);
      setAuditUrsRefs(auditRes.data.urs_ref);
      setAuditMode(auditRes.mode);
    } finally {
      setAuditLoading(false);
    }
  }, []);

  const loadAll = useCallback(async () => {
    setInitialLoading(true);
    try {
      await Promise.all([
        loadOAuthAndLogs(),
        loadRbac(),
        loadAudit(auditFilters),
      ]);
    } finally {
      setInitialLoading(false);
    }
  }, [loadOAuthAndLogs, loadRbac, loadAudit, auditFilters]);

  // Initial workspace hydration
  useEffect(() => {
    let active = true;
    const run = async () => {
      const [providersRes, logsRes, usersRes, auditRes] = await Promise.all([
        fetchOAuthProviders(),
        fetchLoginLogs("ALL"),
        fetchUsersRbac(),
        fetchAuditTrails(INITIAL_AUDIT_FILTERS),
      ]);
      if (!active) return;

      setOauthPayload(providersRes.data);
      setOauthMode(providersRes.mode);
      setLoginLogs(logsRes.data.items);
      setLoginLogsMode(logsRes.mode);
      setSessionPolicy(logsRes.data.policy);
      setUsers(usersRes.data);
      setRbacMode(usersRes.mode);
      setAuditEntries(auditRes.data.items);
      setAuditTotal(auditRes.data.total);
      setAuditImmutable(auditRes.data.immutable);
      setAuditUrsRefs(auditRes.data.urs_ref);
      setAuditMode(auditRes.mode);
      setInitialLoading(false);
    };

    void run();
    return () => {
      active = false;
    };
  }, []);

  // Re-query audit trail when filter inputs change (debounced for search input)
  const isFirstFilterRun = useRef(true);
  useEffect(() => {
    if (isFirstFilterRun.current) {
      isFirstFilterRun.current = false;
      return;
    }

    let cancelled = false;
    const timer = window.setTimeout(() => {
      void (async () => {
        setAuditLoading(true);
        try {
          const res = await fetchAuditTrails(auditFilters);
          if (cancelled) return;
          setAuditEntries(res.data.items);
          setAuditTotal(res.data.total);
          setAuditImmutable(res.data.immutable);
          setAuditUrsRefs(res.data.urs_ref);
          setAuditMode(res.mode);
        } finally {
          if (!cancelled) setAuditLoading(false);
        }
      })();
    }, 220);

    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [auditFilters]);

  const handleRefreshLoginLogs = useCallback(
    async (statusFilter: "ALL" | "SUCCESS" | "FAILED") => {
      const logsRes = await fetchLoginLogs(statusFilter);
      setLoginLogs(logsRes.data.items);
      setLoginLogsMode(logsRes.mode);
      setSessionPolicy(logsRes.data.policy);
    },
    []
  );

  const handlePilotScopeMutated = useCallback(
    ({
      user,
      beforeScope,
      afterScope,
      reason,
    }: {
      user: AdminUserRbacRow;
      beforeScope: UserScopeEntry;
      afterScope: UserScopeEntry;
      reason: string;
    }) => {
      setLocalPilotAuditEntries((prev) => {
        const newEntry: AuditTrailEntry = {
          id: String(1049 + prev.length),
          actor_id: "u-admin-01",
          actor_name: "Gifari Madia (Mode Pilot)",
          actor_role: "ADMINISTRATOR",
          action: "UPDATE",
          entity_type: "user_scopes",
          entity_id: user.id,
          reference_no: `RBAC-PILOT-${Date.now().toString().slice(-4)}`,
          reason,
          before_data: {
            division_code: beforeScope.division_code,
            area_code: beforeScope.area_code,
            can_approve: beforeScope.can_approve,
            can_verify: beforeScope.can_verify,
            can_export: beforeScope.can_export,
          },
          after_data: {
            division_code: afterScope.division_code,
            area_code: afterScope.area_code,
            can_approve: afterScope.can_approve,
            can_verify: afterScope.can_verify,
            can_export: afterScope.can_export,
          },
          ip_address: "127.0.0.1",
          created_at: new Date().toISOString(),
        };
        return [newEntry, ...prev];
      });
    },
    []
  );

  const displayedAuditEntries = useMemo(() => {
    if (auditMode === "live" || localPilotAuditEntries.length === 0) {
      return auditEntries;
    }
    const merged = [...localPilotAuditEntries, ...auditEntries];
    return filterAuditTrailsLocally(merged, auditFilters);
  }, [auditMode, auditEntries, localPilotAuditEntries, auditFilters]);

  const overallMode: DataSourceMode = useMemo(() => {
    const modes = [oauthMode, loginLogsMode, rbacMode, auditMode];
    if (modes.every((m) => m === "live")) return "live";
    if (modes.includes("auth_required") || modes.includes("live")) {
      return modes.includes("auth_required") ? "auth_required" : "pilot_fallback";
    }
    return "pilot_fallback";
  }, [oauthMode, loginLogsMode, rbacMode, auditMode]);

  const handleTabKeyDown = (event: KeyboardEvent<HTMLButtonElement>, index: number) => {
    if (event.key === "ArrowRight") {
      event.preventDefault();
      const next = (index + 1) % TABS.length;
      setActiveTab(TABS[next].id);
      tabRefs.current[next]?.focus();
    } else if (event.key === "ArrowLeft") {
      event.preventDefault();
      const prev = (index - 1 + TABS.length) % TABS.length;
      setActiveTab(TABS[prev].id);
      tabRefs.current[prev]?.focus();
    } else if (event.key === "Home") {
      event.preventDefault();
      setActiveTab(TABS[0].id);
      tabRefs.current[0]?.focus();
    } else if (event.key === "End") {
      event.preventDefault();
      const last = TABS.length - 1;
      setActiveTab(TABS[last].id);
      tabRefs.current[last]?.focus();
    }
  };

  const tabCounts: Record<AdminTabId, number> = {
    oauth: oauthPayload.providers.length,
    rbac: users.reduce((sum, u) => sum + u.scopes.length, 0),
    audit: displayedAuditEntries.length,
  };

  return (
    <div className="space-y-6">
      {/* Header Utama Core Platform Track 1 */}
      <header className="bg-[#081c12] text-white rounded-2xl border border-[#153c26] overflow-hidden shadow-xs">
        <div className="p-5 sm:p-6 flex flex-col md:flex-row md:items-start md:justify-between gap-4">
          <div className="space-y-2 max-w-2xl">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[11px] font-semibold px-2.5 py-0.5 rounded-full bg-[#80bc00]/20 text-[#b7e84d] border border-[#80bc00]/35">
                Track 1 · Core Platform &amp; GxP
              </span>
              <span className="font-mono-tabular text-[11px] px-2 py-0.5 rounded bg-white/10 text-[#d1e7db]">
                URS 1.1 – 1.4 · ALCOA
              </span>
            </div>
            <h2 className="font-display text-xl sm:text-2xl font-bold tracking-tight text-white">
              Konsol Administrasi Auth, RBAC Multi-Divisi &amp; Audit Trail
            </h2>
            <p className="text-xs sm:text-sm text-[#b9d8c8] leading-relaxed">
              PT Bintang Toedjoe Site Pulogadung — Pengelolaan penyedia OAuth2/OIDC SSO,
              kebijakan lockout sesi, matriks hak akses 4 Divisi Engineering, serta jejak
              audit immutable berstandar GxP/ALCOA.
            </p>
          </div>

          <div className="flex flex-row md:flex-col items-center md:items-end justify-between gap-3 shrink-0">
            <WibClock />
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                disabled={initialLoading}
                onClick={() => void loadAll()}
                className="px-3 py-1.5 rounded-lg text-xs font-semibold bg-[#153c26] text-white border border-white/15 hover:bg-[#1f5336] disabled:opacity-60 transition-colors"
              >
                {initialLoading ? "Memuat..." : "Muat Ulang Data"}
              </button>
            </div>
          </div>
        </div>

        {/* Status Koneksi / Mode Pilot Indicator Bar */}
        <div className="px-5 sm:px-6 py-3 bg-[#0d2618] border-t border-white/10 flex flex-wrap items-center justify-between gap-3 text-xs">
          {overallMode === "live" ? (
            <div className="flex items-center gap-2 text-[#b7e84d]">
              <span className="h-2 w-2 rounded-full bg-[#80bc00]" aria-hidden="true" />
              <span className="font-semibold">Terhubung ke API Backend Live</span>
              <span className="text-[#b9d8c8] hidden sm:inline">
                · Seluruh perubahan tersimpan langsung ke server CMMS.
              </span>
            </div>
          ) : overallMode === "auth_required" ? (
            <div className="flex flex-wrap items-center gap-2 text-amber-200">
              <span className="h-2 w-2 rounded-full bg-amber-400" aria-hidden="true" />
              <span className="font-semibold">
                Backend Aktif · Sesi Admin Diperlukan untuk Data Live
              </span>
              <Link
                href="/login?next=/admin"
                className="underline font-semibold text-[#b7e84d] hover:text-white"
              >
                Masuk di Portal Login →
              </Link>
            </div>
          ) : (
            <div className="flex flex-wrap items-center gap-2 text-amber-200">
              <span className="h-2 w-2 rounded-full bg-amber-400" aria-hidden="true" />
              <span className="font-semibold">Mode Pilot Lokal / Backend Offline</span>
              <span className="text-[#b9d8c8]">
                · Menampilkan data simulasi interaktif; otomatis tersambung saat backend aktif.
              </span>
            </div>
          )}

          <span className="font-mono-tabular text-[11px] text-[#b9d8c8]">
            PIC: Gifari (IT) · Site Pulogadung
          </span>
        </div>
      </header>

      {/* Navigasi 3 Tab Utama */}
      <div
        role="tablist"
        aria-label="Navigasi modul Core Platform Admin"
        className="grid grid-cols-1 md:grid-cols-3 gap-2.5"
      >
        {TABS.map((tab, index) => {
          const isSelected = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              ref={(el) => {
                tabRefs.current[index] = el;
              }}
              id={`tab-${tab.id}`}
              type="button"
              role="tab"
              aria-selected={isSelected}
              aria-controls={`panel-${tab.id}`}
              tabIndex={isSelected ? 0 : -1}
              onClick={() => setActiveTab(tab.id)}
              onKeyDown={(e) => handleTabKeyDown(e, index)}
              className={`text-left rounded-xl border p-3.5 transition-colors shadow-xs ${
                isSelected
                  ? "bg-white border-[#15803d] ring-1 ring-[#15803d]/30"
                  : "bg-[#f8faf9] border-[#e2e8f0] hover:bg-white hover:border-[#cbd5e1]"
              }`}
            >
              <div className="flex items-center justify-between gap-2">
                <span
                  className={`font-mono-tabular text-[11px] font-semibold px-2 py-0.5 rounded-full border ${
                    isSelected
                      ? "bg-[#f0fdf4] text-[#15803d] border-[#bbf7d0]"
                      : "bg-white text-[#475569] border-[#e2e8f0]"
                  }`}
                >
                  {tab.urs}
                </span>
                <span className="font-mono-tabular text-xs font-bold text-[#0f172a]">
                  {tabCounts[tab.id]}
                </span>
              </div>
              <p className="font-display text-sm font-bold text-[#0f172a] mt-2">
                {tab.label}
              </p>
              <p className="text-[11px] text-[#64748b] mt-0.5">{tab.shortDesc}</p>
            </button>
          );
        })}
      </div>

      {/* Konten Tab Aktif */}
      <div
        id="panel-oauth"
        role="tabpanel"
        aria-labelledby="tab-oauth"
        hidden={activeTab !== "oauth"}
      >
        {activeTab === "oauth" && (
          <OAuthSessionPanel
            oauthPayload={oauthPayload}
            oauthMode={oauthMode}
            loginLogs={loginLogs}
            loginLogsMode={loginLogsMode}
            sessionPolicy={sessionPolicy}
            loading={initialLoading}
            onRefreshLoginLogs={handleRefreshLoginLogs}
            onOAuthCallbackSucceeded={loadAll}
          />
        )}
      </div>

      <div
        id="panel-rbac"
        role="tabpanel"
        aria-labelledby="tab-rbac"
        hidden={activeTab !== "rbac"}
      >
        {activeTab === "rbac" && (
          <AdminRbacMatrixPanel
            users={users}
            mode={rbacMode}
            loading={initialLoading}
            onUsersChange={setUsers}
            onPilotScopeMutated={handlePilotScopeMutated}
            onLiveScopeSaved={() => loadAudit(auditFilters)}
          />
        )}
      </div>

      <div
        id="panel-audit"
        role="tabpanel"
        aria-labelledby="tab-audit"
        hidden={activeTab !== "audit"}
      >
        {activeTab === "audit" && (
          <AdminAuditTrailPanel
            entries={displayedAuditEntries}
            total={
              auditMode === "live"
                ? auditTotal
                : auditTotal + localPilotAuditEntries.length
            }
            immutable={auditImmutable}
            ursRefs={auditUrsRefs}
            mode={auditMode}
            loading={auditLoading || initialLoading}
            filters={auditFilters}
            onFiltersChange={setAuditFilters}
            onRefresh={() => loadAudit(auditFilters)}
          />
        )}
      </div>
    </div>
  );
}
