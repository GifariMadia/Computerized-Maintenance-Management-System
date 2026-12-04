export type DivisionCode = "MAINTENANCE" | "UTILITY" | "BUILDING" | "SPARE_PART";

export type UserRole =
  | "ADMINISTRATOR"
  | "TECHNICIAN"
  | "INSPECTOR"
  | "SUPERVISOR"
  | "MANAGER"
  | "SPARE_PART_STAFF";

export type AssetStatus =
  | "ACTIVE"
  | "BREAKDOWN"
  | "UNDER_MAINTENANCE"
  | "STANDBY"
  | "DEACTIVATED";

export type WorkOrderStatus =
  | "OPEN"
  | "IN_PROGRESS"
  | "WAITING_PART"
  | "PENDING_VERIFICATION"
  | "REWORK"
  | "CLOSED"
  | "CANCELLED";

export interface ApiMeta {
  timestamp_wib: string;
  data_stale?: boolean;
  stale_message?: string;
}

export interface ApiEnvelope<T> {
  success: boolean;
  data?: T;
  error?: {
    code: string;
    message: string;
    fields?: Record<string, string>;
    remaining_attempts?: number;
    locked_until?: string;
    lockout_minutes?: number;
  };
  meta: ApiMeta;
}

export interface AuthScope {
  division_code: DivisionCode;
  division_name: string;
  area_code?: string | null;
  area_name?: string | null;
  can_approve: boolean;
  can_verify: boolean;
  can_export: boolean;
}

export interface AuthUser {
  id: string;
  employee_id: string;
  username: string;
  full_name: string;
  email: string;
  role: UserRole;
  scopes: AuthScope[];
  last_login_at?: string | null;
}

export interface LoginRequest {
  identifier: string;
  password: string;
  remember_me?: boolean;
}

export interface LoginResponse {
  user: AuthUser;
  expires_at: string;
  session_timeout_minutes: number;
}
