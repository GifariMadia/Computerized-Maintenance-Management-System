package dashboard_test

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/modules/dashboard"
)

func newTestMux() *http.ServeMux {
	mux := http.NewServeMux()
	h := dashboard.NewHandler(&database.Store{})
	h.RegisterRoutes(mux)
	return mux
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON response: %v (body=%s)", err, rec.Body.String())
	}
	return body
}

func TestDashboardNilDBResponses(t *testing.T) {
	mux := newTestMux()

	tests := []struct {
		name    string
		path    string
		checkFn func(t *testing.T, data map[string]any)
	}{
		{
			name: "overview",
			path: "/api/v1/dashboard/overview",
			checkFn: func(t *testing.T, data map[string]any) {
				summary, ok := data["summary"].(map[string]any)
				if !ok {
					t.Fatalf("expected summary object, got %T", data["summary"])
				}
				for _, k := range []string{"total_assets", "open_breakdowns", "overdue_work_orders", "pm_compliance_pct"} {
					if val, exists := summary[k]; !exists || val != nil {
						t.Errorf("summary.%s expected nil, got %v (exists=%v)", k, val, exists)
					}
				}
				if _, ok := data["assets_by_status"].([]any); !ok {
					t.Errorf("expected assets_by_status array, got %T", data["assets_by_status"])
				}
				if _, ok := data["work_orders_by_status"].([]any); !ok {
					t.Errorf("expected work_orders_by_status array, got %T", data["work_orders_by_status"])
				}
			},
		},
		{
			name: "kpi",
			path: "/api/v1/dashboard/kpi",
			checkFn: func(t *testing.T, data map[string]any) {
				metrics, ok := data["metrics"].([]any)
				if !ok || len(metrics) != 3 {
					t.Fatalf("expected 3 seeded KPI metrics, got %v", data["metrics"])
				}
				for _, raw := range metrics {
					m := raw.(map[string]any)
					if m["value"] != nil {
						t.Errorf("KPI %v value expected nil, got %v", m["code"], m["value"])
					}
					if m["status"] != "DATA_UNAVAILABLE" {
						t.Errorf("KPI %v status expected DATA_UNAVAILABLE, got %v", m["code"], m["status"])
					}
					if m["definition_approved"] != false {
						t.Errorf("KPI %v definition_approved expected false, got %v", m["code"], m["definition_approved"])
					}
					if m["approved_by"] != nil {
						t.Errorf("KPI %v approved_by expected nil, got %v", m["code"], m["approved_by"])
					}
				}
			},
		},
		{
			name: "breakdown-downtime",
			path: "/api/v1/dashboard/breakdown-downtime",
			checkFn: func(t *testing.T, data map[string]any) {
				if _, ok := data["items"].([]any); !ok {
					t.Errorf("expected items array, got %T", data["items"])
				}
			},
		},
		{
			name: "costs",
			path: "/api/v1/dashboard/costs",
			checkFn: func(t *testing.T, data map[string]any) {
				summary, ok := data["summary"].(map[string]any)
				if !ok {
					t.Fatalf("expected summary object, got %T", data["summary"])
				}
				for _, k := range []string{"planned_cost", "unplanned_cost", "breakdown_cost", "budget_amount"} {
					if val, exists := summary[k]; !exists || val != nil {
						t.Errorf("summary.%s expected nil, got %v", k, val)
					}
				}
				if _, ok := data["items"].([]any); !ok {
					t.Errorf("expected items array, got %T", data["items"])
				}
			},
		},
		{
			name: "spare-parts",
			path: "/api/v1/dashboard/spare-parts",
			checkFn: func(t *testing.T, data map[string]any) {
				summary, ok := data["summary"].(map[string]any)
				if !ok {
					t.Fatalf("expected summary object, got %T", data["summary"])
				}
				if summary["total_net_warehouse_issue"] != nil {
					t.Errorf("expected total_net_warehouse_issue nil, got %v", summary["total_net_warehouse_issue"])
				}
				if summary["date_basis"] != "transacted_at" {
					t.Errorf("expected date_basis=transacted_at, got %v", summary["date_basis"])
				}
				if _, ok := data["monthly_trends"].([]any); !ok {
					t.Errorf("expected monthly_trends array, got %T", data["monthly_trends"])
				}
				if _, ok := data["yearly_trends"].([]any); !ok {
					t.Errorf("expected yearly_trends array, got %T", data["yearly_trends"])
				}
				if _, ok := data["items"].([]any); !ok {
					t.Errorf("expected items array, got %T", data["items"])
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s expected 200, got %d", tc.path, rec.Code)
			}
			body := decodeBody(t, rec)
			if ok, _ := body["success"].(bool); !ok {
				t.Fatalf("GET %s expected success=true, got %v", tc.path, body)
			}
			data, ok := body["data"].(map[string]any)
			if !ok {
				t.Fatalf("GET %s expected data object, got %T", tc.path, body["data"])
			}
			tc.checkFn(t, data)
		})
	}
}

