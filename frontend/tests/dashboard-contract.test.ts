import assert from "node:assert/strict";
import { afterEach, describe, it } from "node:test";
import { apiFetch, formatWIB, getApiBaseUrl } from "@/lib/api-client";
import type { ApiEnvelope } from "@/lib/types";
import {
  INITIAL_DASHBOARD_FILTERS,
  WORK_ORDER_TYPE_API_MAP,
  buildDashboardQuery,
  formatCurrentDateWIB,
  formatDateWIB,
  formatFilterValueDisplay,
  formatNullableNumber,
  formatNumericOnly,
  getActiveFilterEntries,
  getBreakdownItemKey,
  getCostItemKey,
  isCostDataEmpty,
  validateDateRange,
  type DashboardCostData,
  type DashboardFilters,
  type DashboardOverviewData,
} from "@/features/dashboard/types";

const originalFetch = globalThis.fetch;
const originalInternalApiUrl = process.env.INTERNAL_API_URL;
const originalPublicApiUrl = process.env.NEXT_PUBLIC_API_URL;

afterEach(() => {
  globalThis.fetch = originalFetch;
  if (originalInternalApiUrl === undefined) {
    delete process.env.INTERNAL_API_URL;
  } else {
    process.env.INTERNAL_API_URL = originalInternalApiUrl;
  }
  if (originalPublicApiUrl === undefined) {
    delete process.env.NEXT_PUBLIC_API_URL;
  } else {
    process.env.NEXT_PUBLIC_API_URL = originalPublicApiUrl;
  }
});

describe("A. ALCOA+ Numeric Zero vs Null Contract Helpers", () => {
  it("preserves numeric 0 and 0.00 as valid zero rather than unavailable", () => {
    assert.equal(formatNumericOnly(0), "0");
    assert.equal(formatNumericOnly(0.0), "0");
    assert.equal(formatNullableNumber(0), "0");
    assert.equal(formatNullableNumber(0.0), "0");
    assert.equal(formatNullableNumber(0, "kejadian"), "0 kejadian");
    assert.equal(formatNullableNumber(0, "%"), "0 %");
    assert.equal(formatNullableNumber(0, "PCS"), "0 PCS");
  });

  it("renders null, undefined, and NaN as Data belum tersedia (never 0)", () => {
    assert.equal(formatNullableNumber(null), "Data belum tersedia");
    assert.equal(formatNullableNumber(null, "%"), "Data belum tersedia");
    assert.equal(formatNullableNumber(undefined), "Data belum tersedia");
    assert.equal(formatNullableNumber(Number.NaN), "Data belum tersedia");
  });

  it("treats budget_amount = 0.00 as non-empty valid cost data while all-null cost data is empty", () => {
    const zeroBudgetData: DashboardCostData = {
      summary: {
        budget_amount: 0.0,
        planned_cost: null,
        unplanned_cost: null,
        breakdown_cost: null,
        currency: "IDR",
      },
      items: [],
    };
    assert.equal(isCostDataEmpty(zeroBudgetData), false);

    const allNullEmptyData: DashboardCostData = {
      summary: {
        budget_amount: null,
        planned_cost: null,
        unplanned_cost: null,
        breakdown_cost: null,
        currency: "IDR",
      },
      items: [],
    };
    assert.equal(isCostDataEmpty(allNullEmptyData), true);
    assert.equal(isCostDataEmpty(undefined), true);
  });
});

