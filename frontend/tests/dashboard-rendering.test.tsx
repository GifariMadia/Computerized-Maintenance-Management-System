import assert from "node:assert/strict";
import { describe, it } from "node:test";
import React, { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { AssetOverviewCards } from "@/features/dashboard/AssetOverviewCards";
import { BreakdownDowntimeCharts } from "@/features/dashboard/BreakdownDowntimeCharts";
import { CostAndSparePartCharts } from "@/features/dashboard/CostAndSparePartCharts";
import { DashboardFilterBar } from "@/features/dashboard/DashboardFilterBar";
import { FlexibleReportBuilder } from "@/features/dashboard/FlexibleReportBuilder";
import { ReliabilityKpiPanel } from "@/features/dashboard/ReliabilityKpiPanel";
import { SectionStatusBanner } from "@/features/dashboard/SectionStatusBanner";
import { WorkOrderSummary } from "@/features/dashboard/WorkOrderSummary";
import {
  INITIAL_DASHBOARD_FILTERS,
  type DashboardBreakdownData,
  type DashboardCostData,
  type DashboardKpiData,
  type DashboardOverviewData,
  type DashboardSparePartData,
  type SectionState,
} from "@/features/dashboard/types";

const META_WIB = { timestamp_wib: "2026-08-15T10:00:00+07:00" };

function countOccurrences(haystack: string, needle: string): number {
  if (!needle) return 0;
  return haystack.split(needle).length - 1;
}

function findElements(
  node: ReactNode,
  predicate: (el: ReactElement<Record<string, unknown>>) => boolean
): Array<ReactElement<Record<string, unknown>>> {
  const results: Array<ReactElement<Record<string, unknown>>> = [];
  if (Array.isArray(node)) {
    for (const child of node) {
      results.push(...findElements(child, predicate));
    }
    return results;
  }
  if (!isValidElement(node)) {
    return results;
  }
  const el = node as ReactElement<Record<string, unknown>>;
  if (predicate(el)) {
    results.push(el);
  }
  if (el.props && "children" in el.props) {
    results.push(...findElements(el.props.children as ReactNode, predicate));
  }
  return results;
}

function extractText(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") {
    return String(node);
  }
  if (Array.isArray(node)) {
    return node.map(extractText).join("");
  }
  if (isValidElement(node)) {
    const props = node.props as Record<string, unknown>;
    return extractText(props.children as ReactNode);
  }
  return "";
}

