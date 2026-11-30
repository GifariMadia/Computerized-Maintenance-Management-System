import { apiFetchWithStatus } from "@/lib/api-client";
import type { DivisionCode, UserRole } from "@/lib/types";
import {
  DEFAULT_LOCKOUT_MINUTES,
  MAX_LOGIN_ATTEMPTS,
  SESSION_TIMEOUT_MINUTES,
} from "./auth-api";

export type DataSourceMode = "live" | "auth_required" | "pilot_fallback";

export interface OAuthProvider {
  id: string;
  name: string;
  protocol: string;
  issuer: string;
  enabled: boolean;
  pilot_mode: boolean;
  status: "PILOT_READY" | "CONFIG_REQUIRED" | "ACTIVE" | "DISABLED";
  scopes: string[];
  description: string;
}

export interface OAuthProvidersPayload {
  providers: OAuthProvider[];
  callback_path_template: string;
  pkce_method: string;
}

export interface OAuthStartResult {
  provider: string;
  provider_name: string;
  authorization_url: string;
  state: string;
  nonce?: string;
  code_challenge?: string;
  code_challenge_method: string;
  redirect_uri?: string;
  expires_at: string;
  pilot_mode: boolean;
  pilot_code_hint?: string;
  mode: DataSourceMode;
}

export interface OAuthCallbackResult {
  authenticated: boolean;
  provider: string;
  username?: string;
  full_name?: string;
  email?: string;
  role?: string;
  expires_at?: string;
  session_timeout_minutes?: number;
  auth_method?: string;
  message: string;
  mode: DataSourceMode;
}

export interface SessionPolicy {
  max_failed_attempts: number;
  lockout_minutes: number;
  session_timeout_minutes: number;
  timezone: string;
}

export interface LoginLogEntry {
  id: string;
  user_id?: string | null;
  username_input: string;
  full_name?: string | null;
  succeeded: boolean;
  failure_reason?: string | null;
  ip_address?: string | null;
  user_agent?: string | null;
  occurred_at: string;
}

export interface LoginLogsPayload {
  items: LoginLogEntry[];
  total: number;
  policy: SessionPolicy;
}

export interface UserScopeEntry {
  id: string;
  division_code: DivisionCode;
  division_name: string;
  area_code: string | null;
  area_name: string | null;
  can_approve: boolean;
  can_verify: boolean;
  can_export: boolean;
}

export interface AdminUserRbacRow {
  id: string;
  employee_id: string;
  username: string;
  full_name: string;
  email: string;
  role: UserRole;
  is_active: boolean;
  last_login_at?: string | null;
  scopes: UserScopeEntry[];
}

export type AuditTrailAction =
  | "CREATE"
  | "UPDATE"
  | "CANCEL"
  | "APPROVE"
  | "REJECT"
  | "VERIFY"
  | "REWORK"
  | "CLOSE"
  | "DEACTIVATE"
  | "EXPORT"
  | "ACCESS_DENIED"
  | "CORRECTION";

export interface AuditTrailEntry {
  id: string;
  actor_id?: string | null;
  actor_name: string;
  actor_role: string;
  action: AuditTrailAction | string;
  entity_type: string;
  entity_id: string;
  reference_no?: string | null;
  reason?: string | null;
  before_data: Record<string, unknown> | null;
  after_data: Record<string, unknown> | null;
  ip_address?: string | null;
  created_at: string;
}

export interface AuditTrailFilters {
  search: string;
  action: string;
  entity_type: string;
  date: string;
}

export interface AuditTrailPayload {
  items: AuditTrailEntry[];
  total: number;
  immutable: boolean;
  urs_ref: string[];
}

export interface LoadResult<T> {
  data: T;
  mode: DataSourceMode;
  notice?: string;
}

export const DEFAULT_SESSION_POLICY: SessionPolicy = {
  max_failed_attempts: MAX_LOGIN_ATTEMPTS,
  lockout_minutes: DEFAULT_LOCKOUT_MINUTES,
  session_timeout_minutes: SESSION_TIMEOUT_MINUTES,
  timezone: "Asia/Jakarta",
};

export const ENGINEERING_DIVISIONS: ReadonlyArray<{
  code: DivisionCode;
  name: string;
  shortName: string;
  description: string;
}> = [
  {
    code: "MAINTENANCE",
    name: "Maintenance",
    shortName: "Maintenance",
    description: "Pemeliharaan & perbaikan mesin produksi",
  },
  {
    code: "UTILITY",
    name: "Utility",
    shortName: "Utility",
    description: "HVAC cleanroom, boiler, chiller & utilitas",
  },
  {
    code: "BUILDING",
    name: "Building Maintenance",
    shortName: "Building",
    description: "Fasilitas, struktur & sarana bangunan pabrik",
  },
  {
    code: "SPARE_PART",
    name: "Spare Part",
    shortName: "Spare Part",
    description: "Material, kebutuhan & stok suku cadang",
  },
];

export const AUDIT_ACTIONS: ReadonlyArray<AuditTrailAction> = [
  "CREATE",
  "UPDATE",
  "CANCEL",
  "APPROVE",
  "REJECT",
  "VERIFY",
  "REWORK",
  "CLOSE",
  "DEACTIVATE",
  "EXPORT",
  "ACCESS_DENIED",
  "CORRECTION",
];

