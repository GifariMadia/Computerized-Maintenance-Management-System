package dashboard

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestBreakdownDowntimeMergesOverlappingIntervals(t *testing.T) {
	dsn := os.Getenv("CMMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CMMS_TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1) // Temporary tables and the query must use the same connection.
	ctx := context.Background()
	for _, stmt := range []string{
		"CREATE TEMP TABLE divisions(id int, code text)",
		"CREATE TEMP TABLE assets(id int, name text, asset_code text, division_id int)",
		"CREATE TEMP TABLE breakdown_reports(id int, asset_id int, downtime_started_at timestamptz)",
		"CREATE TEMP TABLE work_orders(breakdown_report_id int, asset_ready_at timestamptz, origin_shift text)",
		"INSERT INTO divisions VALUES (1, 'MAINTENANCE')",
		`INSERT INTO assets VALUES (1,'Overlap','QA-A',1), (2,'Separated','QA-B',1),
			(3,'Missing end','QA-C',1), (4,'Reversed','QA-D',1), (5,'Zero length','QA-E',1)`,
		`INSERT INTO breakdown_reports VALUES
			(1,1,'2026-12-02 08:00+07'), (2,1,'2026-12-02 08:30+07'),
			(3,2,'2026-12-02 08:00+07'), (4,2,'2026-12-02 09:00+07'),
			(5,3,'2026-12-02 08:00+07'), (6,4,'2026-12-02 08:00+07'), (7,5,'2026-12-02 08:00+07')`,
		`INSERT INTO work_orders VALUES
			(1,'2026-12-02 08:45+07','SHIFT_1'), (1,'2026-12-02 09:00+07','SHIFT_1'),
			(2,'2026-12-02 09:30+07','SHIFT_1'), (3,'2026-12-02 08:30+07','SHIFT_1'),
			(4,'2026-12-02 09:30+07','SHIFT_1'), (5,NULL,'SHIFT_1'),
			(6,'2026-12-02 07:55+07','SHIFT_1'), (7,'2026-12-02 08:00+07','SHIFT_1')`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}

	resp, err := fetchBreakdownDowntime(ctx, db, DashboardFilter{})
	if err != nil {
		t.Fatal(err)
	}
	overlap, separated, zero := 90.0, 60.0, 0.0
	want := map[string]*float64{
		"QA-A": &overlap, "QA-B": &separated, "QA-C": nil, "QA-D": nil, "QA-E": &zero,
	}
	for _, item := range resp.Items {
		code := *item.AssetCode
		expected, ok := want[code]
		if !ok {
			t.Fatalf("unexpected asset: %s", code)
		}
		delete(want, code)
		got := item.DowntimeMinutes
		switch {
		case expected == nil && got != nil:
			t.Errorf("%s: expected unknown downtime", code)
		case expected != nil && (got == nil || *got != *expected):
			t.Errorf("%s: expected %g minutes, got %v", code, *expected, got)
		}
		if code == "QA-A" && (item.IncidentCount == nil || *item.IncidentCount != 2) {
			t.Error("multiple work orders must not duplicate the incident count")
		}
	}
	if len(want) != 0 {
		t.Errorf("missing assets: %v", want)
	}
}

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
