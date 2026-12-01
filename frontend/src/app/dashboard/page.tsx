"use client";

import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { apiFetch, formatWIB } from "@/lib/api-client";
import type { ApiEnvelope } from "@/lib/types";
import { AssetOverviewCards } from "@/features/dashboard/AssetOverviewCards";
import { BreakdownDowntimeCharts } from "@/features/dashboard/BreakdownDowntimeCharts";
import { CostAndSparePartCharts } from "@/features/dashboard/CostAndSparePartCharts";
import { DashboardFilterBar } from "@/features/dashboard/DashboardFilterBar";
import {
  IconCalendar,
  IconClock,
} from "@/features/dashboard/DashboardPrimitives";
import { FlexibleReportBuilder } from "@/features/dashboard/FlexibleReportBuilder";
import { ReliabilityKpiPanel } from "@/features/dashboard/ReliabilityKpiPanel";
import { WorkOrderSummary } from "@/features/dashboard/WorkOrderSummary";
import {
  INITIAL_DASHBOARD_FILTERS,
  buildDashboardQuery,
  formatCurrentDateWIB,
  isCostDataEmpty,
  validateDateRange,
  type CoreDivisionItem,
  type DashboardBreakdownData,
  type DashboardCostData,
  type DashboardFilterOptions,
  type DashboardFilters,
  type DashboardKpiData,
  type DashboardOverviewData,
  type DashboardSparePartData,
  type SectionState,
} from "@/features/dashboard/types";

const subscribeNoop = () => () => {};
const getClientWibDateSnapshot = () => formatCurrentDateWIB(new Date());
const getServerWibDateSnapshot = () => null;

const SECTION_LINKS = [
  { href: "#ringkasan-kpi", label: "KPI Ringkasan" },
  { href: "#ringkasan-operasional", label: "Status Aset & WO" },
  { href: "#reliability-kpi", label: "Reliability KPI" },
  { href: "#breakdown-downtime", label: "Breakdown & Downtime" },
  { href: "#biaya-dan-sparepart", label: "Biaya & Spare Part" },
  { href: "#pelaporan-ekspor", label: "Pelaporan" },
];

function createInitialState<T>(): SectionState<T> {
  return {
    status: "LOADING",
    data: null,
    meta: null,
    errorMessage: null,
  };
}

function resolveEnvelopeState<T>(
  envelope: ApiEnvelope<T>,
  isEmptyFn: (data: T | undefined) => boolean
): SectionState<T> {
  if (!envelope.success) {
    return {
      status: "ERROR",
      data: null,
      meta: envelope.meta ?? null,
      errorMessage:
        envelope.error?.message ?? "Terjadi kesalahan saat memuat data.",
    };
  }
  if (envelope.meta?.data_stale) {
    return {
      status: "STALE_DATA",
      data: envelope.data ?? null,
      meta: envelope.meta,
      errorMessage: null,
    };
  }
  if (!envelope.data || isEmptyFn(envelope.data)) {
    return {
      status: "EMPTY",
      data: envelope.data ?? null,
      meta: envelope.meta ?? null,
      errorMessage: null,
    };
  }
  return {
    status: "SUCCESS",
    data: envelope.data,
    meta: envelope.meta ?? null,
    errorMessage: null,
  };
}

function resolveFetchFailure<T>(err: unknown): SectionState<T> {
  const message =
    err instanceof Error
      ? err.message
      : "Backend API tidak dapat dijangkau saat ini.";
  return {
    status: "DATA_UNAVAILABLE",
    data: null,
    meta: null,
    errorMessage: message,
  };
}

function applySettledResult<T>(
  result: PromiseSettledResult<ApiEnvelope<T>>,
  isEmptyFn: (data: T | undefined) => boolean
): SectionState<T> {
  return result.status === "fulfilled"
    ? resolveEnvelopeState(result.value, isEmptyFn)
    : resolveFetchFailure<T>(result.reason);
}