export const ROLE_LABELS: Record<UserRole, string> = {
  ADMINISTRATOR: "Administrator IT",
  MANAGER: "Manager Engineering",
  SUPERVISOR: "Supervisor",
  TECHNICIAN: "Teknisi",
  INSPECTOR: "Inspektor",
  SPARE_PART_STAFF: "Staf Spare Part",
};

export const PILOT_OAUTH_PROVIDERS_PAYLOAD: OAuthProvidersPayload = {
  callback_path_template: "/api/v1/auth/oauth/{provider}/callback",
  pkce_method: "S256",
  providers: [
    {
      id: "entra_id",
      name: "Microsoft Entra ID (SSO Korporat PT Bintang Toedjoe)",
      protocol: "OIDC / OAuth 2.0 + PKCE (S256)",
      issuer: "https://login.microsoftonline.com/bintangtoedjoe-tenant/v2.0",
      enabled: true,
      pilot_mode: true,
      status: "PILOT_READY",
      scopes: ["openid", "profile", "email", "User.Read"],
      description:
        "Integrasi Single Sign-On akun korporat PT Bintang Toedjoe dengan validasi state + PKCE S256 dan pemetaan NIK.",
    },
    {
      id: "google_workspace",
      name: "Google Workspace Internal",
      protocol: "OIDC / OAuth 2.0 + PKCE (S256)",
      issuer: "https://accounts.google.com",
      enabled: true,
      pilot_mode: true,
      status: "PILOT_READY",
      scopes: ["openid", "email", "profile"],
      description:
        "Penyedia autentikasi kolaborasi untuk akun Engineering & QA Validasi Site Pulogadung.",
    },
    {
      id: "corporate_oidc",
      name: "Corporate OIDC On-Premise (LAN Pulogadung)",
      protocol: "OIDC / OAuth 2.0 + PKCE (S256)",
      issuer: "https://sso.pulogadung.bintangtoedjoe.local/realms/engineering",
      enabled: false,
      pilot_mode: false,
      status: "CONFIG_REQUIRED",
      scopes: ["openid", "profile", "roles"],
      description:
        "Penyedia OIDC lokal on-premise untuk kontinuitas akses apabila koneksi jaringan eksternal dibatasi (NF 4.1).",
    },
  ],
};

export const PILOT_LOGIN_LOGS: LoginLogEntry[] = [
  {
    id: "log-1001",
    user_id: "u-admin-01",
    username_input: "gifari.it",
    full_name: "Gifari Madia",
    succeeded: true,
    failure_reason: null,
    ip_address: "10.24.18.14",
    user_agent: "Chrome 131 · Windows 11 (OIDC entra_id)",
    occurred_at: "2026-11-30T07:12:40Z",
  },
  {
    id: "log-1002",
    user_id: "u-spv-01",
    username_input: "budi.spv",
    full_name: "Budi Santoso",
    succeeded: true,
    failure_reason: null,
    ip_address: "10.24.22.41",
    user_agent: "Edge 131 · Tablet Lapangan Line 1",
    occurred_at: "2026-11-30T06:55:12Z",
  },
  {
    id: "log-1003",
    user_id: "u-tek-01",
    username_input: "andi.tek",
    full_name: "Andi Pratama",
    succeeded: false,
    failure_reason: "ACCOUNT_LOCKED (3x gagal · kunci 15 menit)",
    ip_address: "10.24.25.88",
    user_agent: "Chrome 130 · Android Utility",
    occurred_at: "2026-11-30T06:41:05Z",
  },
  {
    id: "log-1004",
    user_id: "u-tek-01",
    username_input: "andi.tek",
    full_name: "Andi Pratama",
    succeeded: false,
    failure_reason: "INVALID_CREDENTIALS (sisa 1 percobaan)",
    ip_address: "10.24.25.88",
    user_agent: "Chrome 130 · Android Utility",
    occurred_at: "2026-11-30T06:40:28Z",
  },
  {
    id: "log-1005",
    user_id: "u-inactive-01",
    username_input: "rudi.eks",
    full_name: "Rudi Hartono",
    succeeded: false,
    failure_reason: "ACCOUNT_INACTIVE (HTTP 403)",
    ip_address: "10.24.19.72",
    user_agent: "Chrome 131 · Desktop QC",
    occurred_at: "2026-11-30T05:18:19Z",
  },
];

