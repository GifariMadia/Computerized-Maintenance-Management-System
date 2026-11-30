"use client";

import { IconAlertTriangle, IconInfo, IconRefresh } from "./DashboardPrimitives";
import type { SectionState } from "./types";

interface SectionStatusBannerProps<T> {
  state: SectionState<T>;
  subject: string;
  staleFallback?: string;
  onRetry?: () => void;
}

function sanitizeClientErrorMessage(raw: string | null): string {
  if (!raw) {
    return "Layanan backend sementara tidak merespons. Periksa koneksi jaringan lokal lalu coba lagi.";
  }
  const lower = raw.toLowerCase();
  if (
    lower.includes("failed to fetch") ||
    lower.includes("networkerror") ||
    lower.includes("load failed") ||
    lower.includes("err_")
  ) {
    return "Koneksi ke layanan CMMS API terputus atau belum aktif. Pastikan server backend berjalan lalu coba muat ulang.";
  }
  return raw;
}

export function SectionStatusBanner<T>({
  state,
  subject,
  staleFallback,
  onRetry,
}: SectionStatusBannerProps<T>) {
  if (state.status === "STALE_DATA") {
    return (
      <div
        role="status"
        className="rounded-lg border border-amber-200 bg-amber-50/90 px-3.5 py-2.5 text-xs text-amber-900 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2"
      >
        <div className="flex items-start gap-2">
          <IconAlertTriangle className="w-4 h-4 text-amber-600 shrink-0 mt-0.5" />
          <p className="leading-relaxed">
            <span className="font-semibold">Data Belum Terkini:</span>{" "}
            {state.meta?.stale_message ??
              staleFallback ??
              `Data ${subject} belum terkini. Menampilkan hasil sah terakhir.`}
          </p>
        </div>
        {onRetry && (
          <button
            type="button"
            onClick={onRetry}
            className="inline-flex items-center gap-1.5 self-start sm:self-auto px-2.5 py-1 rounded-md border border-amber-300 bg-white text-amber-900 font-medium hover:bg-amber-100 transition-colors shrink-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-amber-400"
          >
            <IconRefresh className="w-3.5 h-3.5" />
            Muat Ulang
          </button>
        )}
      </div>
    );
  }

  if (state.status === "ERROR") {
    return (
      <div
        role="alert"
        className="rounded-lg border border-rose-200 bg-rose-50/90 px-3.5 py-2.5 text-xs text-rose-900 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2"
      >
        <div className="flex items-start gap-2">
          <IconAlertTriangle className="w-4 h-4 text-rose-600 shrink-0 mt-0.5" />
          <p className="leading-relaxed">
            <span className="font-semibold">Gagal memuat {subject}:</span>{" "}
            {sanitizeClientErrorMessage(state.errorMessage)}
          </p>
        </div>
        {onRetry && (
          <button
            type="button"
            onClick={onRetry}
            className="inline-flex items-center gap-1.5 self-start sm:self-auto px-2.5 py-1 rounded-md border border-rose-300 bg-white text-rose-800 font-medium hover:bg-rose-100 transition-colors shrink-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-rose-400"
          >
            <IconRefresh className="w-3.5 h-3.5" />
            Coba Lagi
          </button>
        )}
      </div>
    );
  }

  if (state.status === "DATA_UNAVAILABLE") {
    return (
      <div
        role="status"
        className="rounded-lg border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-xs text-slate-700 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2"
      >
        <div className="flex items-start gap-2">
          <IconInfo className="w-4 h-4 text-slate-500 shrink-0 mt-0.5" />
          <p className="leading-relaxed">
            <span className="font-semibold">Data {subject} tidak dapat dijangkau:</span>{" "}
            {sanitizeClientErrorMessage(state.errorMessage)}
          </p>
        </div>
        {onRetry && (
          <button
            type="button"
            onClick={onRetry}
            className="inline-flex items-center gap-1.5 self-start sm:self-auto px-2.5 py-1 rounded-md border border-slate-300 bg-white text-slate-700 font-medium hover:bg-slate-100 transition-colors shrink-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400"
          >
            <IconRefresh className="w-3.5 h-3.5" />
            Coba Lagi
          </button>
        )}
      </div>
    );
  }

  return null;
}