describe("A. ALCOA+ Numeric Zero vs Null Component Rendering", () => {
  it("AssetOverviewCards distinguishes open_breakdowns = 0 from null overdue_work_orders and pm_compliance_pct", () => {
    const state: SectionState<DashboardOverviewData> = {
      status: "SUCCESS",
      data: {
        summary: {
          total_assets: 12,
          open_breakdowns: 0,
          overdue_work_orders: null,
          pm_compliance_pct: null,
        },
        assets_by_status: [],
        work_orders_by_status: [],
      },
      meta: META_WIB,
      errorMessage: null,
    };

    const html = renderToStaticMarkup(<AssetOverviewCards state={state} />);

    // Confirmed positive and numeric 0 values
    assert.match(html, />12<\/span>/);
    assert.match(html, />0<\/span>/);
    assert.match(html, /Terkonfirmasi \(0\)/);
    assert.match(html, /Tidak ada gangguan berstatus OPEN \/ IN_PROGRESS/);

    // Exactly two unavailable badges (overdue_work_orders=null & pm_compliance_pct=null)
    assert.equal(countOccurrences(html, "Data belum tersedia"), 2);
    assert.match(html, /Menunggu penetapan aturan batas keterlambatan \(SLA\) WO/);
    assert.match(
      html,
      /Formula perhitungan menunggu persetujuan Engineering Manager/
    );
  });

  it("AssetOverviewCards renders undefined summary fields as Data belum tersedia (never coerced to 0)", () => {
    const state: SectionState<DashboardOverviewData> = {
      status: "EMPTY",
      data: {},
      meta: META_WIB,
      errorMessage: null,
    };

    const html = renderToStaticMarkup(<AssetOverviewCards state={state} />);

    assert.equal(countOccurrences(html, "Data belum tersedia"), 4);
    assert.doesNotMatch(html, /Terkonfirmasi \(0\)/);
  });

  it("ReliabilityKpiPanel renders unapproved null KPIs as DATA_UNAVAILABLE and approved value = 0 as numeric 0", () => {
    const unapprovedState: SectionState<DashboardKpiData> = {
      status: "SUCCESS",
      data: {
        metrics: [
          {
            code: "MTBF",
            name: "Mean Time Between Failures",
            value: null,
            unit: "hours",
            status: "DATA_UNAVAILABLE",
            target_value: 200,
            warning_threshold: 160,
            critical_threshold: 120,
            version: 1,
            effective_from: "2026-01-01",
            approved_by: null,
            definition_approved: false,
          },
          {
            code: "MTTR",
            name: "Mean Time To Repair",
            value: null,
            unit: "hours",
            status: "DATA_UNAVAILABLE",
            target_value: 2.5,
            version: 1,
            effective_from: "2026-01-01",
            approved_by: null,
            definition_approved: false,
          },
        ],
      },
      meta: META_WIB,
      errorMessage: null,
    };

    const unapprovedHtml = renderToStaticMarkup(
      <ReliabilityKpiPanel state={unapprovedState} />
    );
    assert.match(unapprovedHtml, /0\/2 Definisi Disetujui EM/);
    assert.equal(countOccurrences(unapprovedHtml, "DATA_UNAVAILABLE"), 2);
    assert.equal(countOccurrences(unapprovedHtml, "Data belum tersedia"), 2);
    assert.match(unapprovedHtml, /Draft Target \(Unapproved\)/);
    assert.match(unapprovedHtml, /200 jam/);
    assert.match(unapprovedHtml, /2,5 jam/);

    // Approved KPI with confirmed numeric 0 vs approved KPI with null value
    const approvedMixedState: SectionState<DashboardKpiData> = {
      status: "SUCCESS",
      data: {
        metrics: [
          {
            code: "PM_COMPLIANCE",
            name: "PM Compliance",
            value: 0,
            unit: "%",
            status: "CRITICAL",
            target_value: 95,
            version: 2,
            effective_from: "2026-06-01",
            approved_by: "EM Pulogadung",
            definition_approved: true,
          },
          {
            code: "MTBF",
            name: "Mean Time Between Failures",
            value: null,
            unit: "hours",
            status: "DATA_UNAVAILABLE",
            target_value: 200,
            version: 2,
            effective_from: "2026-06-01",
            approved_by: "EM Pulogadung",
            definition_approved: true,
          },
        ],
      },
      meta: META_WIB,
      errorMessage: null,
    };

    const approvedHtml = renderToStaticMarkup(
      <ReliabilityKpiPanel state={approvedMixedState} />
    );
    assert.match(approvedHtml, /2\/2 Definisi Disetujui EM/);
    assert.match(approvedHtml, />0<\/span>/);
    assert.match(approvedHtml, /CRITICAL/);
    assert.equal(countOccurrences(approvedHtml, "Data belum tersedia"), 1);
    assert.match(approvedHtml, /Target Resmi/);
  });

  it("CostAndSparePartCharts preserves budget_amount = 0.00 IDR and Net Warehouse Issue = 0 while keeping null costs unavailable", () => {
    const costState: SectionState<DashboardCostData> = {
      status: "SUCCESS",
      data: {
        summary: {
          budget_amount: 0.0,
          planned_cost: null,
          unplanned_cost: null,
          breakdown_cost: null,
          currency: "IDR",
        },
        items: [
          {
            period_label: "2026-08",
            division: "BUILDING",
            budget_amount: 0.0,
            planned_cost: null,
            unplanned_cost: null,
            breakdown_cost: null,
          },
        ],
      },
      meta: META_WIB,
      errorMessage: null,
    };

    const sparePartState: SectionState<DashboardSparePartData> = {
      status: "SUCCESS",
      data: {
        summary: {
          total_net_warehouse_issue: 0,
          date_basis: "transacted_at",
        },
        monthly_trends: [{ period_label: "2026-08", net_warehouse_issue: 0 }],
        yearly_trends: [{ period_label: "2026", net_warehouse_issue: 0 }],
        items: [
          {
            part_code: "SP-001",
            part_name: "Bearing 6205",
            theoretical_qty: null,
            net_warehouse_issue_qty: 0,
            current_stock: 0,
            reorder_point: 5,
            unit: "PCS",
            movement_category: null,
            stockout_risk: null,
          },
          {
            part_code: "SP-002",
            part_name: "V-Belt A42",
            theoretical_qty: null,
            net_warehouse_issue_qty: -3.5,
            current_stock: 12,
            reorder_point: null,
            unit: "PCS",
            movement_category: null,
            stockout_risk: null,
          },
        ],
      },
      meta: META_WIB,
      errorMessage: null,
    };

    const html = renderToStaticMarkup(
      <CostAndSparePartCharts
        costState={costState}
        sparePartState={sparePartState}
      />
    );

    // Budget = 0.00 IDR must render as IDR 0, not unavailable
    assert.match(html, /IDR 0/);
    // Exactly 3 unavailable cost summary cards (planned, unplanned, breakdown)
    assert.equal(countOccurrences(html, "Data belum tersedia"), 3);

    // Net Warehouse Issue = 0 must render numeric 0 (not "Belum ada transaksi")
    assert.doesNotMatch(html, /Belum ada transaksi/);
    assert.match(html, />0<\/p>/);
    assert.match(html, /0 PCS/);
    assert.match(html, /-3,5 PCS/);
    assert.match(html, /DATA_UNAVAILABLE/);
  });

  it("WorkOrderSummary preserves numeric 0 counts while rendering null counts as em-dash (never coerced to 0)", () => {
    const state: SectionState<DashboardOverviewData> = {
      status: "SUCCESS",
      data: {
        summary: {
          total_assets: 0,
          open_breakdowns: 0,
          overdue_work_orders: null,
          pm_compliance_pct: null,
        },
        assets_by_status: [
          { status: "ACTIVE", count: 0 },
          { status: "BREAKDOWN", count: null },
        ],
        work_orders_by_status: [
          { status: "OPEN", count: 0 },
          { status: "CLOSED", count: null },
        ],
      },
      meta: META_WIB,
      errorMessage: null,
    };

    const html = renderToStaticMarkup(<WorkOrderSummary state={state} />);

    // Confirmed 0 items render numeric 0
    assert.match(html, /Aktif Beroperasi/);
    assert.match(html, />0\s*<span[^>]*>\(0%\)<\/span>/);
    // Null items must NOT be coerced to 0 (0%) and header totals with null entries must say Data belum tersedia
    assert.equal(countOccurrences(html, "(0%)"), 1);
    assert.match(html, /—/);
    assert.equal(countOccurrences(html, "Data belum tersedia"), 2);
  });

  it("BreakdownDowntimeCharts distinguishes downtime_minutes = 0 from null downtime_minutes", () => {
    const withNullState: SectionState<DashboardBreakdownData> = {
      status: "SUCCESS",
      data: {
        items: [
          {
            id: "a1:SHIFT_1",
            label: "Blister A1",
            asset_code: "AST-01",
            division: "MAINTENANCE",
            shift: "SHIFT_1",
            incident_count: 2,
            downtime_minutes: null,
          },
        ],
      },
      meta: META_WIB,
      errorMessage: null,
    };

    const nullHtml = renderToStaticMarkup(
      <BreakdownDowntimeCharts state={withNullState} />
    );
    assert.match(nullHtml, /2 kejadian/);
    assert.match(nullHtml, /Downtime belum tersedia/);
    assert.match(nullHtml, /Sebagian timestamp belum lengkap/);
    assert.doesNotMatch(nullHtml, /0 menit/);

    const withZeroState: SectionState<DashboardBreakdownData> = {
      status: "SUCCESS",
      data: {
        items: [
          {
            id: "a2:SHIFT_1",
            label: "Chiller U1",
            asset_code: "AST-02",
            division: "UTILITY",
            shift: "SHIFT_1",
            incident_count: 1,
            downtime_minutes: 0,
          },
        ],
      },
      meta: META_WIB,
      errorMessage: null,
    };

    const zeroHtml = renderToStaticMarkup(
      <BreakdownDowntimeCharts state={withZeroState} />
    );
    assert.match(zeroHtml, /0 menit/);
    assert.doesNotMatch(zeroHtml, /Sebagian timestamp belum lengkap/);
  });
});