export const PILOT_USERS_RBAC: AdminUserRbacRow[] = [
  {
    id: "u-admin-01",
    employee_id: "BT-IT-0012",
    username: "gifari.it",
    full_name: "Gifari Madia",
    email: "gifari.madia@bintangtoedjoe.com",
    role: "ADMINISTRATOR",
    is_active: true,
    last_login_at: "2026-11-30T07:12:40Z",
    scopes: [
      {
        id: "sc-admin-mnt",
        division_code: "MAINTENANCE",
        division_name: "Maintenance",
        area_code: "SITE-PGD",
        area_name: "Seluruh Site Pulogadung",
        can_approve: true,
        can_verify: true,
        can_export: true,
      },
      {
        id: "sc-admin-utl",
        division_code: "UTILITY",
        division_name: "Utility",
        area_code: "SITE-PGD",
        area_name: "Seluruh Site Pulogadung",
        can_approve: true,
        can_verify: true,
        can_export: true,
      },
    ],
  },
  {
    id: "u-mgr-01",
    employee_id: "BT-ENG-0003",
    username: "rainer.mgr",
    full_name: "Rainer Pratama",
    email: "rainer.pratama@bintangtoedjoe.com",
    role: "MANAGER",
    is_active: true,
    last_login_at: "2026-11-30T06:30:00Z",
    scopes: [
      {
        id: "sc-mgr-mnt",
        division_code: "MAINTENANCE",
        division_name: "Maintenance",
        area_code: "LINE-1",
        area_name: "Line Produksi Tablet 1",
        can_approve: true,
        can_verify: true,
        can_export: true,
      },
      {
        id: "sc-mgr-sp",
        division_code: "SPARE_PART",
        division_name: "Spare Part",
        area_code: "WH-SP",
        area_name: "Gudang Spare Part Engineering",
        can_approve: true,
        can_verify: false,
        can_export: true,
      },
    ],
  },
  {
    id: "u-spv-01",
    employee_id: "BT-ENG-1018",
    username: "budi.spv",
    full_name: "Budi Santoso",
    email: "budi.santoso@bintangtoedjoe.com",
    role: "SUPERVISOR",
    is_active: true,
    last_login_at: "2026-11-30T06:55:12Z",
    scopes: [
      {
        id: "sc-spv-mnt",
        division_code: "MAINTENANCE",
        division_name: "Maintenance",
        area_code: "LINE-2",
        area_name: "Line Pengemasan Sachet 2",
        can_approve: true,
        can_verify: true,
        can_export: false,
      },
    ],
  },
  {
    id: "u-tek-01",
    employee_id: "BT-ENG-2041",
    username: "andi.tek",
    full_name: "Andi Pratama",
    email: "andi.pratama@bintangtoedjoe.com",
    role: "TECHNICIAN",
    is_active: true,
    last_login_at: "2026-11-29T23:10:00Z",
    scopes: [
      {
        id: "sc-tek-utl",
        division_code: "UTILITY",
        division_name: "Utility",
        area_code: "UTIL-HVAC",
        area_name: "Utility & HVAC Cleanroom",
        can_approve: false,
        can_verify: false,
        can_export: false,
      },
    ],
  },
  {
    id: "u-ins-01",
    employee_id: "BT-ENG-3022",
    username: "lovi.ins",
    full_name: "Lovi Kurniawan",
    email: "lovi.kurniawan@bintangtoedjoe.com",
    role: "INSPECTOR",
    is_active: true,
    last_login_at: "2026-11-30T05:45:00Z",
    scopes: [
      {
        id: "sc-ins-bld",
        division_code: "BUILDING",
        division_name: "Building Maintenance",
        area_code: "BLDG-MAIN",
        area_name: "Gedung Produksi & Laboratorium QC",
        can_approve: false,
        can_verify: true,
        can_export: true,
      },
    ],
  },
  {
    id: "u-sp-01",
    employee_id: "BT-ENG-4015",
    username: "siti.sp",
    full_name: "Siti Rahmawati",
    email: "siti.rahmawati@bintangtoedjoe.com",
    role: "SPARE_PART_STAFF",
    is_active: true,
    last_login_at: "2026-11-30T06:02:18Z",
    scopes: [
      {
        id: "sc-sp-wh",
        division_code: "SPARE_PART",
        division_name: "Spare Part",
        area_code: "WH-SP",
        area_name: "Gudang Spare Part Engineering",
        can_approve: false,
        can_verify: false,
        can_export: true,
      },
    ],
  },
];

export const PILOT_AUDIT_TRAILS: AuditTrailEntry[] = [
  {
    id: "1048",
    actor_id: "u-admin-01",
    actor_name: "Gifari Madia",
    actor_role: "ADMINISTRATOR",
    action: "UPDATE",
    entity_type: "user_scopes",
    entity_id: "u-spv-01",
    reference_no: "RBAC-2026-1130-01",
    reason:
      "Aktivasi hak verifikasi Work Order untuk Supervisor Line Pengemasan Sachet 2 (URS 1.2)",
    before_data: {
      division_code: "MAINTENANCE",
      area_code: "LINE-2",
      can_approve: true,
      can_verify: false,
      can_export: false,
    },
    after_data: {
      division_code: "MAINTENANCE",
      area_code: "LINE-2",
      can_approve: true,
      can_verify: true,
      can_export: false,
    },
    ip_address: "10.24.18.14",
    created_at: "2026-11-30T07:08:15Z",
  },
  {
    id: "1047",
    actor_id: "u-tek-01",
    actor_name: "Andi Pratama",
    actor_role: "TECHNICIAN",
    action: "ACCESS_DENIED",
    entity_type: "user_scopes",
    entity_id: "u-spv-01",
    reference_no: "SEC-DENY-2026-1130",
    reason:
      "Percobaan ubah hak akses divisi MAINTENANCE tanpa peran ADMINISTRATOR (ditolak middleware RBAC)",
    before_data: null,
    after_data: {
      requested_path: "PUT /api/v1/core/users/u-spv-01/scopes",
      required_roles: ["ADMINISTRATOR"],
      actor_role: "TECHNICIAN",
      http_status: 403,
    },
    ip_address: "10.24.25.88",
    created_at: "2026-11-30T06:51:04Z",
  },
  {
    id: "1046",
    actor_id: "u-spv-01",
    actor_name: "Budi Santoso",
    actor_role: "SUPERVISOR",
    action: "VERIFY",
    entity_type: "work_orders",
    entity_id: "wo-2026-0891",
    reference_no: "WO-MNT-2026-0891",
    reason:
      "Verifikasi perbaikan bearing motor konveyor Line 2 memenuhi standar operasional & K3",
    before_data: {
      status: "PENDING_VERIFICATION",
      verified_by: null,
      downtime_minutes: 45,
    },
    after_data: {
      status: "CLOSED",
      verified_by: "budi.spv",
      downtime_minutes: 45,
      verification_notes: "Getaran normal 1.8 mm/s, siap produksi",
    },
    ip_address: "10.24.22.41",
    created_at: "2026-11-30T06:15:33Z",
  },
  {
    id: "1045",
    actor_id: "u-mgr-01",
    actor_name: "Rainer Pratama",
    actor_role: "MANAGER",
    action: "EXPORT",
    entity_type: "report_exports",
    entity_id: "exp-2026-11-04",
    reference_no: "RPT-MTTR-2026-11",
    reason:
      "Ekspor laporan MTTR & Breakdown bulanan Divisi Maintenance untuk tinjauan QA",
    before_data: null,
    after_data: {
      format: "PDF",
      division_scope: "MAINTENANCE",
      period: "2026-11",
      version: 1,
    },
    ip_address: "10.24.18.21",
    created_at: "2026-11-30T04:42:10Z",
  },
  {
    id: "1044",
    actor_id: "u-ins-01",
    actor_name: "Lovi Kurniawan",
    actor_role: "INSPECTOR",
    action: "CORRECTION",
    entity_type: "inspection_readings",
    entity_id: "insp-774",
    reference_no: "INSP-BLD-2026-0774",
    reason:
      "Koreksi pencatatan diferensial tekanan ruang ante-room (typo desimal 1.50 → 15.0 Pa, jejak asli tetap tersimpan)",
    before_data: {
      parameter: "Differential Pressure",
      measured_value: 1.5,
      unit: "Pa",
      classification: "KRITIS",
    },
    after_data: {
      parameter: "Differential Pressure",
      measured_value: 15.0,
      unit: "Pa",
      classification: "NORMAL",
      correction_ref: "ALCOA-CORR-0774",
    },
    ip_address: "10.24.27.15",
    created_at: "2026-11-29T15:28:49Z",
  },
];

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function asString(value: unknown, fallback = ""): string {
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") {
    return String(value);
  }
  return fallback;
}