describe("B. HTTP 500, Network Failure, and Retry at API Client Boundary", () => {
  it("recognizes HTTP 500 JSON envelope as an API error without converting to empty success", async () => {
    const requestedUrls: string[] = [];
    const requestedInit: Array<RequestInit | undefined> = [];

    process.env.INTERNAL_API_URL = "http://backend.local:8080/api/v1";

    globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
      requestedUrls.push(String(input));
      requestedInit.push(init);
      return new Response(
        JSON.stringify({
          success: false,
          error: {
            code: "INTERNAL_ERROR",
            message: "Gagal membaca ringkasan dashboard dari database.",
          },
          meta: { timestamp_wib: "2026-08-15T10:00:00+07:00" },
        }),
        {
          status: 500,
          headers: { "Content-Type": "application/json" },
        }
      );
    }) as typeof fetch;

    const envelope = await apiFetch<DashboardOverviewData>("/dashboard/overview");

    assert.equal(requestedUrls.length, 1);
    assert.equal(
      requestedUrls[0],
      "http://backend.local:8080/api/v1/dashboard/overview"
    );
    assert.equal(requestedInit[0]?.cache, "no-store");
    assert.equal(envelope.success, false);
    assert.equal(envelope.data, undefined);
    assert.equal(envelope.error?.code, "INTERNAL_ERROR");
    assert.equal(
      envelope.error?.message,
      "Gagal membaca ringkasan dashboard dari database."
    );
  });

  it("rejects on non-JSON HTTP 500 body and network failure rather than returning fake zero/empty data", async () => {
    process.env.INTERNAL_API_URL = "http://backend.local:8080/api/v1";

    globalThis.fetch = (async () =>
      new Response("<html>500 Internal Server Error</html>", {
        status: 500,
        headers: { "Content-Type": "text/html" },
      })) as typeof fetch;

    await assert.rejects(() => apiFetch("/dashboard/overview"), SyntaxError);

    globalThis.fetch = (async () => {
      throw new TypeError("Failed to fetch");
    }) as typeof fetch;

    await assert.rejects(
      () => apiFetch("/dashboard/overview"),
      /Failed to fetch/
    );
  });

  it("triggers a new HTTP request on retry and replaces HTTP 500 failure with successful data", async () => {
    process.env.INTERNAL_API_URL = "http://backend.local:8080/api/v1";
    let callCount = 0;

    const successPayload: ApiEnvelope<DashboardOverviewData> = {
      success: true,
      data: {
        summary: {
          total_assets: 10,
          open_breakdowns: 0,
          overdue_work_orders: null,
          pm_compliance_pct: null,
        },
        assets_by_status: [{ status: "ACTIVE", count: 10 }],
        work_orders_by_status: [],
      },
      meta: { timestamp_wib: "2026-08-15T10:05:00+07:00" },
    };

    globalThis.fetch = (async () => {
      callCount += 1;
      if (callCount === 1) {
        return new Response(
          JSON.stringify({
            success: false,
            error: {
              code: "INTERNAL_ERROR",
              message: "Temporary database outage",
            },
            meta: { timestamp_wib: "2026-08-15T10:04:00+07:00" },
          }),
          { status: 500, headers: { "Content-Type": "application/json" } }
        );
      }
      return new Response(JSON.stringify(successPayload), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }) as typeof fetch;

    const firstAttempt = await apiFetch<DashboardOverviewData>(
      "/dashboard/overview?division=MAINTENANCE"
    );
    assert.equal(firstAttempt.success, false);
    assert.equal(firstAttempt.data, undefined);

    const retryAttempt = await apiFetch<DashboardOverviewData>(
      "/dashboard/overview?division=MAINTENANCE"
    );
    assert.equal(callCount, 2);
    assert.equal(retryAttempt.success, true);
    assert.equal(retryAttempt.data?.summary?.total_assets, 10);
    assert.equal(retryAttempt.data?.summary?.open_breakdowns, 0);
    assert.equal(retryAttempt.data?.summary?.overdue_work_orders, null);
  });

  it("resolves API base URLs and sets JSON and Idempotency-Key headers cleanly", async () => {
    process.env.INTERNAL_API_URL = "http://cmms-backend:8080/api/v1/";
    assert.equal(getApiBaseUrl(), "http://cmms-backend:8080/api/v1/");

    let capturedUrl = "";
    let capturedHeaders: Headers | null = null;
    globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
      capturedUrl = String(input);
      capturedHeaders = new Headers(init?.headers);
      return new Response(
        JSON.stringify({
          success: true,
          data: {},
          meta: { timestamp_wib: "2026-08-15T10:00:00+07:00" },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } }
      );
    }) as typeof fetch;

    await apiFetch("dashboard/kpi", { idempotencyKey: "req-123" });

    assert.equal(capturedUrl, "http://cmms-backend:8080/api/v1/dashboard/kpi");
    assert.equal(capturedHeaders!.get("content-type"), "application/json");
    assert.equal(capturedHeaders!.get("idempotency-key"), "req-123");
  });
});

