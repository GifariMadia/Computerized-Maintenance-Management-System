package dashboard

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
)

// Uses connection-local temporary tables only, after verifying the isolated QA target.
func TestScopedDashboardReadsIsolatedPostgres(t *testing.T) {
	dsn, expected := os.Getenv("CMMS_DASHBOARD_QA_DATABASE_URL"), os.Getenv("CMMS_DASHBOARD_QA_TARGET")
	if dsn == "" || expected == "" {
		t.Skip("isolated dashboard QA database not configured")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	var target string
	if err := db.QueryRowContext(ctx, `SELECT current_database() || '|' || current_setting('data_directory')`).Scan(&target); err != nil || target != expected {
		t.Fatalf("unexpected QA database target: %q (%v)", target, err)
	}
	for _, statement := range []string{
		`CREATE TEMP TABLE divisions(id int, code text)`,
		`CREATE TEMP TABLE plants_areas(id int, parent_id int, code text)`,
		`CREATE TEMP TABLE assets(id int, division_id int, area_id int, status text, line_name text, category text)`,
		`CREATE TEMP TABLE breakdown_reports(id int, asset_id int, status text, occurred_at timestamptz)`,
		`CREATE TEMP TABLE work_orders(id int, asset_id int, division_id int, status text, operational_date date, wo_type text, origin_shift text, breakdown_report_id int)`,
		`CREATE TEMP TABLE maintenance_budgets(division_id int, fiscal_year int, fiscal_month int, budget_amount numeric, currency text)`,
		`CREATE TEMP TABLE spare_parts(id int, part_code text, description text, unit text, available_stock numeric, reorder_point numeric, inventory_synced_at timestamptz)`,
		`CREATE TEMP TABLE wo_material_transactions(work_order_id int, spare_part_id int, tx_type text, quantity numeric, transacted_at timestamptz)`,
		`INSERT INTO divisions VALUES (1,'MAINTENANCE'),(2,'UTILITY'),(3,'SPARE_PART')`,
		`INSERT INTO plants_areas VALUES (10,NULL,'QA-PARENT'),(11,10,'QA-CHILD'),(12,NULL,'QA-OTHER'),(20,NULL,'QA-UTILITY')`,
		`INSERT INTO assets VALUES (100,1,11,'ACTIVE',NULL,'Machine'),(101,1,12,'ACTIVE',NULL,'Machine'),(200,2,20,'ACTIVE',NULL,'Utility')`,
		`INSERT INTO breakdown_reports VALUES (1,100,'OPEN','2026-12-01 09:00+07'),(2,101,'OPEN','2026-12-01 09:00+07'),(3,200,'OPEN','2026-12-01 09:00+07')`,
		`INSERT INTO work_orders VALUES (1,100,1,'OPEN','2026-12-01','BREAKDOWN','SHIFT_1',1),(2,101,1,'OPEN','2026-12-01','BREAKDOWN','SHIFT_1',2),(3,200,2,'OPEN','2026-12-01','BREAKDOWN','SHIFT_2',3)`,
		`INSERT INTO maintenance_budgets VALUES (1,2026,12,100,'IDR'),(2,2026,12,200,'IDR')`,
		`INSERT INTO spare_parts VALUES (1,'QA-PART-A','Part A','EA',5,2,NULL),(2,'QA-PART-B','Part B','KG',7,2,'2026-12-01 09:00+07'),(3,'QA-PART-C','Part C','',3,1,NULL)`,
		`INSERT INTO wo_material_transactions VALUES (1,1,'ISSUE',1,'2026-12-01 10:00+07'),(3,2,'ISSUE',2,'2026-12-01 10:00+07'),(3,3,'ISSUE',3,'2026-12-01 10:00+07')`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("temporary fixture: %v", err)
		}
	}
	parent := middleware.ActorScope{DivisionCode: "MAINTENANCE", AreaCode: "QA-PARENT"}
	utility := middleware.ActorScope{DivisionCode: "UTILITY", AreaCode: "QA-UTILITY"}
	filter := DashboardFilter{EnforceScope: true, Scopes: []middleware.ActorScope{parent}}
	overview, err := fetchOverview(ctx, db, filter)
	if err != nil {
		t.Fatal(err)
	}
	if overview.Summary.TotalAssets == nil || *overview.Summary.TotalAssets != 1 || overview.Summary.OpenBreakdowns == nil || *overview.Summary.OpenBreakdowns != 1 || len(overview.WorkOrdersByStatus) != 1 || *overview.WorkOrdersByStatus[0].Count != 1 {
		t.Fatalf("parent scope included another area: %+v", overview)
	}
	filter.Scopes = append(filter.Scopes, utility)
	overview, err = fetchOverview(ctx, db, filter)
	if err != nil || overview.Summary.TotalAssets == nil || *overview.Summary.TotalAssets != 2 {
		t.Fatalf("combined scopes: %+v %v", overview, err)
	}
	mixed, err := fetchSpareParts(ctx, db, filter)
	if err != nil || mixed.Summary.TotalNetWarehouseIssue != nil || mixed.Summary.QuantityNote == "" || len(mixed.MonthlyTrends) != 3 || len(mixed.YearlyTrends) != 3 {
		t.Fatalf("mixed units must remain separate: %+v %v", mixed, err)
	}
	if mixed.MonthlyTrends[0].Unit != nil || mixed.MonthlyTrends[0].NetWarehouseIssue != nil {
		t.Fatalf("unknown units must not be summed: %+v", mixed.MonthlyTrends[0])
	}
	filter.Scopes = []middleware.ActorScope{parent}
	filter.Division = "UTILITY"
	overview, err = fetchOverview(ctx, db, filter)
	if err != nil || overview.Summary.TotalAssets == nil || *overview.Summary.TotalAssets != 0 {
		t.Fatalf("cross-division filter: %+v %v", overview, err)
	}
	filter.Division = ""
	filter.WOStatus = "CLOSED"
	overview, err = fetchOverview(ctx, db, filter)
	if err != nil || overview.Summary.OpenBreakdowns == nil || *overview.Summary.OpenBreakdowns != 0 || len(overview.WorkOrdersByStatus) != 0 {
		t.Fatalf("WO filter mismatch: %+v %v", overview, err)
	}
	filter.WOStatus = ""
	costs, err := fetchMaintenanceCosts(ctx, db, filter)
	if err != nil || costs.Summary.BudgetAmount != nil {
		t.Fatalf("area-limited scope exposed division budget: %+v %v", costs, err)
	}
	parts, err := fetchSpareParts(ctx, db, filter)
	if err != nil || len(parts.Items) != 1 || parts.Items[0].PartCode != "QA-PART-A" || parts.Items[0].CurrentStock != nil {
		t.Fatalf("scoped material: %+v %v", parts, err)
	}
	filter.WOStatus = "CLOSED"
	parts, err = fetchSpareParts(ctx, db, filter)
	if err != nil || len(parts.Items) != 0 {
		t.Fatalf("WO filter ignored: %+v %v", parts, err)
	}
	filter = DashboardFilter{EnforceScope: true, Scopes: []middleware.ActorScope{{DivisionCode: "SPARE_PART"}}}
	overview, err = fetchOverview(ctx, db, filter)
	if err != nil || overview.Summary.SparePartReferenceCount == nil || *overview.Summary.SparePartReferenceCount != 3 {
		t.Fatalf("catalog count: %+v %v", overview, err)
	}
	parts, err = fetchSpareParts(ctx, db, filter)
	if err != nil || len(parts.Items) != 3 || parts.Items[0].CurrentStock != nil || parts.Items[1].CurrentStock == nil || parts.Items[1].InventorySyncedAt == nil {
		t.Fatalf("inventory freshness: %+v %v", parts, err)
	}
	filter = DashboardFilter{EnforceScope: true}
	overview, err = fetchOverview(ctx, db, filter)
	if err != nil || overview.Summary.TotalAssets == nil || *overview.Summary.TotalAssets != 0 {
		t.Fatalf("missing scope must fail closed: %+v %v", overview, err)
	}
}