function asNullableString(value: unknown): string | null {
  if (value === null || value === undefined || value === "") return null;
  return asString(value);
}

function asBoolean(value: unknown, fallback = false): boolean {
  if (typeof value === "boolean") return value;
  return fallback;
}

function asNumber(value: unknown, fallback: number): number {
  if (typeof value === "number" && Number.isFinite(value)) return value;
  return fallback;
}

function asStringArray(value: unknown): string[] {
  if (!Array.isArray(value)) return [];
  return value.map((item) => asString(item)).filter(Boolean);
}

function extractArray(data: unknown, keys: string[]): unknown[] | null {
  if (Array.isArray(data)) return data;
  if (isRecord(data)) {
    for (const key of keys) {
      if (Array.isArray(data[key])) {
        return data[key] as unknown[];
      }
    }
  }
  return null;
}

function normalizeDivisionCode(raw: string): DivisionCode {
  const upper = raw.trim().toUpperCase();
  if (
    upper === "MAINTENANCE" ||
    upper === "UTILITY" ||
    upper === "BUILDING" ||
    upper === "SPARE_PART"
  ) {
    return upper;
  }
  return "MAINTENANCE";
}

function normalizeUserRole(raw: string): UserRole {
  const upper = raw.trim().toUpperCase();
  if (
    upper === "ADMINISTRATOR" ||
    upper === "TECHNICIAN" ||
    upper === "INSPECTOR" ||
    upper === "SUPERVISOR" ||
    upper === "MANAGER" ||
    upper === "SPARE_PART_STAFF"
  ) {
    return upper;
  }
  return "TECHNICIAN";
}

function divisionNameFromCode(code: DivisionCode): string {
  return (
    ENGINEERING_DIVISIONS.find((d) => d.code === code)?.name ?? "Maintenance"
  );
}

function normalizeOAuthProvider(raw: unknown, index: number): OAuthProvider {
  const obj = isRecord(raw) ? raw : {};
  const id = asString(obj.id ?? obj.provider ?? obj.code, `provider_${index + 1}`);
  const enabled = asBoolean(obj.enabled, true);
  const pilotMode = asBoolean(obj.pilot_mode, false);
  const rawStatus = asString(obj.status).toUpperCase();

  let status: OAuthProvider["status"];
  if (
    rawStatus === "PILOT_READY" ||
    rawStatus === "CONFIG_REQUIRED" ||
    rawStatus === "ACTIVE" ||
    rawStatus === "DISABLED"
  ) {
    status = rawStatus;
  } else if (enabled) {
    status = pilotMode ? "PILOT_READY" : "ACTIVE";
  } else {
    status = "CONFIG_REQUIRED";
  }

  const scopes = asStringArray(obj.scopes);
  return {
    id,
    name: asString(obj.name ?? obj.display_name, id),
    protocol: asString(obj.protocol, "OIDC / OAuth 2.0 + PKCE (S256)"),
    issuer: asString(obj.issuer, "Konfigurasi OIDC Backend"),
    enabled,
    pilot_mode: pilotMode,
    status,
    scopes: scopes.length > 0 ? scopes : ["openid", "profile", "email"],
    description: asString(
      obj.description,
      "Penyedia autentikasi Single Sign-On OAuth2/OIDC terintegrasi CMMS."
    ),
  };
}

