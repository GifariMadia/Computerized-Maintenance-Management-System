import type { AssetStatus, DivisionCode } from "@/lib/types";

export type Division = { code: DivisionCode; name: string };
export type Area = { id: string; code: string; name: string; site: string; parent_id?: string | null };

export type Asset = {
  id: string;
  asset_code: string;
  qr_code_value: string | null;
  name: string;
  asset_type: string;
  category: string;
  division_code: DivisionCode;
  division_name: string;
  area_id: string | null;
  area_name: string | null;
  location_detail: string | null;
  line_name: string | null;
  manufacturer: string | null;
  model: string | null;
  serial_number: string | null;
  manufacture_year: number | null;
  installation_date: string | null;
  criticality: string;
  status: AssetStatus;
  operating_hours: number;
  is_gxp_relevant: boolean;
  version: number;
  deactivated_at?: string | null;
  deactivation_note?: string | null;
};

export type AssetDocument = {
  id: string;
  doc_type: string;
  title: string;
  mime_type: string;
  size_bytes: number;
  uploaded_at: string;
};

export type AssetDetail = Asset & {
  technical_specs: Record<string, unknown>;
  documents: AssetDocument[];
};

export const CRITICALITIES = [
  { value: "CRITICAL", label: "Kritis" },
  { value: "HIGH", label: "Tinggi" },
  { value: "MEDIUM", label: "Sedang" },
  { value: "LOW", label: "Rendah" },
];

export const STATUSES = [
  { value: "ACTIVE", label: "Aktif" },
  { value: "BREAKDOWN", label: "Rusak" },
  { value: "UNDER_MAINTENANCE", label: "Dalam pemeliharaan" },
  { value: "STANDBY", label: "Siaga" },
  { value: "DEACTIVATED", label: "Nonaktif" },
];

export const CONTROL =
  "w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900 " +
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700 " +
  "aria-invalid:border-red-600 disabled:bg-slate-50";
export const BUTTON =
  "rounded-lg bg-emerald-700 px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-800 " +
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700 " +
  "disabled:cursor-not-allowed disabled:bg-slate-600";
export const SECONDARY_BUTTON =
  "rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm font-medium hover:bg-slate-50 " +
  "focus-visible:outline-2 focus-visible:outline-emerald-700 disabled:text-slate-400";
export const PANEL = "rounded-xl border border-slate-200 bg-white p-5";
export const LINK = "font-medium text-emerald-800 underline underline-offset-2 hover:text-emerald-950";
export const ERROR = "rounded-lg bg-red-50 px-3 py-2 text-sm text-red-900";
export const SUCCESS = "rounded-lg bg-emerald-50 px-3 py-2 text-sm text-emerald-900";

export function optionLabel(options: { value: string; label: string }[], value: string) {
  return options.find((option) => option.value === value)?.label ?? value;
}

export function valueText(value: unknown) {
  if (value == null || value === "") return "—";
  if (typeof value === "boolean") return value ? "Ya" : "Tidak";
  return typeof value === "object" ? JSON.stringify(value) : String(value);
}
