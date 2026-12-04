package dashboard

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
)

// stubQuery captures a single SQL execution and returns configured rows or an error.
// NOTE: This is a Go stdlib unit-test driver stub, NOT a live PostgreSQL integration test.
type stubResult struct {
	cols []string
	rows [][]driver.Value
	err  error
}

type recordedQuery struct {
	sql  string
	args []driver.NamedValue
}

type stubDriverState struct {
	mu       sync.Mutex
	results  []stubResult
	recorded []recordedQuery
}

func (s *stubDriverState) next(query string, args []driver.NamedValue) (driver.Rows, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := append([]driver.NamedValue(nil), args...)
	s.recorded = append(s.recorded, recordedQuery{sql: query, args: copied})
	if len(s.results) == 0 {
		return &stubRows{}, nil
	}
	res := s.results[0]
	s.results = s.results[1:]
	if res.err != nil {
		return nil, res.err
	}
	return &stubRows{cols: res.cols, rows: res.rows}, nil
}

type stubConnector struct{ state *stubDriverState }

func (c *stubConnector) Connect(context.Context) (driver.Conn, error) {
	return &stubConn{state: c.state}, nil
}
func (c *stubConnector) Driver() driver.Driver { return stubDriver{} }

type stubDriver struct{}

func (stubDriver) Open(string) (driver.Conn, error) { return nil, errors.New("unused") }

type stubConn struct{ state *stubDriverState }

func (c *stubConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *stubConn) Close() error                        { return nil }
func (c *stubConn) Begin() (driver.Tx, error)           { return nil, errors.New("unused") }
func (c *stubConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.state.next(query, args)
}

type stubRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *stubRows) Columns() []string { return r.cols }
func (r *stubRows) Close() error      { return nil }
func (r *stubRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func newStubDB(t *testing.T, results ...stubResult) (*sql.DB, *stubDriverState) {
	t.Helper()
	state := &stubDriverState{results: results}
	db := sql.OpenDB(&stubConnector{state: state})
	t.Cleanup(func() { _ = db.Close() })
	return db, state
}

func TestFetchKPIDefinitionsEffectiveWindowAndApprover(t *testing.T) {
	db, state := newStubDB(t, stubResult{
		cols: []string{
			"kpi_code", "name", "unit", "target_value",
			"warning_threshold", "critical_threshold",
			"version", "effective_from", "definition_approved", "approved_by_label",
		},
		rows: [][]driver.Value{
			{"MTTR", "Mean Time To Repair", "hours", 2.0, 3.0, 4.0, int64(1), "2026-01-01", false, nil},
			{"MTBF", "Mean Time Between Failures", "hours", 168.0, 120.0, 72.0, int64(2), "2026-02-01", true, "Budi Santoso"},
		},
	})

	resp, err := fetchKPIDefinitions(context.Background(), db, DashboardFilter{DateTo: "2026-03-31"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(state.recorded) != 1 {
		t.Fatalf("expected 1 query, got %d", len(state.recorded))
	}
	q := state.recorded[0]
	for _, want := range []string{
		"LEFT JOIN users u ON u.id = k.approved_by",
		"k.effective_from <= $1::date",
		"k.effective_to IS NULL OR k.effective_to >= $1::date",
		"(k.approved_by IS NOT NULL) AS definition_approved",
	} {
		if !strings.Contains(q.sql, want) {
			t.Errorf("SQL missing %q:\n%s", want, q.sql)
		}
	}
	if len(q.args) != 1 || q.args[0].Value != "2026-03-31" {
		t.Errorf("expected arg [2026-03-31], got %+v", q.args)
	}

	if len(resp.Metrics) != 2 {
		t.Fatalf("expected 2 metrics, got %d", len(resp.Metrics))
	}
	if resp.Metrics[0].DefinitionApproved || resp.Metrics[0].ApprovedBy != nil || resp.Metrics[0].Value != nil {
		t.Errorf("unapproved MTTR mismatch: %+v", resp.Metrics[0])
	}
	if !resp.Metrics[1].DefinitionApproved || resp.Metrics[1].ApprovedBy == nil || *resp.Metrics[1].ApprovedBy != "Budi Santoso" {
		t.Errorf("approved MTBF mismatch: %+v", resp.Metrics[1])
	}
	if resp.Metrics[1].Value != nil || resp.Metrics[1].Status != "DATA_UNAVAILABLE" {
		t.Errorf("KPI value must remain nil/DATA_UNAVAILABLE until approved formulas implemented: %+v", resp.Metrics[1])
	}
}

func TestFetchBreakdownDowntimePreAggregationAndGuards(t *testing.T) {
	db, state := newStubDB(t, stubResult{
		cols: []string{"id", "name", "asset_code", "division", "origin_shift", "incident_count", "downtime_minutes"},
		rows: [][]driver.Value{
			{"uuid-1:SHIFT_1", "Mixer A", "AST-001", "MAINTENANCE", "SHIFT_1", int64(2), 45.5},
			{"uuid-1:SHIFT_2", "Mixer A", "AST-001", "MAINTENANCE", "SHIFT_2", int64(1), nil},
		},
	})

	resp, err := fetchBreakdownDowntime(context.Background(), db, DashboardFilter{
		Division: "MAINTENANCE",
		WOType:   "PREVENTIVE",
		DateFrom: "2026-01-01",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	q := state.recorded[0]
	for _, want := range []string{
		"a.id::text || ':' || COALESCE(wo_agg.origin_shift, 'UNASSIGNED') AS id",
		"COUNT(DISTINCT br.id)",
		"wo_agg.asset_ready_at >= br.downtime_started_at",
		"BOOL_AND(",
		"GROUP BY wo.breakdown_report_id",
		"JOIN (",
	} {
		if !strings.Contains(q.sql, want) {
			t.Errorf("SQL missing %q:\n%s", want, q.sql)
		}
	}
	// Verify CANCELLED is NOT silently filtered (deferred per approval gate).
	if strings.Contains(q.sql, "CANCELLED") {
		t.Errorf("SQL must not invent CANCELLED exclusion rule without confirmation:\n%s", q.sql)
	}
	if len(q.args) != 3 || q.args[0].Value != "PREVENTIVE" || q.args[1].Value != "MAINTENANCE" || q.args[2].Value != "2026-01-01" {
		t.Errorf("unexpected bound args: %+v", q.args)
	}
	if len(resp.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(resp.Items))
	}
	if resp.Items[0].ID == resp.Items[1].ID {
		t.Errorf("expected unique composite IDs across shifts, both got %q", resp.Items[0].ID)
	}
	if resp.Items[0].DowntimeMinutes == nil || *resp.Items[0].DowntimeMinutes != 45.5 {
		t.Errorf("expected 45.5 downtime minutes, got %v", resp.Items[0].DowntimeMinutes)
	}
	if resp.Items[1].DowntimeMinutes != nil {
		t.Errorf("expected nil downtime for incomplete group, got %v", *resp.Items[1].DowntimeMinutes)
	}
}

func TestFetchSparePartsIssueAndReturnAccounting(t *testing.T) {
	db, state := newStubDB(t,
		stubResult{
			cols: []string{"part_code", "description", "unit", "available_stock", "reorder_point", "inventory_synced_at", "net_warehouse_issue_qty"},
			rows: [][]driver.Value{
				{"SP-001", "Bearing 6205", "pcs", 10.0, 5.0, nil, 3.0},
			},
		},
		stubResult{
			cols: []string{"period_label", "net_warehouse_issue", "unit"},
			rows: [][]driver.Value{
				{"2026-02", -2.0, "EA"},
				{"2026-01", 5.0, "EA"},
				{"2025-12", 4.0, "EA"},
			},
		},
	)

	resp, err := fetchSpareParts(context.Background(), db, DashboardFilter{Division: "MAINTENANCE"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(state.recorded) != 2 {
		t.Fatalf("expected 2 queries (items + monthly trends), got %d", len(state.recorded))
	}
	q := state.recorded[0]
	for _, want := range []string{
		"mt.tx_type IN ('ISSUE', 'RETURN')",
		"WHEN mt.tx_type = 'ISSUE' THEN mt.quantity",
		"WHEN mt.tx_type = 'RETURN' THEN -mt.quantity",
		"AS net_warehouse_issue_qty",
		"JOIN (",
	} {
		if !strings.Contains(q.sql, want) {
			t.Errorf("item SQL missing %q:\n%s", want, q.sql)
		}
	}
	if strings.Contains(strings.ToLower(q.sql), "reconciled") {
		t.Errorf("SQL must not filter out unreconciled ISSUE/RETURN transactions:\n%s", q.sql)
	}
	trendQ := state.recorded[1]
	for _, want := range []string{
		"mt.transacted_at AT TIME ZONE 'Asia/Jakarta'",
		"YYYY-MM",
		"mt.tx_type IN ('ISSUE', 'RETURN')",
	} {
		if !strings.Contains(trendQ.sql, want) {
			t.Errorf("trend SQL missing %q:\n%s", want, trendQ.sql)
		}
	}
	if strings.Contains(strings.ToLower(trendQ.sql), "reconciled") {
		t.Errorf("trend SQL must not filter on reconciled:\n%s", trendQ.sql)
	}
	if len(resp.Items) != 1 || resp.Items[0].NetWarehouseIssueQty == nil || *resp.Items[0].NetWarehouseIssueQty != 3.0 {
		t.Errorf("unexpected spare part items: %+v", resp.Items)
	}
	if resp.Summary == nil || resp.Summary.TotalNetWarehouseIssue == nil || *resp.Summary.TotalNetWarehouseIssue != 7.0 || resp.Summary.DateBasis != "transacted_at" {
		t.Errorf("unexpected spare part summary: %+v", resp.Summary)
	}
	if len(resp.MonthlyTrends) != 3 || len(resp.YearlyTrends) != 2 {
		t.Errorf("expected 3 monthly and 2 yearly trends, got %d / %d", len(resp.MonthlyTrends), len(resp.YearlyTrends))
	}
	if resp.YearlyTrends[0].PeriodLabel != "2026" || *resp.YearlyTrends[0].NetWarehouseIssue != 3.0 {
		t.Errorf("expected 2026 yearly net warehouse issue = 3.0, got %+v", resp.YearlyTrends[0])
	}
	if resp.YearlyTrends[1].PeriodLabel != "2025" || *resp.YearlyTrends[1].NetWarehouseIssue != 4.0 {
		t.Errorf("expected 2025 yearly net warehouse issue = 4.0, got %+v", resp.YearlyTrends[1])
	}
}

func TestHandlerLogsDBErrorsWithoutLeakingDetails(t *testing.T) {
	db, _ := newStubDB(t, stubResult{err: errors.New("pq: secret internal detail")})
	h := NewHandler(&database.Store{DB: db})

	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(origOut) })

	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/kpi", nil)
	rec := httptest.NewRecorder()
	h.KPI(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret internal detail") {
		t.Fatalf("HTTP response leaked raw DB error: %s", rec.Body.String())
	}
	if !strings.Contains(logBuf.String(), "[CMMS-API] dashboard kpi query failed: pq: secret internal detail") {
		t.Errorf("expected server log with [CMMS-API] prefix and underlying error, got: %q", logBuf.String())
	}
}

func TestHandlerContextCanceledDoesNotWrite500(t *testing.T) {
	db, _ := newStubDB(t, stubResult{err: context.Canceled})
	h := NewHandler(&database.Store{DB: db})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/overview", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.Overview(rec, req)

	if rec.Body.Len() != 0 {
		t.Errorf("expected empty body on canceled request, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDashboardSQLOptimizationsJoinPruningAndSargableWIB(t *testing.T) {
	db, state := newStubDB(t,
		stubResult{cols: []string{"part_code", "description", "unit", "available_stock", "reorder_point", "inventory_synced_at", "net_warehouse_issue_qty"}},
		stubResult{cols: []string{"period_label", "net_warehouse_issue", "unit"}},
	)

	_, err := fetchSpareParts(context.Background(), db, DashboardFilter{
		DateFrom: "2026-08-01",
		DateTo:   "2026-08-31",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(state.recorded) != 2 {
		t.Fatalf("expected 2 queries, got %d", len(state.recorded))
	}
	for idx, q := range state.recorded {
		if strings.Contains(q.sql, "JOIN work_orders") || strings.Contains(q.sql, "JOIN divisions") {
			t.Errorf("query %d should prune work_orders/divisions joins when Division is empty:\n%s", idx, q.sql)
		}
		if !strings.Contains(q.sql, "mt.transacted_at >= ($1::date::timestamp AT TIME ZONE 'Asia/Jakarta')") {
			t.Errorf("query %d missing SARGable WIB lower bound:\n%s", idx, q.sql)
		}
		if !strings.Contains(q.sql, "mt.transacted_at < (($2::date + INTERVAL '1 day')::timestamp AT TIME ZONE 'Asia/Jakarta')") {
			t.Errorf("query %d missing SARGable WIB upper bound:\n%s", idx, q.sql)
		}
	}
	if !strings.Contains(state.recorded[1].sql, "date_trunc('month', mt.transacted_at AT TIME ZONE 'Asia/Jakarta')") {
		t.Errorf("trend query should group by native date_trunc('month', ...):\n%s", state.recorded[1].sql)
	}
}