function normalizeScope(raw: unknown, index: number): UserScopeEntry {
  const obj = isRecord(raw) ? raw : {};
  const divisionCode = normalizeDivisionCode(
    asString(obj.division_code ?? obj.division, "MAINTENANCE")
  );
  return {
    id: asString(obj.id, `scope-${divisionCode}-${index}`),
    division_code: divisionCode,
    division_name: asString(obj.division_name, divisionNameFromCode(divisionCode)),
    area_code: asNullableString(obj.area_code),
    area_name: asNullableString(obj.area_name),
    can_approve: asBoolean(obj.can_approve, false),
    can_verify: asBoolean(obj.can_verify, false),
    can_export: asBoolean(obj.can_export, false),
  };
}

function normalizeUserRow(raw: unknown, index: number): AdminUserRbacRow {
  const obj = isRecord(raw) ? raw : {};
  const rawScopes = Array.isArray(obj.scopes) ? obj.scopes : [];
  return {
    id: asString(obj.id ?? obj.user_id, `user-${index + 1}`),
    employee_id: asString(obj.employee_id, `BT-ENG-${index + 1}`),
    username: asString(obj.username, `user${index + 1}`),
    full_name: asString(obj.full_name, asString(obj.username, "Pengguna CMMS")),
    email: asString(obj.email, ""),
    role: normalizeUserRole(asString(obj.role, "TECHNICIAN")),
    is_active: asBoolean(obj.is_active, true),
    last_login_at: asNullableString(obj.last_login_at),
    scopes: rawScopes.map((item, idx) => normalizeScope(item, idx)),
  };
}

function normalizeAuditEntry(raw: unknown, index: number): AuditTrailEntry {
  const obj = isRecord(raw) ? raw : {};
  const beforeRaw = obj.before_data;
  const afterRaw = obj.after_data;
  return {
    id: asString(obj.id, String(index + 1)),
    actor_id: asNullableString(obj.actor_id),
    actor_name: asString(obj.actor_name, "Sistem CMMS"),
    actor_role: asString(obj.actor_role, "SYSTEM"),
    action: asString(obj.action, "UPDATE").toUpperCase(),
    entity_type: asString(obj.entity_type, "unknown"),
    entity_id: asString(obj.entity_id, "-"),
    reference_no: asNullableString(obj.reference_no),
    reason: asNullableString(obj.reason),
    before_data: isRecord(beforeRaw) ? beforeRaw : null,
    after_data: isRecord(afterRaw) ? afterRaw : null,
    ip_address: asNullableString(obj.ip_address),
    created_at: asString(obj.created_at, new Date().toISOString()),
  };
}

function normalizeLoginLog(raw: unknown, index: number): LoginLogEntry {
  const obj = isRecord(raw) ? raw : {};
  return {
    id: asString(obj.id, `login-${index + 1}`),
    user_id: asNullableString(obj.user_id),
    username_input: asString(obj.username_input ?? obj.identifier, "-"),
    full_name: asNullableString(obj.full_name),
    succeeded: asBoolean(obj.succeeded, false),
    failure_reason: asNullableString(obj.failure_reason),
    ip_address: asNullableString(obj.ip_address),
    user_agent: asNullableString(obj.user_agent),
    occurred_at: asString(obj.occurred_at ?? obj.created_at, new Date().toISOString()),
  };
}

function normalizePolicy(raw: unknown): SessionPolicy {
  if (!isRecord(raw)) return DEFAULT_SESSION_POLICY;
  return {
    max_failed_attempts: asNumber(
      raw.max_failed_attempts,
      DEFAULT_SESSION_POLICY.max_failed_attempts
    ),
    lockout_minutes: asNumber(
      raw.lockout_minutes,
      DEFAULT_SESSION_POLICY.lockout_minutes
    ),
    session_timeout_minutes: asNumber(
      raw.session_timeout_minutes,
      DEFAULT_SESSION_POLICY.session_timeout_minutes
    ),
    timezone: asString(raw.timezone, DEFAULT_SESSION_POLICY.timezone),
  };
}

export function createIdempotencyKey(prefix: string): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return `${prefix}-${crypto.randomUUID()}`;
  }
  return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

function generatePilotToken(prefix: string): string {
  if (typeof crypto !== "undefined" && typeof crypto.getRandomValues === "function") {
    const bytes = new Uint8Array(16);
    crypto.getRandomValues(bytes);
    const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
    return `${prefix}_${hex}`;
  }
  return `${prefix}_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 12)}`;
}

export function isSafeHttpUrl(url: string): boolean {
  try {
    const parsed = new URL(url);
    return parsed.protocol === "https:" || parsed.protocol === "http:";
  } catch {
    return false;
  }
}

export async function fetchOAuthProviders(): Promise<
  LoadResult<OAuthProvidersPayload>
> {
  try {
    const { status, envelope } = await apiFetchWithStatus<unknown>(
      "/auth/oauth/providers"
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      const list = extractArray(envelope.data, ["providers", "items"]);
      if (list && list.length > 0) {
        const container = isRecord(envelope.data) ? envelope.data : {};
        return {
          data: {
            providers: list.map((item, idx) => normalizeOAuthProvider(item, idx)),
            callback_path_template: asString(
              container.callback_path_template,
              "/api/v1/auth/oauth/{provider}/callback"
            ),
            pkce_method: asString(container.pkce_method, "S256"),
          },
          mode: "live",
        };
      }
    }
    return {
      data: PILOT_OAUTH_PROVIDERS_PAYLOAD,
      mode: "pilot_fallback",
      notice:
        envelope.error?.message ??
        "Endpoint OAuth2 backend belum tersedia — menampilkan konfigurasi pilot lokal.",
    };
  } catch {
    return {
      data: PILOT_OAUTH_PROVIDERS_PAYLOAD,
      mode: "pilot_fallback",
      notice:
        "Backend tidak terjangkau — menggunakan data penyedia OAuth2 pilot lokal.",
    };
  }
}

