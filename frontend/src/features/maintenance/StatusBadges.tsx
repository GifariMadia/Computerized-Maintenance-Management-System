"use client";

import type { WorkOrderStatus } from "@/lib/types";
import type {
  BreakdownStatus,
  InspectionClassification,
  MaterialTxType,
  OperatingCondition,
  PMScheduleStatus,
  VerificationStatus,
  WorkOrderPriority,
  WorkOrderType,
} from "./maintenance-types";

export const WO_STATUS_META: Record<
  WorkOrderStatus,
  { label: string; shortLabel: string; className: string; dotClass: string }
> = {
  OPEN: {
    label: "Open",
    shortLabel: "Open",
    className: "bg-sky-50 text-sky-800 border-sky-200",
    dotClass: "bg-sky-500",
  },
  IN_PROGRESS: {
    label: "In Progress",
    shortLabel: "In Progress",
    className: "bg-emerald-50 text-emerald-800 border-emerald-200",
    dotClass: "bg-emerald-600",
  },
  WAITING_PART: {
    label: "Waiting Part",
    shortLabel: "Waiting Part",
    className: "bg-amber-50 text-amber-900 border-amber-300",
    dotClass: "bg-amber-500",
  },
  PENDING_VERIFICATION: {
    label: "Pending Verification",
    shortLabel: "Verifikasi",
    className: "bg-indigo-50 text-indigo-800 border-indigo-200",
    dotClass: "bg-indigo-600",
  },
  REWORK: {
    label: "Rework",
    shortLabel: "Rework",
    className: "bg-rose-50 text-rose-800 border-rose-300",
    dotClass: "bg-rose-600",
  },
  CLOSED: {
    label: "Closed",
    shortLabel: "Closed",
    className: "bg-slate-100 text-slate-700 border-slate-300",
    dotClass: "bg-slate-500",
  },
  CANCELLED: {
    label: "Dibatalkan",
    shortLabel: "Batal",
    className: "bg-slate-100 text-slate-500 border-slate-200 line-through",
    dotClass: "bg-slate-400",
  },
};

export const WO_TYPE_META: Record<
  WorkOrderType,
  { label: string; className: string }
> = {
  BREAKDOWN: {
    label: "Breakdown",
    className: "bg-red-50 text-red-800 border-red-200",
  },
  PREVENTIVE: {
    label: "Preventive (PM)",
    className: "bg-emerald-50 text-emerald-800 border-emerald-200",
  },
  INSPECTION: {
    label: "Inspeksi",
    className: "bg-cyan-50 text-cyan-800 border-cyan-200",
  },
  CORRECTIVE: {
    label: "Korektif",
    className: "bg-amber-50 text-amber-800 border-amber-200",
  },
};

export const PRIORITY_META: Record<
  WorkOrderPriority,
  { label: string; className: string }
> = {
  EMERGENCY: {
    label: "Emergency",
    className: "bg-red-700 text-white border-red-800",
  },
  HIGH: {
    label: "Tinggi",
    className: "bg-orange-50 text-orange-800 border-orange-300",
  },
  MEDIUM: {
    label: "Menengah",
    className: "bg-amber-50 text-amber-800 border-amber-200",
  },
  LOW: {
    label: "Rendah",
    className: "bg-slate-100 text-slate-700 border-slate-200",
  },
};

export const OPERATING_CONDITION_META: Record<
  OperatingCondition,
  { label: string; className: string; description: string }
> = {
  STOPPED: {
    label: "STOPPED (Berhenti Total)",
    className: "bg-red-50 text-red-800 border-red-300",
    description: "Aset tidak dapat beroperasi, downtime aktif.",
  },
  LIMITED_OPERATION: {
    label: "LIMITED_OPERATION (Terbatas)",
    className: "bg-amber-50 text-amber-900 border-amber-300",
    description: "Beroperasi dengan kapasitas atau kecepatan terbatas.",
  },
  STILL_RUNNING: {
    label: "STILL_RUNNING (Masih Jalan)",
    className: "bg-emerald-50 text-emerald-800 border-emerald-200",
    description: "Masih berjalan normal dengan pengawasan teknisi.",
  },
};

