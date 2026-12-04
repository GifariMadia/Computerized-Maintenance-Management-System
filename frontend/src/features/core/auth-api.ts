import { apiFetchWithStatus } from "@/lib/api-client";
import type { LoginRequest, LoginResponse } from "@/lib/types";

export const MAX_LOGIN_ATTEMPTS = 3;
export const DEFAULT_LOCKOUT_MINUTES = 15;
export const SESSION_TIMEOUT_MINUTES = 60;

const REMEMBERED_IDENTIFIER_KEY = "cmms_remembered_identifier";
const LOCKOUT_STORAGE_PREFIX = "cmms_lockout_until:";
const PILOT_SESSION_STORAGE_KEY = "cmms_pilot_session";

export function isPilotLoginAllowed(): boolean {
  return (
    process.env.NODE_ENV === "development" &&
    process.env.NEXT_PUBLIC_ENABLE_PILOT_LOGIN === "true" &&
    typeof window !== "undefined" &&
    ["localhost", "127.0.0.1", "[::1]"].includes(window.location.hostname)
  );
}

function buildPilotLoginResponse(identifier: string): LoginResponse {
  const cleanId = identifier.trim();
  const displayName = cleanId
    .split(/[._-]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(" ");

  return {
    user: {
      id: "pilot-local-user",
      employee_id: cleanId.toUpperCase(),
      username: cleanId.toLowerCase(),
      full_name: displayName || cleanId,
      email: `${cleanId.toLowerCase().replace(/[^a-z0-9._-]/g, "") || "user"}@bintangtoedjoe.local`,
      role: "ADMINISTRATOR",
      scopes: [
        {
          division_code: "MAINTENANCE",
          division_name: "Maintenance",
          can_approve: true,
          can_verify: true,
          can_export: true,
        },
        {
          division_code: "UTILITY",
          division_name: "Utility",
          can_approve: true,
          can_verify: true,
          can_export: true,
        },
        {
          division_code: "BUILDING",
          division_name: "Building Maintenance",
          can_approve: true,
          can_verify: true,
          can_export: true,
        },
        {
          division_code: "SPARE_PART",
          division_name: "Spare Part",
          can_approve: true,
          can_verify: true,
          can_export: true,
        },
      ],
      last_login_at: new Date().toISOString(),
    },
    expires_at: new Date(Date.now() + SESSION_TIMEOUT_MINUTES * 60 * 1000).toISOString(),
    session_timeout_minutes: SESSION_TIMEOUT_MINUTES,
  };
}

export function savePilotSession(data: LoginResponse): void {
  if (typeof window === "undefined") return;
  try {
    window.sessionStorage.setItem(PILOT_SESSION_STORAGE_KEY, JSON.stringify(data));
  } catch {
    // Ignore restricted browser storage environments.
  }
}

export function loadPilotSession(): LoginResponse | null {
  if (!isPilotLoginAllowed()) return null;
  try {
    const raw = window.sessionStorage.getItem(PILOT_SESSION_STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as LoginResponse;
    if (!parsed?.user?.username) return null;
    const expiry = Date.parse(parsed.expires_at);
    if (!Number.isFinite(expiry) || expiry <= Date.now()) {
      clearPilotSession();
      return null;
    }
    return parsed;
  } catch {
    return null;
  }
}

export function clearPilotSession(): void {
  if (typeof window === "undefined") return;
  try {
    window.sessionStorage.removeItem(PILOT_SESSION_STORAGE_KEY);
  } catch {
    // Ignore restricted browser storage environments.
  }
}

export async function submitLogout(): Promise<boolean> {
  if (loadPilotSession()) {
    clearPilotSession();
    return true;
  }
  try {
    const result = await apiFetchWithStatus("/auth/logout", { method: "POST" });
    return result.status >= 200 && result.status < 300 && result.envelope.success;
  } catch {
    return false;
  }
}

export type LoginOutcome =
  | {
      ok: true;
      mode: "live" | "pilot";
      data: LoginResponse;
    }
  | {
      ok: false;
      kind:
        | "invalid_credentials"
        | "account_locked"
        | "account_inactive"
        | "rate_limited"
        | "endpoint_not_ready"
        | "network_error"
        | "server_error";
      message: string;
      remainingAttempts?: number;
      lockedUntilIso?: string;
      fieldErrors?: Record<string, string>;
    };

export async function submitLogin(payload: LoginRequest): Promise<LoginOutcome> {
  try {
    const { status, envelope } = await apiFetchWithStatus<LoginResponse>(
      "/auth/login",
      {
        method: "POST",
        body: JSON.stringify(payload),
      }
    );

    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      clearPilotSession();
      return { ok: true, mode: "live", data: envelope.data };
    }

    const code = envelope.error?.code ?? "";
    const message = envelope.error?.message;

    if (status === 423 || code === "ACCOUNT_LOCKED") {
      const lockoutMinutes =
        envelope.error?.lockout_minutes ?? DEFAULT_LOCKOUT_MINUTES;
      const lockedUntilIso =
        envelope.error?.locked_until ??
        new Date(Date.now() + lockoutMinutes * 60 * 1000).toISOString();

      return {
        ok: false,
        kind: "account_locked",
        message:
          message ||
          `Akun dikunci sementara selama ${lockoutMinutes} menit karena ${MAX_LOGIN_ATTEMPTS} kali percobaan gagal (URS 1.1).`,
        lockedUntilIso,
      };
    }

    if (status === 401 || code === "INVALID_CREDENTIALS") {
      return {
        ok: false,
        kind: "invalid_credentials",
        message:
          message ||
          "Username, NIK, atau kata sandi tidak sesuai. Periksa kembali kredensial Anda.",
        remainingAttempts: envelope.error?.remaining_attempts,
        fieldErrors: envelope.error?.fields,
      };
    }

    if (status === 403 || code === "ACCOUNT_INACTIVE") {
      return {
        ok: false,
        kind: "account_inactive",
        message:
          message ||
          "Akun Anda berstatus nonaktif. Hubungi Administrator IT untuk verifikasi status akun.",
      };
    }

    if (status === 429 || code === "RATE_LIMITED") {
      return {
        ok: false,
        kind: "rate_limited",
        message:
          message ||
          "Terlalu banyak permintaan masuk dalam waktu singkat. Tunggu beberapa saat sebelum mencoba lagi.",
      };
    }

    if (status === 404 || code === "ENDPOINT_NOT_READY") {
      if (isPilotLoginAllowed()) {
        const pilotData = buildPilotLoginResponse(payload.identifier);
        savePilotSession(pilotData);
        return { ok: true, mode: "pilot", data: pilotData };
      }
      return {
        ok: false,
        kind: "endpoint_not_ready",
        message:
          "Endpoint POST /api/v1/auth/login belum aktif di server backend. Halaman login siap terhubung segera setelah layanan autentikasi dijalankan.",
      };
    }

    return {
      ok: false,
      kind: "server_error",
      message:
        message ||
        "Terjadi gangguan saat memproses permintaan masuk. Coba kembali beberapa saat lagi.",
      fieldErrors: envelope.error?.fields,
    };
  } catch {
    if (isPilotLoginAllowed()) {
      const pilotData = buildPilotLoginResponse(payload.identifier);
      savePilotSession(pilotData);
      return { ok: true, mode: "pilot", data: pilotData };
    }
    return {
      ok: false,
      kind: "network_error",
      message:
        "Server API CMMS tidak dapat dijangkau. Pastikan layanan backend aktif dan koneksi jaringan internal stabil.",
    };
  }
}

export function loadRememberedIdentifier(): string {
  if (typeof window === "undefined") return "";
  try {
    return window.localStorage.getItem(REMEMBERED_IDENTIFIER_KEY) ?? "";
  } catch {
    return "";
  }
}

export function saveRememberedIdentifier(identifier: string, remember: boolean): void {
  if (typeof window === "undefined") return;
  try {
    if (remember && identifier.trim()) {
      window.localStorage.setItem(REMEMBERED_IDENTIFIER_KEY, identifier.trim());
    } else {
      window.localStorage.removeItem(REMEMBERED_IDENTIFIER_KEY);
    }
  } catch {
    // Ignore restricted browser storage environments.
  }
}

export function readPersistedLockout(identifier: string): string | null {
  if (typeof window === "undefined") return null;
  const normalized = identifier.trim().toLowerCase();
  if (!normalized) return null;
  try {
    const raw = window.sessionStorage.getItem(`${LOCKOUT_STORAGE_PREFIX}${normalized}`);
    if (!raw) return null;
    const ms = Date.parse(raw);
    if (Number.isNaN(ms) || ms <= Date.now()) {
      window.sessionStorage.removeItem(`${LOCKOUT_STORAGE_PREFIX}${normalized}`);
      return null;
    }
    return raw;
  } catch {
    return null;
  }
}

export function persistLockout(identifier: string, lockedUntilIso: string | null): void {
  if (typeof window === "undefined") return;
  const normalized = identifier.trim().toLowerCase();
  if (!normalized) return;
  try {
    const key = `${LOCKOUT_STORAGE_PREFIX}${normalized}`;
    if (lockedUntilIso) {
      window.sessionStorage.setItem(key, lockedUntilIso);
    } else {
      window.sessionStorage.removeItem(key);
    }
  } catch {
    // Ignore restricted browser storage environments.
  }
}

/**
 * Only allow relative internal paths to prevent open-redirect vulnerabilities.
 */
export function sanitizeRedirectPath(rawNext: string | null): string {
  if (!rawNext) return "/";
  const trimmed = rawNext.trim();
  if (
    !trimmed.startsWith("/") ||
    trimmed.startsWith("//") ||
    trimmed.startsWith("/login")
  ) {
    return "/";
  }
  return trimmed;
}

export interface SessionNotice {
  tone: "warning" | "info";
  title: string;
  body: string;
}

export function resolveSessionNotice(reason: string | null): SessionNotice | null {
  switch (reason) {
    case "session_expired":
      return {
        tone: "warning",
        title: "Sesi berakhir otomatis",
        body: `Tidak ada aktivitas selama ${SESSION_TIMEOUT_MINUTES} menit (URS 1.1). Masuk kembali untuk melanjutkan pekerjaan.`,
      };
    case "unauthorized":
      return {
        tone: "warning",
        title: "Autentikasi diperlukan",
        body: "Halaman yang Anda buka memerlukan sesi aktif dengan hak akses yang sesuai.",
      };
    case "logged_out":
      return {
        tone: "info",
        title: "Anda telah keluar dari CMMS",
        body: "Sesi sebelumnya sudah ditutup dengan aman. Masukkan kredensial untuk sesi baru.",
      };
    default:
      return null;
  }
}