export async function startOAuthFlow(providerId: string): Promise<OAuthStartResult> {
  try {
    const { status, envelope } = await apiFetchWithStatus<unknown>(
      `/auth/oauth/${encodeURIComponent(providerId)}/start`
    );
    if (status >= 200 && status < 300 && envelope.success && isRecord(envelope.data)) {
      const d = envelope.data;
      return {
        provider: asString(d.provider, providerId),
        provider_name: asString(d.provider_name, providerId),
        authorization_url: asString(d.authorization_url ?? d.auth_url),
        state: asString(d.state),
        nonce: asString(d.nonce) || undefined,
        code_challenge: asString(d.code_challenge) || undefined,
        code_challenge_method: asString(d.code_challenge_method, "S256"),
        redirect_uri: asString(d.redirect_uri) || undefined,
        expires_at: asString(
          d.expires_at,
          new Date(Date.now() + 10 * 60 * 1000).toISOString()
        ),
        pilot_mode: asBoolean(d.pilot_mode, false),
        pilot_code_hint: asString(d.pilot_code_hint) || undefined,
        mode: "live",
      };
    }
  } catch {
    // Fall through to deterministic pilot simulation when backend is offline.
  }

  const provider =
    PILOT_OAUTH_PROVIDERS_PAYLOAD.providers.find((p) => p.id === providerId) ??
    PILOT_OAUTH_PROVIDERS_PAYLOAD.providers[0];
  const state = generatePilotToken("st_pilot");
  const codeChallenge = generatePilotToken("pkce");
  const nonce = generatePilotToken("nonce");
  const redirectUri = "/api/v1/auth/oauth/" + provider.id + "/callback";
  const params = new URLSearchParams({
    client_id: "cmms-bt-pulogadung-web",
    response_type: "code",
    redirect_uri: redirectUri,
    scope: provider.scopes.join(" "),
    state,
    code_challenge: codeChallenge,
    code_challenge_method: "S256",
    nonce,
  });

  return {
    provider: provider.id,
    provider_name: provider.name,
    authorization_url: `${provider.issuer.replace(/\/+$/, "")}/authorize?${params.toString()}`,
    state,
    nonce,
    code_challenge: codeChallenge,
    code_challenge_method: "S256",
    redirect_uri: redirectUri,
    expires_at: new Date(Date.now() + 10 * 60 * 1000).toISOString(),
    pilot_mode: true,
    pilot_code_hint: "pilot-auth-code-bt-001",
    mode: "pilot_fallback",
  };
}

export async function testOAuthCallback(
  providerId: string,
  payload: { state: string; code: string; code_verifier?: string; email?: string }
): Promise<OAuthCallbackResult> {
  try {
    const { status, envelope } = await apiFetchWithStatus<unknown>(
      `/auth/oauth/${encodeURIComponent(providerId)}/callback`,
      {
        method: "POST",
        idempotencyKey: createIdempotencyKey("oauth-cb"),
        body: JSON.stringify(payload),
      }
    );

    if (status >= 200 && status < 300 && envelope.success && isRecord(envelope.data)) {
      const userObj = isRecord(envelope.data.user) ? envelope.data.user : null;
      return {
        authenticated: true,
        provider: asString(envelope.data.provider, providerId),
        username: userObj ? asString(userObj.username) : asString(envelope.data.username),
        full_name: userObj ? asString(userObj.full_name) : undefined,
        email: userObj ? asString(userObj.email) : asString(envelope.data.email),
        role: userObj ? asString(userObj.role) : asString(envelope.data.role),
        expires_at: asString(envelope.data.expires_at) || undefined,
        session_timeout_minutes: asNumber(
          envelope.data.session_timeout_minutes,
          SESSION_TIMEOUT_MINUTES
        ),
        auth_method: asString(envelope.data.auth_method, "oauth2"),
        message:
          "Callback OAuth2 diverifikasi backend & sesi JWT + cookie HttpOnly diterbitkan.",
        mode: "live",
      };
    }

    if (status >= 400 && status !== 404) {
      return {
        authenticated: false,
        provider: providerId,
        message:
          envelope.error?.message ??
          `Server menolak callback OAuth2 (HTTP ${status}).`,
        mode: "live",
      };
    }
  } catch {
    // Offline fallback below
  }

  return {
    authenticated: true,
    provider: providerId,
    username: "gifari.it",
    full_name: "Gifari Madia",
    email: payload.email ?? "gifari.madia@bintangtoedjoe.com",
    role: "ADMINISTRATOR",
    expires_at: new Date(Date.now() + SESSION_TIMEOUT_MINUTES * 60 * 1000).toISOString(),
    session_timeout_minutes: SESSION_TIMEOUT_MINUTES,
    auth_method: "oauth2",
    message:
      "Simulasi callback PKCE + state berhasil pada Mode Pilot Lokal (sesi 60 menit WIB).",
    mode: "pilot_fallback",
  };
}

