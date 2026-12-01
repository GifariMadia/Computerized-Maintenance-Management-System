package dashboard

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestLivePostgreSQLReadOnlyQueries executes all five Track 2 repository SQL queries
// against a real migrated PostgreSQL 16 database when CMMS_TEST_DATABASE_URL is set.
// It performs strictly read-only queries and never modifies or deletes database rows.
func TestLivePostgreSQLReadOnlyQueries(t *testing.T) {
	dsn := os.Getenv("CMMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CMMS_TEST_DATABASE_URL not set; skipping live PostgreSQL integration test")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("sql.Open pgx failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("db.PingContext failed: %v", err)
	}

	t.Run("overview_empty_and_filtered", func(t *testing.T) {
		resp, err := fetchOverview(ctx, db, DashboardFilter{
			DateFrom: "2026-01-01",
			DateTo:   "2026-12-31",
			Division: "MAINTENANCE",
			WOType:   "PREVENTIVE",
		})
		if err != nil {
			t.Fatalf("fetchOverview failed: %v", err)
		}
		if resp.Summary.TotalAssets == nil || *resp.Summary.TotalAssets != 0 {
			t.Errorf("expected total_assets=0, got %v", resp.Summary.TotalAssets)
		}
		if resp.Summary.OpenBreakdowns == nil || *resp.Summary.OpenBreakdowns != 0 {
			t.Errorf("expected open_breakdowns=0, got %v", resp.Summary.OpenBreakdowns)
		}
		if resp.Summary.OverdueWorkOrders != nil || resp.Summary.PMCompliancePct != nil {
			t.Errorf("expected unapproved overview metrics to remain nil: %+v", resp.Summary)
		}
	})

	t.Run("kpi_seeded_numeric_scan_and_date_boundary", func(t *testing.T) {
		resp, err := fetchKPIDefinitions(ctx, db, DashboardFilter{})
		if err != nil {
			t.Fatalf("fetchKPIDefinitions failed: %v", err)
		}
		if len(resp.Metrics) != 3 {
			t.Fatalf("expected 3 seeded KPI rows, got %d", len(resp.Metrics))
		}
		for _, m := range resp.Metrics {
			if m.Value != nil || m.Status != "DATA_UNAVAILABLE" {
				t.Errorf("KPI %s must stay nil/DATA_UNAVAILABLE: %+v", m.Code, m)
			}
			if m.DefinitionApproved || m.ApprovedBy != nil {
				t.Errorf("seeded KPI %s expected unapproved (approved_by IS NULL): %+v", m.Code, m)
			}
			if m.TargetValue == nil {
				t.Errorf("seeded KPI %s failed pgx NUMERIC scan into target_value", m.Code)
			}
		}

		pastResp, err := fetchKPIDefinitions(ctx, db, DashboardFilter{DateTo: "2025-12-31"})
		if err != nil {
			t.Fatalf("fetchKPIDefinitions past date failed: %v", err)
		}
		if len(pastResp.Metrics) != 0 {
			t.Errorf("expected 0 active KPI definitions before 2026-01-01, got %d", len(pastResp.Metrics))
		}
	})

	t.Run("breakdown_downtime_empty_and_filtered", func(t *testing.T) {
		resp, err := fetchBreakdownDowntime(ctx, db, DashboardFilter{
			DateFrom: "2026-01-01",
			DateTo:   "2026-12-31",
			Division: "MAINTENANCE",
			WOType:   "BREAKDOWN",
		})
		if err != nil {
			t.Fatalf("fetchBreakdownDowntime failed: %v", err)
		}
		if len(resp.Items) != 0 {
			t.Errorf("expected 0 items on empty DB, got %d", len(resp.Items))
		}
	})

	t.Run("costs_make_date_and_empty", func(t *testing.T) {
		resp, err := fetchMaintenanceCosts(ctx, db, DashboardFilter{
			DateFrom: "2026-01-01",
			DateTo:   "2026-12-31",
			Division: "UTILITY",
		})
		if err != nil {
			t.Fatalf("fetchMaintenanceCosts failed: %v", err)
		}
		if resp.Summary == nil || resp.Summary.BudgetAmount != nil || resp.Summary.PlannedCost != nil {
			t.Errorf("expected all-null cost summary on empty DB, got %+v", resp.Summary)
		}
	})

	t.Run("spare_parts_net_warehouse_issue_empty", func(t *testing.T) {
		resp, err := fetchSpareParts(ctx, db, DashboardFilter{
			DateFrom: "2026-01-01",
			DateTo:   "2026-12-31",
			Division: "MAINTENANCE",
		})
		if err != nil {
			t.Fatalf("fetchSpareParts failed: %v", err)
		}
		if resp.Summary == nil || resp.Summary.TotalNetWarehouseIssue != nil || resp.Summary.DateBasis != "transacted_at" {
			t.Errorf("unexpected spare parts summary on empty DB: %+v", resp.Summary)
		}
		if len(resp.MonthlyTrends) != 0 || len(resp.YearlyTrends) != 0 || len(resp.Items) != 0 {
			t.Errorf("expected empty items/trends on empty DB, got %+v", resp)
		}
	})
}