export const PM_STATUS_META: Record<
  PMScheduleStatus,
  { label: string; className: string }
> = {
  SCHEDULED: {
    label: "SCHEDULED",
    className: "bg-sky-50 text-sky-800 border-sky-200",
  },
  IN_PROGRESS: {
    label: "IN_PROGRESS",
    className: "bg-emerald-50 text-emerald-800 border-emerald-200",
  },
  COMPLETED: {
    label: "COMPLETED",
    className: "bg-slate-100 text-slate-700 border-slate-300",
  },
  RESCHEDULED: {
    label: "RESCHEDULED",
    className: "bg-amber-50 text-amber-900 border-amber-300",
  },
  SKIPPED: {
    label: "SKIPPED",
    className: "bg-slate-100 text-slate-500 border-slate-200",
  },
};

export const BREAKDOWN_STATUS_META: Record<
  BreakdownStatus,
  { label: string; className: string }
> = {
  OPEN: {
    label: "Terbuka",
    className: "bg-red-50 text-red-800 border-red-200",
  },
  IN_PROGRESS: {
    label: "Ditangani",
    className: "bg-amber-50 text-amber-900 border-amber-200",
  },
  RESOLVED: {
    label: "Selesai",
    className: "bg-emerald-50 text-emerald-800 border-emerald-200",
  },
  CANCELLED: {
    label: "Dibatalkan",
    className: "bg-slate-100 text-slate-600 border-slate-200",
  },
};

export const CLASSIFICATION_META: Record<
  InspectionClassification,
  { label: string; className: string; barClass: string }
> = {
  NORMAL: {
    label: "NORMAL",
    className: "bg-emerald-50 text-emerald-800 border-emerald-300",
    barClass: "bg-emerald-500",
  },
  PERINGATAN: {
    label: "PERINGATAN",
    className: "bg-amber-50 text-amber-900 border-amber-300",
    barClass: "bg-amber-500",
  },
  KRITIS: {
    label: "KRITIS",
    className: "bg-red-50 text-red-800 border-red-300",
    barClass: "bg-red-600",
  },
};

export const MATERIAL_TX_META: Record<
  MaterialTxType,
  { label: string; className: string }
> = {
  REQUEST: {
    label: "REQUEST",
    className: "bg-amber-50 text-amber-900 border-amber-300",
  },
  ISSUE: {
    label: "ISSUE (Pakai)",
    className: "bg-emerald-50 text-emerald-800 border-emerald-200",
  },
  RETURN: {
    label: "RETURN (Retur)",
    className: "bg-sky-50 text-sky-800 border-sky-200",
  },
};

export function WorkOrderStatusBadge({ status }: { status: WorkOrderStatus }) {
  const meta = WO_STATUS_META[status] ?? WO_STATUS_META.OPEN;
  return (
    <span
      className={`inline-flex items-center gap-1.5 text-xs font-semibold px-2.5 py-0.5 rounded-full border ${meta.className}`}
    >
      <span className={`w-1.5 h-1.5 rounded-full ${meta.dotClass}`} aria-hidden="true" />
      {meta.label}
    </span>
  );
}

export function WorkOrderTypeBadge({ type }: { type: WorkOrderType }) {
  const meta = WO_TYPE_META[type] ?? WO_TYPE_META.BREAKDOWN;
  return (
    <span
      className={`inline-flex items-center text-[11px] font-semibold px-2 py-0.5 rounded border ${meta.className}`}
    >
      {meta.label}
    </span>
  );
}

export function PriorityBadge({ priority }: { priority: WorkOrderPriority }) {
  const meta = PRIORITY_META[priority] ?? PRIORITY_META.MEDIUM;
  return (
    <span
      className={`inline-flex items-center text-[11px] font-semibold px-2 py-0.5 rounded border ${meta.className}`}
    >
      {meta.label}
    </span>
  );
}