export async function fetchLoginLogs(
  statusFilter: "ALL" | "SUCCESS" | "FAILED" = "ALL"
): Promise<LoadResult<LoginLogsPayload>> {
  const params = new URLSearchParams({ limit: "50" });
  if (statusFilter === "SUCCESS") params.set("succeeded", "true");
  if (statusFilter === "FAILED") params.set("succeeded", "false");

  try {
    const { status, envelope } = await apiFetchWithStatus<unknown>(
      `/auth/login-logs?${params.toString()}`
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      const list = extractArray(envelope.data, ["items", "logs"]);
      if (list) {
        const container = isRecord(envelope.data) ? envelope.data : {};
        return {
          data: {
            items: list.map((item, idx) => normalizeLoginLog(item, idx)),
            total: asNumber(container.total, list.length),
            policy: normalizePolicy(container.policy),
          },
          mode: "live",
        };
      }
    }

    const filteredPilot = PILOT_LOGIN_LOGS.filter((item) => {
      if (statusFilter === "SUCCESS") return item.succeeded;
      if (statusFilter === "FAILED") return !item.succeeded;
      return true;
    });

    if (status === 401 || status === 403) {
      return {
        data: {
          items: filteredPilot,
          total: filteredPilot.length,
          policy: DEFAULT_SESSION_POLICY,
        },
        mode: "auth_required",
        notice:
          envelope.error?.message ??
          "Log autentikasi live memerlukan sesi Admin/Manager/Supervisor — menampilkan pratinjau pilot.",
      };
    }

    return {
      data: {
        items: filteredPilot,
        total: filteredPilot.length,
        policy: DEFAULT_SESSION_POLICY,
      },
      mode: "pilot_fallback",
    };
  } catch {
    const filteredPilot = PILOT_LOGIN_LOGS.filter((item) => {
      if (statusFilter === "SUCCESS") return item.succeeded;
      if (statusFilter === "FAILED") return !item.succeeded;
      return true;
    });
    return {
      data: {
        items: filteredPilot,
        total: filteredPilot.length,
        policy: DEFAULT_SESSION_POLICY,
      },
      mode: "pilot_fallback",
    };
  }
}

export async function fetchUsersRbac(): Promise<LoadResult<AdminUserRbacRow[]>> {
  try {
    const { status, envelope } = await apiFetchWithStatus<unknown>("/core/users");
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      const list = extractArray(envelope.data, ["items", "users"]);
      if (list && list.length > 0) {
        return {
          data: list.map((item, idx) => normalizeUserRow(item, idx)),
          mode: "live",
        };
      }
    }

    if (status === 401 || status === 403) {
      return {
        data: PILOT_USERS_RBAC,
        mode: "auth_required",
        notice:
          envelope.error?.message ??
          "Daftar pengguna live memerlukan sesi Administrator/Manager/Supervisor — menampilkan data pilot.",
      };
    }

    return {
      data: PILOT_USERS_RBAC,
      mode: "pilot_fallback",
      notice:
        "Menampilkan matriks pengguna pilot 4 Divisi Engineering (backend offline).",
    };
  } catch {
    return {
      data: PILOT_USERS_RBAC,
      mode: "pilot_fallback",
      notice: "Backend tidak terjangkau — menampilkan matriks RBAC pilot lokal.",
    };
  }
}

export async function fetchUserScopes(
  userId: string
): Promise<LoadResult<UserScopeEntry[] | null>> {
  try {
    const { status, envelope } = await apiFetchWithStatus<unknown>(
      `/core/users/${encodeURIComponent(userId)}/scopes`
    );
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      const list = extractArray(envelope.data, ["scopes", "items"]);
      if (list) {
        return {
          data: list.map((item, idx) => normalizeScope(item, idx)),
          mode: "live",
        };
      }
    }

    if (status === 401 || status === 403) {
      return {
        data: null,
        mode: "auth_required",
        notice:
          envelope.error?.message ??
          "Akses ditolak (HTTP 401/403). Masuk sebagai Administrator untuk menyinkronkan cakupan.",
      };
    }

    return {
      data: null,
      mode: "pilot_fallback",
      notice: envelope.error?.message,
    };
  } catch {
    return {
      data: null,
      mode: "pilot_fallback",
      notice: "Endpoint cakupan pengguna tidak terjangkau.",
    };
  }
}

export interface SaveScopesOutcome {
  ok: boolean;
  mode: DataSourceMode;
  scopes: UserScopeEntry[];
  message: string;
}

export async function updateUserScopes(
  userId: string,
  scopes: UserScopeEntry[],
  reason: string
): Promise<SaveScopesOutcome> {
  const payload = {
    reason:
      reason.trim() ||
      "Pembaruan cakupan hak akses RBAC melalui konsol Admin (URS 1.2)",
    scopes: scopes.map((scope) => ({
      division_code: scope.division_code,
      area_code: scope.area_code ?? undefined,
      can_approve: scope.can_approve,
      can_verify: scope.can_verify,
      can_export: scope.can_export,
    })),
  };

  try {
    const { status, envelope } = await apiFetchWithStatus<unknown>(
      `/core/users/${encodeURIComponent(userId)}/scopes`,
      {
        method: "PUT",
        idempotencyKey: createIdempotencyKey(`rbac-${userId}`),
        body: JSON.stringify(payload),
      }
    );

    if (status >= 200 && status < 300 && envelope.success) {
      const updatedList = extractArray(envelope.data, ["scopes", "items"]);
      return {
        ok: true,
        mode: "live",
        scopes: updatedList
          ? updatedList.map((item, idx) => normalizeScope(item, idx))
          : scopes,
        message:
          "Perubahan cakupan RBAC tersimpan ke backend dan dicatat pada Audit Trail ALCOA.",
      };
    }

    if (status === 401 || status === 403) {
      return {
        ok: false,
        mode: "auth_required",
        scopes,
        message:
          envelope.error?.message ??
          "Akses ditolak (HTTP 401/403). Hanya akun ADMINISTRATOR yang dapat mengubah cakupan RBAC.",
      };
    }

    if (status !== 404 && status >= 400) {
      return {
        ok: false,
        mode: "live",
        scopes,
        message:
          envelope.error?.message ??
          `Gagal menyimpan cakupan RBAC (HTTP ${status}).`,
      };
    }
  } catch {
    // Offline fallback below
  }

  return {
    ok: true,
    mode: "pilot_fallback",
    scopes,
    message:
      "Disimpan pada Mode Pilot Lokal (backend offline). Jejak simulasi ALCOA ditambahkan ke tab Audit Trail.",
  };
}