func TestDashboardDowntimeClipsToSelectedPeriod(t *testing.T) {
	dsn, expected := os.Getenv("CMMS_DASHBOARD_QA_DATABASE_URL"), os.Getenv("CMMS_DASHBOARD_QA_TARGET")
	if dsn == "" || expected == "" {
		t.Skip("isolated dashboard QA database not configured")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	var target string
	if err := db.QueryRowContext(ctx, `SELECT current_database() || '|' || current_setting('data_directory')`).Scan(&target); err != nil || target != expected {
		t.Fatalf("unexpected QA database target: %q (%v)", target, err)
	}
	for _, statement := range []string{
		`CREATE TEMP TABLE divisions(id int, code text)`,
		`CREATE TEMP TABLE assets(id int, name text, asset_code text, division_id int)`,
		`CREATE TEMP TABLE breakdown_reports(id int, asset_id int, occurred_at timestamptz, downtime_started_at timestamptz)`,
		`CREATE TEMP TABLE work_orders(breakdown_report_id int, asset_ready_at timestamptz, origin_shift text)`,
		`INSERT INTO divisions VALUES (1,'MAINTENANCE')`,
		`INSERT INTO assets VALUES (1,'Period boundary','QA-PERIOD',1)`,
		`INSERT INTO breakdown_reports VALUES (1,1,'2026-12-01 23:00+07','2026-12-01 23:00+07'),(2,1,'2026-12-02 23:30+07','2026-12-02 23:30+07'),(3,1,'2026-12-02 00:30+07','2026-12-02 00:30+07')`,
		`INSERT INTO work_orders VALUES (1,'2026-12-02 02:00+07','SHIFT_1'),(2,'2026-12-03 01:00+07','SHIFT_1'),(3,'2026-12-02 01:30+07','SHIFT_1')`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("temporary fixture: %v", err)
		}
	}
	for _, tc := range []struct {
		name      string
		filter    DashboardFilter
		minutes   float64
		incidents int
	}{
		{"one day", DashboardFilter{DateFrom: "2026-12-02", DateTo: "2026-12-02"}, 150, 2},
		{"from only", DashboardFilter{DateFrom: "2026-12-02"}, 210, 2},
		{"to only", DashboardFilter{DateTo: "2026-12-02"}, 210, 3},
		{"all time", DashboardFilter{}, 270, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := fetchBreakdownDowntime(ctx, db, tc.filter)
			if err != nil {
				t.Fatal(err)
			}
			if len(resp.Items) != 1 || resp.Items[0].DowntimeMinutes == nil || *resp.Items[0].DowntimeMinutes != tc.minutes || resp.Items[0].IncidentCount == nil || *resp.Items[0].IncidentCount != tc.incidents {
				t.Fatalf("expected %v minutes and %d new incidents, got %+v", tc.minutes, tc.incidents, resp.Items)
			}
		})
	}
}