func TestDashboardFilterValidationAllEndpoints(t *testing.T) {
	mux := newTestMux()

	endpoints := []string{
		"/api/v1/dashboard/overview",
		"/api/v1/dashboard/kpi",
		"/api/v1/dashboard/breakdown-downtime",
		"/api/v1/dashboard/costs",
		"/api/v1/dashboard/spare-parts",
	}

	invalidCases := []struct {
		name          string
		query         string
		expectedField string
	}{
		{"bad from format", "?from=2026/01/01", "from"},
		{"bad to format", "?to=not-a-date", "to"},
		{"from after to", "?from=2026-05-10&to=2026-05-01", "from"},
		{"invalid division", "?division=FINANCE", "division"},
		{"non-canonical PM wo_type rejected at API boundary", "?wo_type=PM", "wo_type"},
		{"invalid wo_status", "?wo_status=UNKNOWN", "wo_status"},
	}

	for _, ep := range endpoints {
		for _, tc := range invalidCases {
			t.Run(ep+"_"+tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, ep+tc.query, nil)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)

				if rec.Code != http.StatusBadRequest {
					t.Fatalf("GET %s%s expected 400, got %d (body=%s)", ep, tc.query, rec.Code, rec.Body.String())
				}
				body := decodeBody(t, rec)
				if ok, _ := body["success"].(bool); ok {
					t.Fatalf("expected success=false, got true")
				}
				errObj, _ := body["error"].(map[string]any)
				if errObj["code"] != "INVALID_FILTER" {
					t.Errorf("expected error.code=INVALID_FILTER, got %v", errObj["code"])
				}
				fields, _ := errObj["fields"].(map[string]any)
				if _, exists := fields[tc.expectedField]; !exists {
					t.Errorf("expected error.fields.%s to be present, got %v", tc.expectedField, fields)
				}
			})
		}

		t.Run(ep+"_valid_canonical_filters", func(t *testing.T) {
			url := ep + "?from=2026-01-01&to=2026-01-31&division=MAINTENANCE&wo_type=PREVENTIVE&wo_status=OPEN&shift=SHIFT_1"
			req := httptest.NewRequest(http.MethodGet, url, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s expected 200, got %d (body=%s)", url, rec.Code, rec.Body.String())
			}
		})
	}
}

type handlerStubResult struct {
	cols []string
	rows [][]driver.Value
	err  error
}

type handlerStubState struct {
	mu      sync.Mutex
	results []handlerStubResult
}

func (s *handlerStubState) next() (driver.Rows, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.results) == 0 {
		return &handlerStubRows{}, nil
	}
	res := s.results[0]
	s.results = s.results[1:]
	if res.err != nil {
		return nil, res.err
	}
	return &handlerStubRows{cols: res.cols, rows: res.rows}, nil
}

type handlerStubConnector struct{ state *handlerStubState }

func (c *handlerStubConnector) Connect(context.Context) (driver.Conn, error) {
	return &handlerStubConn{state: c.state}, nil
}
func (c *handlerStubConnector) Driver() driver.Driver { return handlerStubDriver{} }

type handlerStubDriver struct{}

func (handlerStubDriver) Open(string) (driver.Conn, error) { return nil, errors.New("unused") }

type handlerStubConn struct{ state *handlerStubState }

func (c *handlerStubConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *handlerStubConn) Close() error                        { return nil }
func (c *handlerStubConn) Begin() (driver.Tx, error)           { return nil, errors.New("unused") }
func (c *handlerStubConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return c.state.next()
}

type handlerStubRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *handlerStubRows) Columns() []string { return r.cols }
func (r *handlerStubRows) Close() error      { return nil }
func (r *handlerStubRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func newHandlerStubMux(t *testing.T, results ...handlerStubResult) *http.ServeMux {
	t.Helper()
	db := sql.OpenDB(&handlerStubConnector{state: &handlerStubState{results: results}})
	t.Cleanup(func() { _ = db.Close() })
	mux := http.NewServeMux()
	dashboard.NewHandler(&database.Store{DB: db}).RegisterRoutes(mux)
	return mux
}

func TestDashboardEmptyDBResultsAndRepoErrors(t *testing.T) {
	emptyCases := []struct {
		name    string
		path    string
		results []handlerStubResult
		checkFn func(t *testing.T, data map[string]any)
	}{
		{
			name: "overview_empty",
			path: "/api/v1/dashboard/overview?division=MAINTENANCE&wo_type=PREVENTIVE",
			results: []handlerStubResult{
				{cols: []string{"status", "count"}},
				{cols: []string{"count"}, rows: [][]driver.Value{{int64(0)}}},
				{cols: []string{"status", "count"}},
			},
			checkFn: func(t *testing.T, data map[string]any) {
				summary := data["summary"].(map[string]any)
				if summary["total_assets"] != float64(0) || summary["open_breakdowns"] != float64(0) {
					t.Errorf("expected zero counts for empty DB, got %+v", summary)
				}
				if summary["overdue_work_orders"] != nil || summary["pm_compliance_pct"] != nil {
					t.Errorf("expected unapproved metrics to remain nil, got %+v", summary)
				}
				if len(data["assets_by_status"].([]any)) != 0 || len(data["work_orders_by_status"].([]any)) != 0 {
					t.Errorf("expected empty status slices, got %+v", data)
				}
			},
		},
		{
			name:    "kpi_empty",
			path:    "/api/v1/dashboard/kpi?to=2026-03-31",
			results: []handlerStubResult{{cols: []string{"kpi_code"}}},
			checkFn: func(t *testing.T, data map[string]any) {
				if len(data["metrics"].([]any)) != 0 {
					t.Errorf("expected empty metrics slice, got %v", data["metrics"])
				}
			},
		},
		{
			name:    "breakdown_downtime_empty",
			path:    "/api/v1/dashboard/breakdown-downtime?from=2026-01-01&to=2026-01-31",
			results: []handlerStubResult{{cols: []string{"id"}}},
			checkFn: func(t *testing.T, data map[string]any) {
				if len(data["items"].([]any)) != 0 {
					t.Errorf("expected empty items slice, got %v", data["items"])
				}
			},
		},
		{
			name:    "costs_empty",
			path:    "/api/v1/dashboard/costs?division=UTILITY",
			results: []handlerStubResult{{cols: []string{"period_label"}}},
			checkFn: func(t *testing.T, data map[string]any) {
				summary := data["summary"].(map[string]any)
				for _, k := range []string{"planned_cost", "unplanned_cost", "breakdown_cost", "budget_amount"} {
					if summary[k] != nil {
						t.Errorf("summary.%s expected nil when no rows, got %v", k, summary[k])
					}
				}
				if len(data["items"].([]any)) != 0 {
					t.Errorf("expected empty items slice, got %v", data["items"])
				}
			},
		},
		{
			name: "spare_parts_empty",
			path: "/api/v1/dashboard/spare-parts?division=MAINTENANCE",
			results: []handlerStubResult{
				{cols: []string{"part_code"}},
				{cols: []string{"period_label"}},
			},
			checkFn: func(t *testing.T, data map[string]any) {
				summary := data["summary"].(map[string]any)
				if summary["total_net_warehouse_issue"] != nil {
					t.Errorf("expected total_net_warehouse_issue nil on empty DB, got %v", summary["total_net_warehouse_issue"])
				}
				if len(data["monthly_trends"].([]any)) != 0 || len(data["yearly_trends"].([]any)) != 0 {
					t.Errorf("expected empty trend slices, got %+v", data)
				}
				if len(data["items"].([]any)) != 0 {
					t.Errorf("expected empty items slice, got %v", data["items"])
				}
			},
		},
	}

	for _, tc := range emptyCases {
		t.Run(tc.name, func(t *testing.T) {
			mux := newHandlerStubMux(t, tc.results...)
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d (body=%s)", rec.Code, rec.Body.String())
			}
			body := decodeBody(t, rec)
			if ok, _ := body["success"].(bool); !ok {
				t.Fatalf("expected success=true, got %v", body)
			}
			tc.checkFn(t, body["data"].(map[string]any))
		})
	}

	errorEndpoints := []string{
		"/api/v1/dashboard/overview",
		"/api/v1/dashboard/kpi",
		"/api/v1/dashboard/breakdown-downtime",
		"/api/v1/dashboard/costs",
		"/api/v1/dashboard/spare-parts",
	}

	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(origOut) })

	for _, ep := range errorEndpoints {
		t.Run("repo_error_"+ep, func(t *testing.T) {
			mux := newHandlerStubMux(t, handlerStubResult{err: errors.New("pq: simulated internal SQL failure")})
			req := httptest.NewRequest(http.MethodGet, ep, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("GET %s expected 500, got %d", ep, rec.Code)
			}
			if strings.Contains(rec.Body.String(), "simulated internal SQL failure") {
				t.Fatalf("GET %s leaked internal DB error: %s", ep, rec.Body.String())
			}
			body := decodeBody(t, rec)
			errObj, _ := body["error"].(map[string]any)
			if errObj["code"] != "DASHBOARD_QUERY_FAILED" {
				t.Errorf("GET %s expected DASHBOARD_QUERY_FAILED, got %v", ep, errObj["code"])
			}
		})
	}
	if !strings.Contains(logBuf.String(), "simulated internal SQL failure") {
		t.Errorf("expected server logs to record simulated DB errors, got: %q", logBuf.String())
	}
}