describe("C. Canonical Filter Serialization", () => {
  it("serializes all 5 canonical filter parameters with exact backend names and values", () => {
    const filters: DashboardFilters = {
      ...INITIAL_DASHBOARD_FILTERS,
      dateFrom: "2026-08-01",
      dateTo: "2026-08-15",
      division: "MAINTENANCE",
      woType: "PM",
      woStatus: "IN_PROGRESS",
    };

    const query = buildDashboardQuery(filters);
    const params = new URLSearchParams(query);

    assert.equal(params.get("from"), "2026-08-01");
    assert.equal(params.get("to"), "2026-08-15");
    assert.equal(params.get("division"), "MAINTENANCE");
    assert.equal(params.get("wo_type"), "PREVENTIVE");
    assert.equal(params.get("wo_status"), "IN_PROGRESS");

    // Verify no frontend-camelCase accidental parameter names leak into URL
    assert.equal(params.has("dateFrom"), false);
    assert.equal(params.has("dateTo"), false);
    assert.equal(params.has("woType"), false);
    assert.equal(params.has("woStatus"), false);
    assert.equal(Array.from(params.keys()).length, 5);
  });

  it("maps every canonical WorkOrderType option cleanly without inventing values", () => {
    assert.deepEqual(WORK_ORDER_TYPE_API_MAP, {
      BREAKDOWN: "BREAKDOWN",
      PM: "PREVENTIVE",
      INSPECTION: "INSPECTION",
      CORRECTIVE: "CORRECTIVE",
    });

    for (const [uiValue, apiValue] of Object.entries(WORK_ORDER_TYPE_API_MAP)) {
      const q = buildDashboardQuery({
        ...INITIAL_DASHBOARD_FILTERS,
        woType: uiValue as DashboardFilters["woType"],
      });
      assert.equal(q, `?wo_type=${apiValue}`);
    }
  });

  it("omits unset/empty filters, supports partial subsets, and removes cleared parameters", async () => {
    assert.equal(buildDashboardQuery(INITIAL_DASHBOARD_FILTERS), "");

    const partial: DashboardFilters = {
      ...INITIAL_DASHBOARD_FILTERS,
      division: "UTILITY",
      dateFrom: "2026-08-10",
    };
    const partialQuery = buildDashboardQuery(partial);
    assert.equal(partialQuery, "?from=2026-08-10&division=UTILITY");

    const clearedDivision: DashboardFilters = {
      ...partial,
      division: "",
    };
    const clearedQuery = buildDashboardQuery(clearedDivision);
    assert.equal(clearedQuery, "?from=2026-08-10");
    assert.equal(new URLSearchParams(clearedQuery).has("division"), false);

    // Verify filter changes and clearing drive exact URLs sent through apiFetch
    process.env.INTERNAL_API_URL = "http://backend.local:8080/api/v1";
    const calledUrls: string[] = [];
    globalThis.fetch = (async (input: RequestInfo | URL) => {
      calledUrls.push(String(input));
      return new Response(
        JSON.stringify({
          success: true,
          data: { items: [] },
          meta: { timestamp_wib: "2026-08-15T10:00:00+07:00" },
        }),
        { status: 200, headers: { "Content-Type": "application/json" } }
      );
    }) as typeof fetch;

    await apiFetch(`/dashboard/spare-parts${partialQuery}`);
    await apiFetch(`/dashboard/spare-parts${clearedQuery}`);
    await apiFetch(
      `/dashboard/spare-parts${buildDashboardQuery(INITIAL_DASHBOARD_FILTERS)}`
    );

    assert.deepEqual(calledUrls, [
      "http://backend.local:8080/api/v1/dashboard/spare-parts?from=2026-08-10&division=UTILITY",
      "http://backend.local:8080/api/v1/dashboard/spare-parts?from=2026-08-10",
      "http://backend.local:8080/api/v1/dashboard/spare-parts",
    ]);
  });

  it("builds active filter entries with Indonesian labels and display formatting", () => {
    const active = getActiveFilterEntries({
      ...INITIAL_DASHBOARD_FILTERS,
      division: "BUILDING",
      woType: "PM",
      dateFrom: "2026-08-15",
    });

    assert.equal(active.length, 3);
    assert.deepEqual(
      active.map((e) => ({
        key: e.key,
        label: e.label,
        value: e.value,
      })),
      [
        { key: "dateFrom", label: "Tanggal Mulai", value: "2026-08-15" },
        { key: "division", label: "Divisi", value: "BUILDING" },
        { key: "woType", label: "Jenis WO", value: "PM" },
      ]
    );
    assert.equal(
      formatFilterValueDisplay("division", "BUILDING"),
      "Building Maintenance"
    );
    assert.equal(
      formatFilterValueDisplay("woType", "PM"),
      "Preventive Maintenance (PM)"
    );
    assert.match(formatFilterValueDisplay("dateFrom", "2026-08-15"), /15.*2026/);
  });
});

