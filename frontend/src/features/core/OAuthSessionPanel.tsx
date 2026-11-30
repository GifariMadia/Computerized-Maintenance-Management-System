"use client";

import { useState } from "react";
import { formatWIB } from "@/lib/api-client";
import {
  isSafeHttpUrl,
  startOAuthFlow,
  testOAuthCallback,
  type DataSourceMode,
  type LoginLogEntry,
  type OAuthCallbackResult,
  type OAuthProvider,
  type OAuthProvidersPayload,
  type OAuthStartResult,
  type SessionPolicy,
} from "./admin-core-api";

interface OAuthSessionPanelProps {
  oauthPayload: OAuthProvidersPayload;
  oauthMode: DataSourceMode;
  loginLogs: LoginLogEntry[];
  loginLogsMode: DataSourceMode;
  sessionPolicy: SessionPolicy;
  loading: boolean;
  onRefreshLoginLogs: (statusFilter: "ALL" | "SUCCESS" | "FAILED") => Promise<void>;
  onOAuthCallbackSucceeded?: () => Promise<void>;
}

function providerStatusBadge(provider: OAuthProvider): {
  label: string;
  className: string;
} {
  if (!provider.enabled || provider.status === "CONFIG_REQUIRED" || provider.status === "DISABLED") {
    return {
      label: "Perlu Konfigurasi",
      className: "bg-slate-100 text-slate-600 border-slate-200",
    };
  }
  if (provider.pilot_mode || provider.status === "PILOT_READY") {
    return {
      label: "Siap Pilot (PKCE)",
      className: "bg-[#f0fdf4] text-[#15803d] border-[#bbf7d0]",
    };
  }
  return {
    label: "Aktif",
    className: "bg-[#f0fdf4] text-[#15803d] border-[#bbf7d0]",
  };
}