export function VerificationBadge({
  status,
}: {
  status?: VerificationStatus;
}) {
  if (!status || status === "NOT_SUBMITTED") return null;
  if (status === "APPROVED") {
    return (
      <span className="inline-flex items-center gap-1 text-[11px] font-semibold px-2 py-0.5 rounded-full bg-emerald-100 text-emerald-900 border border-emerald-300">
        ✓ Terverifikasi SPV
      </span>
    );
  }
  if (status === "REWORK") {
    return (
      <span className="inline-flex items-center gap-1 text-[11px] font-semibold px-2 py-0.5 rounded-full bg-rose-100 text-rose-900 border border-rose-300">
        ↺ Perlu Rework
      </span>
    );
  }
  return (
    <span className="inline-flex items-center gap-1 text-[11px] font-semibold px-2 py-0.5 rounded-full bg-indigo-100 text-indigo-900 border border-indigo-300">
      Menunggu Verifikasi
    </span>
  );
}

export function K3HazardBadge({ escalatedAt }: { escalatedAt?: string | null }) {
  return (
    <span
      className="inline-flex items-center gap-1 text-[11px] font-bold px-2.5 py-0.5 rounded-full bg-red-600 text-white shadow-xs"
      title={
        escalatedAt
          ? `Tereskalasi K3 pada ${escalatedAt}`
          : "Tandai Bahaya K3 (URS 4.1)"
      }
    >
      <svg
        className="w-3.5 h-3.5"
        viewBox="0 0 20 20"
        fill="currentColor"
        aria-hidden="true"
      >
        <path
          fillRule="evenodd"
          d="M8.485 2.495c.673-1.167 2.357-1.167 3.03 0l6.28 10.875c.673 1.167-.17 2.625-1.516 2.625H3.72c-1.347 0-2.189-1.458-1.515-2.625L8.485 2.495zM10 6a.75.75 0 01.75.75v3.5a.75.75 0 01-1.5 0v-3.5A.75.75 0 0110 6zm0 9a1 1 0 100-2 1 1 0 000 2z"
          clipRule="evenodd"
        />
      </svg>
      ESKALASI K3
    </span>
  );
}

export function OperatingConditionBadge({
  condition,
}: {
  condition: OperatingCondition;
}) {
  const meta =
    OPERATING_CONDITION_META[condition] ?? OPERATING_CONDITION_META.STILL_RUNNING;
  return (
    <span
      className={`inline-flex items-center text-[11px] font-semibold px-2 py-0.5 rounded border ${meta.className}`}
    >
      {meta.label}
    </span>
  );
}

export function PMScheduleStatusBadge({
  status,
}: {
  status: PMScheduleStatus;
}) {
  const meta = PM_STATUS_META[status] ?? PM_STATUS_META.SCHEDULED;
  return (
    <span
      className={`inline-flex items-center text-[11px] font-semibold px-2.5 py-0.5 rounded-full border ${meta.className}`}
    >
      {meta.label}
    </span>
  );
}

export function ClassificationBadge({
  classification,
}: {
  classification: InspectionClassification;
}) {
  const meta = CLASSIFICATION_META[classification] ?? CLASSIFICATION_META.NORMAL;
  return (
    <span
      className={`inline-flex items-center gap-1.5 text-xs font-bold px-2.5 py-0.5 rounded-full border ${meta.className}`}
    >
      <span className={`w-2 h-2 rounded-full ${meta.barClass}`} aria-hidden="true" />
      {meta.label}
    </span>
  );
}

export function MaterialTxBadge({ type }: { type: MaterialTxType }) {
  const meta = MATERIAL_TX_META[type] ?? MATERIAL_TX_META.REQUEST;
  return (
    <span
      className={`inline-flex items-center text-[11px] font-semibold px-2 py-0.5 rounded border ${meta.className}`}
    >
      {meta.label}
    </span>
  );
}