describe("D. Date Validation", () => {
  it("validates valid range, reversed range, open-ended ranges, same-day, and cleared dates", () => {
    assert.equal(validateDateRange("2026-08-01", "2026-08-15"), null);
    assert.equal(
      validateDateRange("2026-08-20", "2026-08-10"),
      "Tanggal mulai tidak boleh lebih besar dari tanggal akhir."
    );
    assert.equal(validateDateRange("", "2026-08-15"), null);
    assert.equal(validateDateRange("2026-08-01", ""), null);
    assert.equal(validateDateRange("2026-08-15", "2026-08-15"), null);
    assert.equal(validateDateRange("", ""), null);
  });
});

describe("E. Formatting Consistency (id-ID & Asia/Jakarta WIB)", () => {
  it("formats integers, decimals, negative values, and percentages per id-ID locale", () => {
    assert.equal(formatNumericOnly(12500), "12.500");
    assert.equal(formatNumericOnly(1500000), "1.500.000");
    assert.equal(formatNumericOnly(12.345), "12,35");
    assert.equal(formatNumericOnly(-3.5), "-3,5");
    assert.equal(formatNullableNumber(94.5, "%"), "94,5 %");
    assert.equal(formatNullableNumber(0, "%"), "0 %");
  });

  it("formats WIB dates without UTC day-shift and preserves fallback text for null/empty", () => {
    const anchoredDate = formatDateWIB("2026-08-15");
    assert.match(anchoredDate, /15.*Agu.*2026/);
    assert.equal(formatDateWIB(null), "Belum tersedia");
    assert.equal(formatDateWIB(""), "Belum tersedia");
    assert.equal(formatDateWIB("invalid-date"), "invalid-date");

    // 2026-08-14T17:00:00Z is exactly 2026-08-15 00:00 WIB
    const wibTimestamp = formatWIB("2026-08-14T17:00:00Z");
    assert.match(wibTimestamp, /15.*Agu.*2026.*WIB$/);
    assert.equal(formatWIB(null), "Belum tersedia");
    assert.equal(formatWIB(undefined), "Belum tersedia");

    const headerDate = formatCurrentDateWIB(new Date("2026-08-14T17:00:00Z"));
    assert.match(headerDate, /15.*Agustus.*2026/);
  });

  it("generates stable unique keys for breakdown and cost rows across divisions and shifts", () => {
    const k1 = getBreakdownItemKey({
      id: "ast-1:SHIFT_1",
      label: "Blister A1",
      asset_code: "AST-01",
      division: "MAINTENANCE",
      shift: "SHIFT_1",
      incident_count: 2,
      downtime_minutes: 120,
    });
    const k2 = getBreakdownItemKey({
      id: "ast-1:SHIFT_2",
      label: "Blister A1",
      asset_code: "AST-01",
      division: "MAINTENANCE",
      shift: "SHIFT_2",
      incident_count: 1,
      downtime_minutes: 30,
    });
    assert.notEqual(k1, k2);

    const c1 = getCostItemKey({
      period_label: "2026-08",
      division: "BUILDING",
      budget_amount: 100000,
      planned_cost: null,
      unplanned_cost: null,
      breakdown_cost: null,
    });
    const c2 = getCostItemKey({
      period_label: "2026-08",
      division: "UTILITY",
      budget_amount: 150000,
      planned_cost: null,
      unplanned_cost: null,
      breakdown_cost: null,
    });
    assert.notEqual(c1, c2);
  });
});