export function OAuthSessionPanel({
  oauthPayload,
  oauthMode,
  loginLogs,
  loginLogsMode,
  sessionPolicy,
  loading,
  onRefreshLoginLogs,
  onOAuthCallbackSucceeded,
}: OAuthSessionPanelProps) {
  const [startingProviderId, setStartingProviderId] = useState<string | null>(null);
  const [startResult, setStartResult] = useState<OAuthStartResult | null>(null);
  const [callbackLoading, setCallbackLoading] = useState(false);
  const [callbackCode, setCallbackCode] = useState("");
  const [callbackEmail, setCallbackEmail] = useState("gifari.madia@bintangtoedjoe.com");
  const [callbackResult, setCallbackResult] = useState<OAuthCallbackResult | null>(null);
  const [copiedField, setCopiedField] = useState<string | null>(null);
  const [logFilter, setLogFilter] = useState<"ALL" | "SUCCESS" | "FAILED">("ALL");
  const [refreshingLogs, setRefreshingLogs] = useState(false);

  const handleStartOAuth = async (providerId: string) => {
    setStartingProviderId(providerId);
    setCallbackResult(null);
    try {
      const result = await startOAuthFlow(providerId);
      setStartResult(result);
      setCallbackCode(result.pilot_code_hint ?? "pilot-auth-code-bt-001");
    } finally {
      setStartingProviderId(null);
    }
  };

  const handleTestCallback = async () => {
    if (!startResult) return;
    setCallbackLoading(true);
    try {
      const result = await testOAuthCallback(startResult.provider, {
        state: startResult.state,
        code: callbackCode.trim() || "pilot-auth-code-bt-001",
        email: callbackEmail.trim() || undefined,
      });
      setCallbackResult(result);
      if (result.authenticated && result.mode === "live" && onOAuthCallbackSucceeded) {
        await onOAuthCallbackSucceeded();
      }
    } finally {
      setCallbackLoading(false);
    }
  };

  const handleCopy = async (field: string, value: string) => {
    try {
      await navigator.clipboard.writeText(value);
      setCopiedField(field);
      window.setTimeout(() => setCopiedField(null), 1800);
    } catch {
      // Clipboard unavailable in restricted browser context.
    }
  };

  const handleLogFilterChange = async (next: "ALL" | "SUCCESS" | "FAILED") => {
    setLogFilter(next);
    setRefreshingLogs(true);
    try {
      await onRefreshLoginLogs(next);
    } finally {
      setRefreshingLogs(false);
    }
  };

  const filteredLogs = loginLogs.filter((entry) => {
    if (logFilter === "SUCCESS") return entry.succeeded;
    if (logFilter === "FAILED") return !entry.succeeded;
    return true;
  });

  return (
    <div className="space-y-6">
      {/* Kebijakan Keamanan Sesi Aktif (URS 1.1 & 1.3) */}
      <section aria-labelledby="session-policy-heading">
        <div className="flex flex-wrap items-center justify-between gap-2 mb-3">
          <div>
            <h3
              id="session-policy-heading"
              className="font-display text-base font-bold text-[#0f172a]"
            >
              Kebijakan Keamanan Sesi &amp; Lockout (URS 1.1)
            </h3>
            <p className="text-xs text-[#475569] mt-0.5">
              Parameter keamanan wajib yang ditegakkan oleh layanan autentikasi backend CMMS.
            </p>
          </div>
          <span className="font-mono-tabular text-[11px] px-2.5 py-1 rounded-full bg-[#f8faf9] text-[#334155] border border-[#cbd5e1]">
            PKCE: {oauthPayload.pkce_method || "S256"} · Cookie HttpOnly
          </span>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-3">
          <div className="bg-white border border-[#e2e8f0] rounded-xl p-4 shadow-xs">
            <p className="text-xs font-medium text-[#475569]">Lockout Percobaan Gagal</p>
            <p className="font-display text-xl font-bold text-[#0f172a] mt-1 font-mono-tabular">
              {sessionPolicy.max_failed_attempts}× Gagal / {sessionPolicy.lockout_minutes} Menit
            </p>
            <p className="text-[11px] text-[#64748b] mt-1.5">
              Mengembalikan HTTP 423 <code className="font-mono-tabular">ACCOUNT_LOCKED</code>
            </p>
          </div>

          <div className="bg-white border border-[#e2e8f0] rounded-xl p-4 shadow-xs">
            <p className="text-xs font-medium text-[#475569]">Batas Waktu Sesi (Timeout)</p>
            <p className="font-display text-xl font-bold text-[#0f172a] mt-1 font-mono-tabular">
              {sessionPolicy.session_timeout_minutes} Menit
            </p>
            <p className="text-[11px] text-[#64748b] mt-1.5">
              Sesi berakhir otomatis tanpa aktivitas (URS 1.1)
            </p>
          </div>

          <div className="bg-white border border-[#e2e8f0] rounded-xl p-4 shadow-xs">
            <p className="text-xs font-medium text-[#475569]">Zona Waktu Operasional</p>
            <p className="font-display text-xl font-bold text-[#0f172a] mt-1">
              WIB (UTC+7)
            </p>
            <p className="text-[11px] text-[#64748b] mt-1.5 font-mono-tabular">
              {sessionPolicy.timezone} · sinkron audit ALCOA
            </p>
          </div>

          <div className="bg-white border border-[#e2e8f0] rounded-xl p-4 shadow-xs">
            <p className="text-xs font-medium text-[#475569]">Anti Duplikasi (URS 1.3)</p>
            <p className="font-display text-xl font-bold text-[#15803d] mt-1">
              Idempotency Aktif
            </p>
            <p className="text-[11px] text-[#64748b] mt-1.5">
              Header <code className="font-mono-tabular">Idempotency-Key</code> pada mutasi
            </p>
          </div>
        </div>
      </section>

      {/* Penyedia OAuth2 / OIDC SSO */}
      <section aria-labelledby="oauth-providers-heading" className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3
              id="oauth-providers-heading"
              className="font-display text-base font-bold text-[#0f172a]"
            >
              Penyedia OAuth2 / OIDC Single Sign-On
            </h3>
            <p className="text-xs text-[#475569] mt-0.5">
              Endpoint <code className="font-mono-tabular">GET /api/v1/auth/oauth/providers</code>{" "}
              &amp; uji inisiasi PKCE <code className="font-mono-tabular">GET /api/v1/auth/oauth/{"{provider}"}/start</code>.
            </p>
          </div>
          <span
            className={`text-[11px] font-medium px-2.5 py-1 rounded-full border ${
              oauthMode === "live"
                ? "bg-[#f0fdf4] text-[#15803d] border-[#bbf7d0]"
                : "bg-[#fffbeb] text-[#92400e] border-[#fde68a]"
            }`}
          >
            {oauthMode === "live"
              ? "Sumber: API Backend Live"
              : "Sumber: Mode Pilot Lokal"}
          </span>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          {oauthPayload.providers.map((provider) => {
            const badge = providerStatusBadge(provider);
            const isStarting = startingProviderId === provider.id;
            const isSelected = startResult?.provider === provider.id;

            return (
              <article
                key={provider.id}
                className={`bg-white rounded-xl border p-4 flex flex-col justify-between transition-colors shadow-xs ${
                  isSelected
                    ? "border-[#527a00] ring-1 ring-[#80bc00]/40"
                    : "border-[#e2e8f0]"
                }`}
              >
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <span className="font-mono-tabular text-[11px] font-semibold px-2 py-0.5 rounded bg-[#081c12] text-[#b7e84d]">
                      {provider.id}
                    </span>
                    <span
                      className={`text-[11px] font-semibold px-2 py-0.5 rounded-full border ${badge.className}`}
                    >
                      {badge.label}
                    </span>
                  </div>

                  <h4 className="font-display font-bold text-sm text-[#0f172a] mt-3">
                    {provider.name}
                  </h4>
                  <p className="text-xs text-[#475569] mt-1 leading-relaxed">
                    {provider.description}
                  </p>

                  <dl className="mt-3 pt-3 border-t border-[#e2e8f0] space-y-1.5 text-xs">
                    <div className="flex items-center justify-between gap-2">
                      <dt className="text-[#64748b]">Protokol</dt>
                      <dd className="font-medium text-[#0f172a] text-right">
                        {provider.protocol}
                      </dd>
                    </div>
                    <div className="flex items-start justify-between gap-2">
                      <dt className="text-[#64748b] shrink-0">Issuer</dt>
                      <dd
                        className="font-mono-tabular text-[11px] text-[#334155] truncate max-w-[190px]"
                        title={provider.issuer}
                      >
                        {provider.issuer}
                      </dd>
                    </div>
                    <div className="flex flex-wrap gap-1 pt-1">
                      {provider.scopes.map((scope) => (
                        <span
                          key={scope}
                          className="font-mono-tabular text-[10px] px-1.5 py-0.5 rounded bg-[#f3f5f4] text-[#334155] border border-[#e2e8f0]"
                        >
                          {scope}
                        </span>
                      ))}
                    </div>
                  </dl>
                </div>

                <div className="mt-4 pt-3 border-t border-[#e2e8f0]">
                  <button
                    type="button"
                    disabled={!provider.enabled || isStarting || loading}
                    onClick={() => handleStartOAuth(provider.id)}
                    className={`w-full inline-flex items-center justify-center gap-2 px-3 py-2 rounded-lg text-xs font-semibold transition-colors ${
                      provider.enabled
                        ? "bg-[#153c26] text-white hover:bg-[#0d2618] disabled:opacity-60"
                        : "bg-slate-100 text-slate-400 border border-slate-200"
                    }`}
                  >
                    {isStarting ? (
                      <>
                        <span
                          className="h-3.5 w-3.5 rounded-full border-2 border-white/40 border-t-white animate-spin"
                          aria-hidden="true"
                        />
                        Membuat State &amp; PKCE...
                      </>
                    ) : provider.enabled ? (
                      <>
                        <svg
                          className="h-3.5 w-3.5"
                          viewBox="0 0 20 20"
                          fill="none"
                          stroke="currentColor"
                          strokeWidth="1.8"
                          aria-hidden="true"
                        >
                          <path
                            d="M11 3h6v6M17 3l-7 7M9 5H5a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2v-4"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                          />
                        </svg>
                        Uji Alur OAuth2 (Start Flow)
                      </>
                    ) : (
                      "Konfigurasi Env Diperlukan"
                    )}
                  </button>
                </div>
              </article>
            );
          })}
        </div>

        {/* Hasil Uji Start Flow & Pilot Callback Verification */}
        {startResult && (
          <div
            className="bg-[#f8faf9] border border-[#bbf7d0] rounded-xl p-4 space-y-4"
            role="region"
            aria-label="Hasil pengujian alur OAuth2 PKCE"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <span className="h-2.5 w-2.5 rounded-full bg-[#15803d]" aria-hidden="true" />
                <h4 className="font-display text-sm font-bold text-[#0f172a]">
                  Inisiasi OAuth2 Berhasil — {startResult.provider_name}
                </h4>
                <span className="font-mono-tabular text-[11px] px-2 py-0.5 rounded bg-white border border-[#cbd5e1] text-[#334155]">
                  {startResult.mode === "live" ? "Backend Live" : "Simulasi Pilot"}
                </span>
              </div>
              <button
                type="button"
                onClick={() => {
                  setStartResult(null);
                  setCallbackResult(null);
                }}
                className="text-xs font-medium text-[#475569] hover:text-[#0f172a] px-2 py-1 rounded hover:bg-white"
              >
                Tutup Panel
              </button>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-3 text-xs">
              <div className="bg-white border border-[#e2e8f0] rounded-lg p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[#64748b] font-medium">State Token (CSRF Protection)</span>
                  <button
                    type="button"
                    onClick={() => handleCopy("state", startResult.state)}
                    className="text-[11px] font-semibold text-[#15803d] hover:underline"
                  >
                    {copiedField === "state" ? "Disalin" : "Salin"}
                  </button>
                </div>
                <p className="font-mono-tabular text-[11px] text-[#0f172a] mt-1 break-all">
                  {startResult.state}
                </p>
              </div>

              <div className="bg-white border border-[#e2e8f0] rounded-lg p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[#64748b] font-medium">
                    PKCE Challenge ({startResult.code_challenge_method})
                  </span>
                  <span className="font-mono-tabular text-[11px] text-[#475569]">
                    Berlaku s.d. {formatWIB(startResult.expires_at)}
                  </span>
                </div>
                <p className="font-mono-tabular text-[11px] text-[#0f172a] mt-1 break-all">
                  {startResult.code_challenge ?? "Dikelola sisi server (S256)"}
                </p>
              </div>
            </div>

            <div className="bg-white border border-[#e2e8f0] rounded-lg p-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs font-medium text-[#64748b]">
                  Authorization URL
                </span>
                <div className="flex items-center gap-3">
                  <button
                    type="button"
                    onClick={() => handleCopy("auth_url", startResult.authorization_url)}
                    className="text-[11px] font-semibold text-[#15803d] hover:underline"
                  >
                    {copiedField === "auth_url" ? "URL Disalin" : "Salin URL"}
                  </button>
                  {isSafeHttpUrl(startResult.authorization_url) && (
                    <a
                      href={startResult.authorization_url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="text-[11px] font-semibold text-[#0f172a] underline hover:text-[#15803d]"
                    >
                      Buka URL Otorisasi ↗
                    </a>
                  )}
                </div>
              </div>
              <p className="font-mono-tabular text-[11px] text-[#334155] mt-1 break-all">
                {startResult.authorization_url}
              </p>
            </div>

            {/* Pilot Callback Tester */}
            <div className="bg-white border border-[#e2e8f0] rounded-lg p-3 space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <p className="text-xs font-semibold text-[#0f172a]">
                    Uji Validasi Callback Pilot (POST /api/v1/auth/oauth/{startResult.provider}/callback)
                  </p>
                  <p className="text-[11px] text-[#64748b]">
                    Memverifikasi kecocokan <code className="font-mono-tabular">state</code> +{" "}
                    <code className="font-mono-tabular">code</code> untuk penerbitan sesi JWT &amp; pencatatan audit login.
                  </p>
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
                <label className="block">
                  <span className="block text-[11px] font-medium text-[#475569] mb-1">
                    Authorization Code (Pilot)
                  </span>
                  <input
                    type="text"
                    value={callbackCode}
                    onChange={(e) => setCallbackCode(e.target.value)}
                    className="w-full rounded-lg border border-[#cbd5e1] px-2.5 py-1.5 text-xs font-mono-tabular text-[#0f172a]"
                  />
                </label>

                <label className="block">
                  <span className="block text-[11px] font-medium text-[#475569] mb-1">
                    Email Pemetaan Akun CMMS
                  </span>
                  <input
                    type="email"
                    value={callbackEmail}
                    onChange={(e) => setCallbackEmail(e.target.value)}
                    className="w-full rounded-lg border border-[#cbd5e1] px-2.5 py-1.5 text-xs text-[#0f172a]"
                  />
                </label>

                <div className="flex items-end">
                  <button
                    type="button"
                    disabled={callbackLoading}
                    onClick={handleTestCallback}
                    className="w-full px-3 py-1.5 rounded-lg text-xs font-semibold bg-[#15803d] text-white hover:bg-[#166534] disabled:opacity-60 transition-colors"
                  >
                    {callbackLoading ? "Memverifikasi Callback..." : "Uji Callback & Terbitkan Sesi"}
                  </button>
                </div>
              </div>

              {callbackResult && (
                <div
                  role="status"
                  className={`rounded-lg border px-3 py-2 text-xs ${
                    callbackResult.authenticated
                      ? "bg-[#f0fdf4] border-[#bbf7d0] text-[#166534]"
                      : "bg-[#fef2f2] border-[#fecaca] text-[#991b1b]"
                  }`}
                >
                  <p className="font-semibold">{callbackResult.message}</p>
                  {callbackResult.authenticated && (
                    <p className="mt-1 font-mono-tabular text-[11px]">
                      Pengguna: {callbackResult.username ?? "-"} ({callbackResult.role ?? "-"}) ·{" "}
                      Email: {callbackResult.email ?? "-"} · Kedaluwarsa:{" "}
                      {formatWIB(callbackResult.expires_at)}
                    </p>
                  )}
                </div>
              )}
            </div>
          </div>
        )}
      </section>

      {/* Log Percobaan Login Terbaru (URS 1.1b) */}
      <section aria-labelledby="login-logs-heading" className="bg-white border border-[#e2e8f0] rounded-xl shadow-xs overflow-hidden">
        <div className="p-4 border-b border-[#e2e8f0] flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3
              id="login-logs-heading"
              className="font-display text-base font-bold text-[#0f172a]"
            >
              Riwayat Percobaan Login Terbaru (URS 1.1b)
            </h3>
            <p className="text-xs text-[#475569] mt-0.5">
              Pencatatan seluruh percobaan masuk berhasil maupun gagal beserta status lockout.
              {loginLogsMode === "auth_required" && (
                <span className="ml-1 text-[#92400e] font-medium">
                  (Menampilkan pratinjau pilot — masuk sebagai Admin untuk data live.)
                </span>
              )}
            </p>
          </div>

          <div className="flex items-center gap-1.5" role="group" aria-label="Filter status login">
            {(
              [
                { key: "ALL", label: "Semua" },
                { key: "SUCCESS", label: "Berhasil" },
                { key: "FAILED", label: "Gagal / Lockout" },
              ] as const
            ).map((opt) => (
              <button
                key={opt.key}
                type="button"
                disabled={refreshingLogs}
                onClick={() => handleLogFilterChange(opt.key)}
                aria-pressed={logFilter === opt.key}
                className={`px-2.5 py-1 rounded-lg text-xs font-medium border transition-colors ${
                  logFilter === opt.key
                    ? "bg-[#153c26] text-white border-[#153c26]"
                    : "bg-white text-[#334155] border-[#cbd5e1] hover:bg-[#f8faf9]"
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse text-xs">
            <thead>
              <tr className="bg-[#f8faf9] border-b border-[#e2e8f0] text-[#475569]">
                <th scope="col" className="py-2.5 px-4 font-semibold">Waktu (WIB)</th>
                <th scope="col" className="py-2.5 px-4 font-semibold">Identitas / Pengguna</th>
                <th scope="col" className="py-2.5 px-4 font-semibold">Status</th>
                <th scope="col" className="py-2.5 px-4 font-semibold">Alasan / Keterangan</th>
                <th scope="col" className="py-2.5 px-4 font-semibold">Alamat IP &amp; Perangkat</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#e2e8f0]">
              {filteredLogs.length === 0 ? (
                <tr>
                  <td colSpan={5} className="py-8 px-4 text-center text-[#64748b]">
                    Tidak ada riwayat login yang cocok dengan filter status saat ini.
                  </td>
                </tr>
              ) : (
                filteredLogs.map((log) => (
                  <tr key={log.id} className="hover:bg-[#f8faf9] transition-colors">
                    <td className="py-3 px-4 font-mono-tabular whitespace-nowrap text-[#334155]">
                      {formatWIB(log.occurred_at)}
                    </td>
                    <td className="py-3 px-4">
                      <div className="font-semibold text-[#0f172a] font-mono-tabular">
                        {log.username_input}
                      </div>
                      {log.full_name && (
                        <div className="text-[11px] text-[#64748b]">{log.full_name}</div>
                      )}
                    </td>
                    <td className="py-3 px-4 whitespace-nowrap">
                      {log.succeeded ? (
                        <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-semibold bg-[#f0fdf4] text-[#15803d] border border-[#bbf7d0]">
                          <span className="h-1.5 w-1.5 rounded-full bg-[#15803d]" aria-hidden="true" />
                          Berhasil
                        </span>
                      ) : (
                        <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-semibold bg-[#fef2f2] text-[#991b1b] border border-[#fecaca]">
                          <span className="h-1.5 w-1.5 rounded-full bg-[#dc2626]" aria-hidden="true" />
                          Gagal
                        </span>
                      )}
                    </td>
                    <td className="py-3 px-4 text-[#334155]">
                      {log.failure_reason ? (
                        <span className="font-mono-tabular text-[11px] text-[#991b1b]">
                          {log.failure_reason}
                        </span>
                      ) : (
                        <span className="text-[#475569]">Sesi terverifikasi (URS 1.1)</span>
                      )}
                    </td>
                    <td className="py-3 px-4 text-[#475569]">
                      <div className="font-mono-tabular text-[11px] text-[#0f172a]">
                        {log.ip_address ?? "-"}
                      </div>
                      <div className="text-[11px] text-[#64748b] max-w-xs truncate" title={log.user_agent ?? undefined}>
                        {log.user_agent ?? "-"}
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