describe("B. HTTP 500 Error State & Retry Callback Wiring", () => {
  it("SectionStatusBanner renders role=alert on ERROR, wires Coba Lagi button to onRetry, and sanitizes raw fetch errors", () => {
    let retryClicks = 0;
    const onRetry = () => {
      retryClicks += 1;
    };

    const errorState: SectionState<DashboardOverviewData> = {
      status: "ERROR",
      data: null,
      meta: META_WIB,
      errorMessage: "Internal server error while querying dashboard",
    };

    const element = SectionStatusBanner({
      state: errorState,
      subject: "ringkasan aset",
      onRetry,
    });
    assert.ok(element);

    const html = renderToStaticMarkup(element);
    assert.match(html, /role="alert"/);
    assert.match(html, /Gagal memuat ringkasan aset:/);
    assert.match(html, /Internal server error while querying dashboard/);
    assert.match(html, /Coba Lagi/);

    // Verify retry button's real onClick handler invokes onRetry
    const buttons = findElements(element, (el) => el.type === "button");
    assert.equal(buttons.length, 1);
    assert.match(extractText(buttons[0]), /Coba Lagi/);
    assert.equal(typeof buttons[0].props.onClick, "function");
    (buttons[0].props.onClick as () => void)();
    assert.equal(retryClicks, 1);

    // Network failure sanitization in DATA_UNAVAILABLE state
    const unavailableHtml = renderToStaticMarkup(
      <SectionStatusBanner
        state={{
          status: "DATA_UNAVAILABLE",
          data: null,
          meta: null,
          errorMessage: "TypeError: Failed to fetch",
        }}
        subject="biaya pemeliharaan"
        onRetry={onRetry}
      />
    );
    assert.match(unavailableHtml, /role="status"/);
    assert.match(
      unavailableHtml,
      /Koneksi ke layanan CMMS API terputus atau belum aktif/
    );
    assert.doesNotMatch(unavailableHtml, /Failed to fetch/);
    assert.match(unavailableHtml, /Coba Lagi/);

    // SUCCESS / EMPTY / LOADING render no error/warning banner
    assert.equal(
      SectionStatusBanner({
        state: { status: "SUCCESS", data: {}, meta: META_WIB, errorMessage: null },
        subject: "ringkasan aset",
        onRetry,
      }),
      null
    );
  });

  it("all dashboard panels render ERROR state distinctly without misleading zero counts or empty-DB copy, and recover on retry success", () => {
    const errorOverview: SectionState<DashboardOverviewData> = {
      status: "ERROR",
      data: null,
      meta: META_WIB,
      errorMessage: "HTTP 500: query failure",
    };
    const errorKpi: SectionState<DashboardKpiData> = {
      status: "ERROR",
      data: null,
      meta: META_WIB,
      errorMessage: "HTTP 500: kpi failure",
    };
    const errorBreakdown: SectionState<DashboardBreakdownData> = {
      status: "ERROR",
      data: null,
      meta: META_WIB,
      errorMessage: "HTTP 500: breakdown failure",
    };
    const errorCost: SectionState<DashboardCostData> = {
      status: "ERROR",
      data: null,
      meta: META_WIB,
      errorMessage: "HTTP 500: cost failure",
    };
    const errorSpare: SectionState<DashboardSparePartData> = {
      status: "ERROR",
      data: null,
      meta: META_WIB,
      errorMessage: "HTTP 500: spare part failure",
    };

    const noop = () => {};
    const errorHtml = renderToStaticMarkup(
      <>
        <AssetOverviewCards state={errorOverview} onRetry={noop} />
        <WorkOrderSummary state={errorOverview} onRetry={noop} />
        <ReliabilityKpiPanel state={errorKpi} onRetry={noop} />
        <BreakdownDowntimeCharts state={errorBreakdown} onRetry={noop} />
        <CostAndSparePartCharts
          costState={errorCost}
          sparePartState={errorSpare}
          onRetryCost={noop}
          onRetrySparePart={noop}
        />
      </>
    );

    // Every section displays an alert banner and retry button
    assert.equal(countOccurrences(errorHtml, 'role="alert"'), 6);
    const retryButtons =
      errorHtml.match(/<button[^>]*>[\s\S]*?Coba Lagi<\/button>/g) ?? [];
    assert.equal(retryButtons.length, 6);

    // Must NOT confuse HTTP 500 with an empty database or display misleading zeros
    assert.doesNotMatch(errorHtml, /Terkonfirmasi \(0\)/);
    assert.doesNotMatch(errorHtml, /0 Catatan Aset/);
    assert.doesNotMatch(errorHtml, /0 Work Order/);
    assert.doesNotMatch(errorHtml, /0 Laporan Breakdown/);
    assert.doesNotMatch(errorHtml, /0 Data Periode Biaya/);
    assert.doesNotMatch(errorHtml, /0 Item Katalog Spare Part/);
    assert.doesNotMatch(errorHtml, /IDR 0/);
    assert.doesNotMatch(errorHtml, /Belum ada transaksi/);

    // Post-retry SUCCESS state replaces the error banner with actual response data
    const recoveredHtml = renderToStaticMarkup(
      <AssetOverviewCards
        state={{
          status: "SUCCESS",
          data: {
            summary: {
              total_assets: 18,
              open_breakdowns: 0,
              overdue_work_orders: null,
              pm_compliance_pct: null,
            },
          },
          meta: META_WIB,
          errorMessage: null,
        }}
        onRetry={noop}
      />
    );
    assert.doesNotMatch(recoveredHtml, /role="alert"/);
    assert.doesNotMatch(recoveredHtml, /Gagal memuat/);
    assert.match(recoveredHtml, />18<\/span>/);
    assert.match(recoveredHtml, /Terkonfirmasi \(0\)/);
  });
});