function matchesWibDate(isoTimestamp: string, targetYmd: string): boolean {
  if (!targetYmd) return true;
  try {
    const parts = new Intl.DateTimeFormat("en-CA", {
      timeZone: "Asia/Jakarta",
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).format(new Date(isoTimestamp));
    return parts === targetYmd;
  } catch {
    return isoTimestamp.startsWith(targetYmd);
  }
}

export function filterAuditTrailsLocally(
  entries: AuditTrailEntry[],
  filters: AuditTrailFilters
): AuditTrailEntry[] {
  const query = filters.search.trim().toLowerCase();
  return entries.filter((entry) => {
    if (
      filters.action &&
      filters.action !== "ALL" &&
      entry.action !== filters.action
    ) {
      return false;
    }
    if (
      filters.entity_type &&
      filters.entity_type !== "ALL" &&
      entry.entity_type !== filters.entity_type
    ) {
      return false;
    }
    if (filters.date && !matchesWibDate(entry.created_at, filters.date)) {
      return false;
    }
    if (query) {
      const haystack = [
        entry.id,
        entry.actor_name,
        entry.actor_role,
        entry.action,
        entry.entity_type,
        entry.entity_id,
        entry.reference_no ?? "",
        entry.reason ?? "",
        entry.ip_address ?? "",
      ]
        .join(" ")
        .toLowerCase();
      if (!haystack.includes(query)) return false;
    }
    return true;
  });
}

export async function fetchAuditTrails(
  filters: AuditTrailFilters
): Promise<LoadResult<AuditTrailPayload>> {
  const params = new URLSearchParams({ limit: "50", offset: "0" });
  if (filters.action && filters.action !== "ALL") {
    params.set("action", filters.action);
  }
  if (filters.entity_type && filters.entity_type !== "ALL") {
    params.set("entity_type", filters.entity_type);
  }
  if (filters.search.trim()) {
    params.set("search", filters.search.trim());
  }
  if (filters.date) {
    params.set("from", `${filters.date}T00:00:00+07:00`);
    params.set("to", `${filters.date}T23:59:59+07:00`);
  }

  const path = `/core/audit-trails?${params.toString()}`;

  try {
    const { status, envelope } = await apiFetchWithStatus<unknown>(path);
    if (status >= 200 && status < 300 && envelope.success && envelope.data) {
      const container = isRecord(envelope.data) ? envelope.data : {};
      const isStub =
        typeof container.note === "string" &&
        container.note.toLowerCase().includes("stub");

      const list = extractArray(envelope.data, ["items", "audit_trails", "logs"]);
      if (list && (!isStub || list.length > 0)) {
        const normalized = list.map((item, idx) => normalizeAuditEntry(item, idx));
        return {
          data: {
            items: normalized,
            total: asNumber(container.total, normalized.length),
            immutable: asBoolean(container.immutable, true),
            urs_ref:
              asStringArray(container.urs_ref).length > 0
                ? asStringArray(container.urs_ref)
                : ["1.4", "ALCOA-1.1", "ALCOA-1.4"],
          },
          mode: "live",
        };
      }
    }

    const filteredPilot = filterAuditTrailsLocally(PILOT_AUDIT_TRAILS, filters);
    if (status === 401 || status === 403) {
      return {
        data: {
          items: filteredPilot,
          total: filteredPilot.length,
          immutable: true,
          urs_ref: ["1.4", "ALCOA-1.1", "ALCOA-1.4"],
        },
        mode: "auth_required",
        notice:
          envelope.error?.message ??
          "Audit Trail live memerlukan sesi Administrator/Manager/Supervisor — menampilkan sampel pilot.",
      };
    }

    return {
      data: {
        items: filteredPilot,
        total: filteredPilot.length,
        immutable: true,
        urs_ref: ["1.4", "ALCOA-1.1", "ALCOA-1.4"],
      },
      mode: "pilot_fallback",
      notice:
        "Menampilkan jejak audit ALCOA pilot lokal (endpoint backend belum aktif atau offline).",
    };
  } catch {
    const filteredPilot = filterAuditTrailsLocally(PILOT_AUDIT_TRAILS, filters);
    return {
      data: {
        items: filteredPilot,
        total: filteredPilot.length,
        immutable: true,
        urs_ref: ["1.4", "ALCOA-1.1", "ALCOA-1.4"],
      },
      mode: "pilot_fallback",
      notice:
        "Backend tidak terjangkau — menampilkan jejak audit ALCOA pilot lokal.",
    };
  }
}