export default function DashboardModulePage() {
  const [filters, setFilters] = useState<DashboardFilters>(
    INITIAL_DASHBOARD_FILTERS
  );
  const [isRefreshing, setIsRefreshing] = useState(true);
  const [refreshNonce, setRefreshNonce] = useState(0);
  const [filterOptions, setFilterOptions] = useState<DashboardFilterOptions>(
    {}
  );

  // Hydrate current WIB date without SSR mismatch or synchronous setState in effect.
  const currentDateWib = useSyncExternalStore(
    subscribeNoop,
    getClientWibDateSnapshot,
    getServerWibDateSnapshot
  );

  const abortControllerRef = useRef<AbortController | null>(null);
  const requestSeqRef = useRef(0);

  const [overviewState, setOverviewState] = useState<
    SectionState<DashboardOverviewData>
  >(() => createInitialState<DashboardOverviewData>());
  const [kpiState, setKpiState] = useState<SectionState<DashboardKpiData>>(() =>
    createInitialState<DashboardKpiData>()
  );
  const [breakdownState, setBreakdownState] = useState<
    SectionState<DashboardBreakdownData>
  >(() => createInitialState<DashboardBreakdownData>());
  const [costState, setCostState] = useState<SectionState<DashboardCostData>>(
    () => createInitialState<DashboardCostData>()
  );
  const [sparePartState, setSparePartState] = useState<
    SectionState<DashboardSparePartData>
  >(() => createInitialState<DashboardSparePartData>());

  const dateRangeError = validateDateRange(filters.dateFrom, filters.dateTo);

  // Load live division master options from /core/divisions once on mount (falls back cleanly to static list if unavailable).
  useEffect(() => {
    const controller = new AbortController();
    void (async () => {
      try {
        const res = await apiFetch<CoreDivisionItem[]>("/core/divisions", {
          signal: controller.signal,
        });
        if (controller.signal.aborted) return;
        if (res.success && Array.isArray(res.data) && res.data.length > 0) {
          setFilterOptions((prev) => ({
            ...prev,
            divisions: res.data!.map((d) => ({
              value: d.code,
              label: d.name,
            })),
          }));
        }
      } catch {
        // Silent fallback to built-in DIVISION_OPTIONS in DashboardFilterBar
      }
    })();
    return () => controller.abort();
  }, []);

  const markSectionsLoading = useCallback(() => {
    setIsRefreshing(true);
    setOverviewState((prev) => ({ ...prev, status: "LOADING" }));
    setKpiState((prev) => ({ ...prev, status: "LOADING" }));
    setBreakdownState((prev) => ({ ...prev, status: "LOADING" }));
    setCostState((prev) => ({ ...prev, status: "LOADING" }));
    setSparePartState((prev) => ({ ...prev, status: "LOADING" }));
  }, []);

  const handleFiltersChange = useCallback(
    (next: DashboardFilters) => {
      setFilters(next);
      if (validateDateRange(next.dateFrom, next.dateTo)) {
        abortControllerRef.current?.abort();
        setIsRefreshing(false);
      } else {
        markSectionsLoading();
      }
    },
    [markSectionsLoading]
  );

  const handleReset = useCallback(() => {
    handleFiltersChange({ ...INITIAL_DASHBOARD_FILTERS });
  }, [handleFiltersChange]);

  const handleRefresh = useCallback(() => {
    if (dateRangeError) return;
    markSectionsLoading();
    setRefreshNonce((n) => n + 1);
  }, [dateRangeError, markSectionsLoading]);

  useEffect(() => {
    if (dateRangeError) {
      abortControllerRef.current?.abort();
      return;
    }

    abortControllerRef.current?.abort();
    const controller = new AbortController();
    abortControllerRef.current = controller;
    const requestSeq = ++requestSeqRef.current;

    const query = buildDashboardQuery(filters);
    const reqInit: RequestInit = { signal: controller.signal };

    void (async () => {
      const [overviewRes, kpiRes, breakdownRes, costRes, sparePartRes] =
        await Promise.allSettled([
          apiFetch<DashboardOverviewData>(
            `/dashboard/overview${query}`,
            reqInit
          ),
          apiFetch<DashboardKpiData>(`/dashboard/kpi${query}`, reqInit),
          apiFetch<DashboardBreakdownData>(
            `/dashboard/breakdown-downtime${query}`,
            reqInit
          ),
          apiFetch<DashboardCostData>(`/dashboard/costs${query}`, reqInit),
          apiFetch<DashboardSparePartData>(
            `/dashboard/spare-parts${query}`,
            reqInit
          ),
        ]);

      // Ignore aborted or superseded responses to prevent stale overwrites and unmount updates.
      if (controller.signal.aborted || requestSeq !== requestSeqRef.current) {
        return;
      }

      setOverviewState(applySettledResult(overviewRes, (d) => !d?.summary));
      setKpiState(
        applySettledResult(kpiRes, (d) => (d?.metrics?.length ?? 0) === 0)
      );
      setBreakdownState(
        applySettledResult(breakdownRes, (d) => (d?.items?.length ?? 0) === 0)
      );
      setCostState(applySettledResult(costRes, isCostDataEmpty));
      setSparePartState(
        applySettledResult(sparePartRes, (d) => (d?.items?.length ?? 0) === 0)
      );
      setIsRefreshing(false);
    })();

    return () => {
      controller.abort();
    };
  }, [filters, dateRangeError, refreshNonce]);

  // Surface backend-provided timestamp only when returned by API metadata (never fabricate freshness).
  const latestBackendTimestamp = useMemo(() => {
    const candidates = [
      overviewState.meta?.timestamp_wib,
      kpiState.meta?.timestamp_wib,
      breakdownState.meta?.timestamp_wib,
      costState.meta?.timestamp_wib,
      sparePartState.meta?.timestamp_wib,
    ].filter((t): t is string => Boolean(t));
    return candidates[0] ?? null;
  }, [
    overviewState.meta?.timestamp_wib,
    kpiState.meta?.timestamp_wib,
    breakdownState.meta?.timestamp_wib,
    costState.meta?.timestamp_wib,
    sparePartState.meta?.timestamp_wib,
  ]);

  return (
    <div className="space-y-5 pb-6">
      {/* Page Header */}
      <header className="bg-white border border-slate-200 rounded-xl shadow-2xs p-4 sm:p-5 space-y-4">
        <div className="flex flex-col lg:flex-row lg:items-start lg:justify-between gap-3">
          <div className="space-y-1">
            <p className="text-[11px] uppercase tracking-wider font-semibold text-emerald-700">
              Modul 1 · Dashboard &amp; Analitik Engineering
            </p>
            <h2 className="text-xl sm:text-2xl font-bold text-slate-900 tracking-tight">
              Dashboard Engineering CMMS
            </h2>
            <p className="text-xs sm:text-sm text-slate-500 max-w-2xl leading-relaxed">
              Pemantauan terpusat aset, status Work Order, keandalan
              (MTBF/MTTR/PM Compliance), Pareto downtime, biaya pemeliharaan,
              dan Net Warehouse Issue spare part — PT Bintang Toedjoe Site
              Pulogadung.
            </p>
          </div>

          {/* Timezone & Reliable API Metadata Indicators */}
          <div className="flex flex-col sm:flex-row lg:flex-col items-start sm:items-center lg:items-end gap-1.5 shrink-0">
            <div className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-slate-50 border border-slate-200 text-xs text-slate-700">
              <IconCalendar className="w-3.5 h-3.5 text-slate-500 shrink-0" />
              <span className="font-medium">
                {currentDateWib ? `${currentDateWib} · WIB` : "Asia/Jakarta (WIB)"}
              </span>
            </div>

            {latestBackendTimestamp && (
              <div className="inline-flex items-center gap-1.5 px-3 py-1 rounded-lg bg-emerald-50/70 border border-emerald-200/80 text-[11px] text-emerald-900">
                <IconClock className="w-3.5 h-3.5 text-emerald-700 shrink-0" />
                <span>
                  Respons API:{" "}
                  <strong className="font-semibold">
                    {formatWIB(latestBackendTimestamp)}
                  </strong>
                </span>
              </div>
            )}
          </div>
        </div>

        {/* In-Page Section Jump Bar */}
        <nav
          aria-label="Navigasi Seksi Dashboard"
          className="pt-3 border-t border-slate-100 flex flex-wrap items-center gap-1.5"
        >
          {SECTION_LINKS.map((link) => (
            <a
              key={link.href}
              href={link.href}
              className="px-2.5 py-1 rounded-md text-xs font-medium text-slate-600 bg-slate-50 hover:bg-slate-100 hover:text-slate-900 border border-slate-200/80 transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-slate-400 focus-visible:ring-offset-1"
            >
              {link.label}
            </a>
          ))}
        </nav>
      </header>

      {/* Filter Toolbar */}
      <DashboardFilterBar
        filters={filters}
        options={filterOptions}
        isRefreshing={isRefreshing && !dateRangeError}
        dateRangeError={dateRangeError}
        onChange={handleFiltersChange}
        onReset={handleReset}
        onRefresh={handleRefresh}
      />

      {/* Primary KPI Overview Cards */}
      <AssetOverviewCards state={overviewState} onRetry={handleRefresh} />

      {/* Operational Overview (Assets + Work Orders by Status) */}
      <WorkOrderSummary state={overviewState} onRetry={handleRefresh} />

      {/* Reliability KPIs & Version Traceability */}
      <ReliabilityKpiPanel state={kpiState} onRetry={handleRefresh} />

      {/* Breakdown & Downtime Pareto */}
      <BreakdownDowntimeCharts state={breakdownState} onRetry={handleRefresh} />

      {/* Maintenance Cost & Net Warehouse Issue Spare Part */}
      <CostAndSparePartCharts
        costState={costState}
        sparePartState={sparePartState}
        onRetryCost={handleRefresh}
        onRetrySparePart={handleRefresh}
      />

      {/* Flexible Reporting & Export Readiness */}
      <FlexibleReportBuilder filters={filters} />
    </div>
  );
}