describe("C & D. Filter Toolbar, Date Validation, and Report Scope Rendering", () => {
  it("DashboardFilterBar displays active filter chips, enables Reset, and disables Muat Ulang on invalid date range", () => {
    const noop = () => {};

    // Clean initial state: Reset disabled, no date alert, aria-invalid=false
    const emptyHtml = renderToStaticMarkup(
      <DashboardFilterBar
        filters={INITIAL_DASHBOARD_FILTERS}
        isRefreshing={false}
        onChange={noop}
        onReset={noop}
        onRefresh={noop}
      />
    );
    assert.doesNotMatch(emptyHtml, /filter aktif/);
    assert.doesNotMatch(emptyHtml, /role="alert"/);
    assert.match(emptyHtml, /disabled=""[^>]*>Reset Filter<\/button>/);

    // Reversed date range: role=alert rendered, aria-invalid=true, Muat Ulang disabled
    const invalidHtml = renderToStaticMarkup(
      <DashboardFilterBar
        filters={{
          ...INITIAL_DASHBOARD_FILTERS,
          dateFrom: "2026-08-20",
          dateTo: "2026-08-10",
          division: "MAINTENANCE",
          woType: "PM",
        }}
        isRefreshing={false}
        onChange={noop}
        onReset={noop}
        onRefresh={noop}
      />
    );
    assert.match(invalidHtml, /role="alert"/);
    assert.match(
      invalidHtml,
      /Tanggal mulai tidak boleh lebih besar dari tanggal akhir\./
    );
    assert.equal(countOccurrences(invalidHtml, 'aria-invalid="true"'), 2);
    assert.match(invalidHtml, /4 filter aktif/);
    assert.match(invalidHtml, /Preventive Maintenance \(PM\)/);
    assert.match(
      invalidHtml,
      /<button[^>]*disabled=""[^>]*>.*Muat Ulang<\/span><\/button>/
    );

    // FlexibleReportBuilder reflects exact active filter scope
    const reportHtml = renderToStaticMarkup(
      <FlexibleReportBuilder
        filters={{
          ...INITIAL_DASHBOARD_FILTERS,
          division: "UTILITY",
          woStatus: "OPEN",
        }}
      />
    );
    assert.match(reportHtml, /Cakupan Filter Laporan \(2 aktif\)/);
    assert.match(reportHtml, /Utility/);
    assert.match(reportHtml, /OPEN/);
  });
});

describe("E. Formatting Consistency in Rendered Panels", () => {
  it("renders Indonesian Rupiah currency, decimal separators, and percentage units consistently", () => {
    const costHtml = renderToStaticMarkup(
      <CostAndSparePartCharts
        costState={{
          status: "SUCCESS",
          data: {
            summary: {
              budget_amount: 1500000.5,
              planned_cost: null,
              unplanned_cost: null,
              breakdown_cost: null,
              currency: "IDR",
            },
            items: [
              {
                period_label: "2026-08",
                division: "MAINTENANCE",
                budget_amount: 1500000.5,
                planned_cost: null,
                unplanned_cost: null,
                breakdown_cost: null,
              },
            ],
          },
          meta: META_WIB,
          errorMessage: null,
        }}
        sparePartState={{
          status: "EMPTY",
          data: {
            summary: { total_net_warehouse_issue: null, date_basis: "transacted_at" },
            monthly_trends: [],
            yearly_trends: [],
            items: [],
          },
          meta: META_WIB,
          errorMessage: null,
        }}
      />
    );
    assert.match(costHtml, /IDR 1\.500\.000,5/);

    const pctHtml = renderToStaticMarkup(
      <AssetOverviewCards
        state={{
          status: "SUCCESS",
          data: {
            summary: {
              total_assets: 1000,
              open_breakdowns: 2,
              overdue_work_orders: 0,
              pm_compliance_pct: 94.5,
            },
          },
          meta: META_WIB,
          errorMessage: null,
        }}
      />
    );
    assert.match(pctHtml, />1\.000<\/span>/);
    assert.match(pctHtml, />94,5<\/span><span[^>]*>%<\/span>/);
  });
});

describe("F. Loading, Empty, Numeric Zero, Unavailable/Null, and Error State Separation", () => {
  it("renders strictly distinct UI states for LOADING, EMPTY (0 records), SUCCESS (numeric 0 / null), and ERROR", () => {
    const loadingOverview: SectionState<DashboardOverviewData> = {
      status: "LOADING",
      data: null,
      meta: null,
      errorMessage: null,
    };
    const loadingHtml = renderToStaticMarkup(
      <>
        <AssetOverviewCards state={loadingOverview} />
        <WorkOrderSummary state={loadingOverview} />
        <ReliabilityKpiPanel
          state={{ status: "LOADING", data: null, meta: null, errorMessage: null }}
        />
        <BreakdownDowntimeCharts
          state={{ status: "LOADING", data: null, meta: null, errorMessage: null }}
        />
        <CostAndSparePartCharts
          costState={{ status: "LOADING", data: null, meta: null, errorMessage: null }}
          sparePartState={{
            status: "LOADING",
            data: null,
            meta: null,
            errorMessage: null,
          }}
        />
      </>
    );
    assert.match(loadingHtml, /animate-pulse/);
    assert.match(loadingHtml, /Memuat\.\.\./);
    assert.doesNotMatch(loadingHtml, /role="alert"/);
    assert.doesNotMatch(loadingHtml, /0 Catatan Aset/);
    assert.doesNotMatch(loadingHtml, /Terkonfirmasi \(0\)/);

    const emptyOverview: SectionState<DashboardOverviewData> = {
      status: "EMPTY",
      data: {
        summary: {
          total_assets: 0,
          open_breakdowns: 0,
          overdue_work_orders: null,
          pm_compliance_pct: null,
        },
        assets_by_status: [],
        work_orders_by_status: [],
      },
      meta: META_WIB,
      errorMessage: null,
    };
    const emptyHtml = renderToStaticMarkup(
      <>
        <AssetOverviewCards state={emptyOverview} />
        <WorkOrderSummary state={emptyOverview} />
        <ReliabilityKpiPanel
          state={{
            status: "EMPTY",
            data: { metrics: [] },
            meta: META_WIB,
            errorMessage: null,
          }}
        />
        <BreakdownDowntimeCharts
          state={{
            status: "EMPTY",
            data: { items: [] },
            meta: META_WIB,
            errorMessage: null,
          }}
        />
        <CostAndSparePartCharts
          costState={{
            status: "EMPTY",
            data: {
              summary: {
                budget_amount: null,
                planned_cost: null,
                unplanned_cost: null,
                breakdown_cost: null,
                currency: "IDR",
              },
              items: [],
            },
            meta: META_WIB,
            errorMessage: null,
          }}
          sparePartState={{
            status: "EMPTY",
            data: {
              summary: {
                total_net_warehouse_issue: null,
                date_basis: "transacted_at",
              },
              monthly_trends: [],
              yearly_trends: [],
              items: [],
            },
            meta: META_WIB,
            errorMessage: null,
          }}
        />
      </>
    );

    // Distinct empty state badges, zero alert banners, and zero loading skeletons
    assert.doesNotMatch(emptyHtml, /role="alert"/);
    assert.doesNotMatch(emptyHtml, /animate-pulse/);
    assert.match(emptyHtml, /0 Catatan Aset/);
    assert.match(emptyHtml, /0 Work Order/);
    assert.match(emptyHtml, /Tidak Ada Definisi KPI Aktif/);
    assert.match(emptyHtml, /0 Laporan Breakdown/);
    assert.match(emptyHtml, /0 Data Periode Biaya/);
    assert.match(emptyHtml, /0 Item Katalog Spare Part/);
    assert.match(emptyHtml, /Belum ada transaksi/);
    // Numeric zero vs null preserved simultaneously in overview cards
    assert.equal(countOccurrences(emptyHtml, "Terkonfirmasi (0)"), 2);
  });
});
