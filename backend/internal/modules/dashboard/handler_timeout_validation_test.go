package dashboard

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
)

type ctxAwareQueryFunc func(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error)

type ctxStubState struct {
	mu           sync.Mutex
	onQuery      ctxAwareQueryFunc
	capturedCtxs []context.Context
	queries      []recordedQuery
}

func (s *ctxStubState) handleQuery(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	s.mu.Lock()
	s.capturedCtxs = append(s.capturedCtxs, ctx)
	copied := append([]driver.NamedValue(nil), args...)
	s.queries = append(s.queries, recordedQuery{sql: query, args: copied})
	fn := s.onQuery
	s.mu.Unlock()

	if fn != nil {
		return fn(ctx, query, copied)
	}
	return &stubRows{}, nil
}

func (s *ctxStubState) snapshot() ([]context.Context, []recordedQuery) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctxs := append([]context.Context(nil), s.capturedCtxs...)
	qs := append([]recordedQuery(nil), s.queries...)
	return ctxs, qs
}

type ctxStubConnector struct{ state *ctxStubState }

func (c *ctxStubConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &ctxStubConn{state: c.state}, nil
}
func (c *ctxStubConnector) Driver() driver.Driver { return ctxStubDriver{} }

type ctxStubDriver struct{}

func (ctxStubDriver) Open(string) (driver.Conn, error) { return nil, errors.New("unused") }

type ctxStubConn struct{ state *ctxStubState }

func (c *ctxStubConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *ctxStubConn) Close() error                        { return nil }
func (c *ctxStubConn) Begin() (driver.Tx, error)           { return nil, errors.New("unused") }
func (c *ctxStubConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.state.handleQuery(ctx, query, args)
}

func newCtxStubDB(t *testing.T, onQuery ctxAwareQueryFunc) (*sql.DB, *ctxStubState) {
	t.Helper()
	state := &ctxStubState{onQuery: onQuery}
	db := sql.OpenDB(&ctxStubConnector{state: state})
	t.Cleanup(func() { _ = db.Close() })
	return db, state
}

func emptyRowsForEndpoint(endpoint string, callIdx int) driver.Rows {
	switch endpoint {
	case "/api/v1/dashboard/overview":
		if callIdx == 1 {
			return &stubRows{cols: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}
		}
		return &stubRows{cols: []string{"status", "count"}}
	case "/api/v1/dashboard/kpi":
		return &stubRows{cols: []string{"kpi_code"}}
	case "/api/v1/dashboard/breakdown-downtime":
		return &stubRows{cols: []string{"id"}}
	case "/api/v1/dashboard/costs":
		return &stubRows{cols: []string{"period_label"}}
	case "/api/v1/dashboard/spare-parts":
		if callIdx == 0 {
			return &stubRows{cols: []string{"part_code"}}
		}
		return &stubRows{cols: []string{"period_label"}}
	default:
		return &stubRows{}
	}
}

var allDashboardEndpoints = []string{
	"/api/v1/dashboard/overview",
	"/api/v1/dashboard/kpi",
	"/api/v1/dashboard/breakdown-downtime",
	"/api/v1/dashboard/costs",
	"/api/v1/dashboard/spare-parts",
}

func TestDashboardTimeoutConfigAndContextPropagation(t *testing.T) {
	if DefaultRequestTimeout != 12*time.Second {
		t.Fatalf("expected DefaultRequestTimeout=12s, got %v", DefaultRequestTimeout)
	}

	hDefault := NewHandler(&database.Store{})
	if hDefault.requestTimeout != 12*time.Second {
		t.Fatalf("expected NewHandler requestTimeout=12s, got %v", hDefault.requestTimeout)
	}

	for _, ep := range allDashboardEndpoints {
		t.Run("default_12s_deadline_and_cancel_cleanup_"+ep, func(t *testing.T) {
			callIdx := 0
			db, state := newCtxStubDB(t, func(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
				idx := callIdx
				callIdx++
				return emptyRowsForEndpoint(ep, idx), nil
			})

			mux := http.NewServeMux()
			NewHandler(&database.Store{DB: db}).RegisterRoutes(mux)

			before := time.Now()
			req := httptest.NewRequest(http.MethodGet, ep, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s expected 200, got %d (body=%s)", ep, rec.Code, rec.Body.String())
			}

			ctxs, qs := state.snapshot()
			if len(ctxs) == 0 || len(qs) == 0 {
				t.Fatalf("GET %s expected at least 1 repository query, got 0", ep)
			}

			for i, ctx := range ctxs {
				deadline, ok := ctx.Deadline()
				if !ok {
					t.Errorf("GET %s query[%d] received context without deadline", ep, i)
					continue
				}
				rem := deadline.Sub(before)
				if rem < 11*time.Second || rem > 13*time.Second {
					t.Errorf("GET %s query[%d] deadline delta=%v, want ~12s", ep, i, rem)
				}
				// Handler must call defer cancel() before returning so timers/contexts never leak.
				if !errors.Is(ctx.Err(), context.Canceled) {
					t.Errorf("GET %s query[%d] context not canceled after handler return: err=%v", ep, i, ctx.Err())
				}
			}
		})

		t.Run("shorter_parent_deadline_preserved_"+ep, func(t *testing.T) {
			callIdx := 0
			db, state := newCtxStubDB(t, func(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
				idx := callIdx
				callIdx++
				return emptyRowsForEndpoint(ep, idx), nil
			})

			mux := http.NewServeMux()
			NewHandler(&database.Store{DB: db}).RegisterRoutes(mux)

			parentCtx, parentCancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer parentCancel()
			parentDeadline, _ := parentCtx.Deadline()

			req := httptest.NewRequest(http.MethodGet, ep, nil).WithContext(parentCtx)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s expected 200, got %d", ep, rec.Code)
			}
			ctxs, _ := state.snapshot()
			for i, ctx := range ctxs {
				dl, ok := ctx.Deadline()
				if !ok || dl.After(parentDeadline) {
					t.Errorf("GET %s query[%d] exceeded parent deadline: got=%v parent=%v", ep, i, dl, parentDeadline)
				}
			}
		})
	}
}

func TestDashboardTimeoutReturns504GatewayTimeout(t *testing.T) {
	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(origOut) })

	for _, ep := range allDashboardEndpoints {
		t.Run("deadline_exceeded_returns_504_"+ep, func(t *testing.T) {
			db, state := newCtxStubDB(t, func(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
				<-ctx.Done()
				return nil, fmt.Errorf("pgx query aborted: %w", ctx.Err())
			})

			mux := http.NewServeMux()
			newHandlerWithTimeout(&database.Store{DB: db}, 15*time.Millisecond).RegisterRoutes(mux)

			req := httptest.NewRequest(http.MethodGet, ep, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusGatewayTimeout {
				t.Fatalf("GET %s expected 504 Gateway Timeout, got %d (body=%s)", ep, rec.Code, rec.Body.String())
			}

			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("GET %s invalid JSON timeout response: %v", ep, err)
			}
			if ok, _ := body["success"].(bool); ok {
				t.Errorf("GET %s timeout must have success=false", ep)
			}
			if _, hasData := body["data"]; hasData {
				t.Errorf("GET %s timeout must not return fabricated data payload: %v", ep, body["data"])
			}
			errObj, _ := body["error"].(map[string]any)
			if errObj["code"] != "DASHBOARD_QUERY_TIMEOUT" {
				t.Errorf("GET %s expected error.code=DASHBOARD_QUERY_TIMEOUT, got %v", ep, errObj["code"])
			}
			if strings.Contains(rec.Body.String(), "pgx query aborted") {
				t.Errorf("GET %s leaked internal driver error in timeout body: %s", ep, rec.Body.String())
			}
			metaObj, _ := body["meta"].(map[string]any)
			if ts, _ := metaObj["timestamp_wib"].(string); ts == "" {
				t.Errorf("GET %s timeout response missing meta.timestamp_wib", ep)
			}

			_, qs := state.snapshot()
			if len(qs) != 1 {
				t.Errorf("GET %s expected query execution to stop after first timeout, got %d queries", ep, len(qs))
			}
		})
	}

	t.Run("non_timeout_db_error_remains_500_not_504", func(t *testing.T) {
		db, _ := newCtxStubDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
			return nil, errors.New("pq: connection refused")
		})
		mux := http.NewServeMux()
		NewHandler(&database.Store{DB: db}).RegisterRoutes(mux)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/overview", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500 for non-timeout DB failure, got %d", rec.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode error JSON: %v", err)
		}
		errObj, _ := body["error"].(map[string]any)
		if errObj["code"] != "DASHBOARD_QUERY_FAILED" {
			t.Errorf("expected DASHBOARD_QUERY_FAILED, got %v", errObj["code"])
		}
	})
}

func TestDashboardClientCancellationStopsQueryAndSuppresses200(t *testing.T) {
	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(origOut) })

	for _, ep := range allDashboardEndpoints {
		t.Run("pre_canceled_client_request_"+ep, func(t *testing.T) {
			db, state := newCtxStubDB(t, func(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
				return nil, ctx.Err()
			})
			mux := http.NewServeMux()
			NewHandler(&database.Store{DB: db}).RegisterRoutes(mux)

			clientCtx, cancel := context.WithCancel(context.Background())
			cancel()

			req := httptest.NewRequest(http.MethodGet, ep, nil).WithContext(clientCtx)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Body.Len() != 0 {
				t.Errorf("GET %s pre-canceled client request must not write response body, got %q", ep, rec.Body.String())
			}
			_, qs := state.snapshot()
			if len(qs) != 0 {
				t.Errorf("GET %s expected 0 queries executed when client context is already canceled, got %d", ep, len(qs))
			}
		})

		t.Run("mid_flight_client_cancel_"+ep, func(t *testing.T) {
			clientCtx, cancel := context.WithCancel(context.Background())
			db, state := newCtxStubDB(t, func(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
				cancel()
				<-ctx.Done()
				return nil, ctx.Err()
			})
			mux := http.NewServeMux()
			NewHandler(&database.Store{DB: db}).RegisterRoutes(mux)

			req := httptest.NewRequest(http.MethodGet, ep, nil).WithContext(clientCtx)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Body.Len() != 0 {
				t.Errorf("GET %s mid-flight canceled request must not emit 200 or 504 body, got status=%d body=%q", ep, rec.Code, rec.Body.String())
			}
			_, qs := state.snapshot()
			if len(qs) != 1 {
				t.Errorf("GET %s mid-flight cancel must stop remaining queries, got %d queries", ep, len(qs))
			}
		})
	}

	t.Run("post_query_cancel_suppresses_200_even_when_driver_returns_nil_err", func(t *testing.T) {
		clientCtx, cancel := context.WithCancel(context.Background())
		db, _ := newCtxStubDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
			cancel()
			return &stubRows{cols: []string{"period_label"}}, nil
		})
		mux := http.NewServeMux()
		NewHandler(&database.Store{DB: db}).RegisterRoutes(mux)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/costs", nil).WithContext(clientCtx)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Body.Len() != 0 {
			t.Errorf("expected empty body after client cancellation, got %q", rec.Body.String())
		}
	})
}

func TestDashboardDivisionDefensiveValidation(t *testing.T) {
	validCases := []struct {
		name     string
		rawQuery string
		wantDiv  string
	}{
		{name: "omitted", rawQuery: "", wantDiv: ""},
		{name: "BUILDING", rawQuery: "?division=BUILDING", wantDiv: "BUILDING"},
		{name: "MAINTENANCE", rawQuery: "?division=MAINTENANCE", wantDiv: "MAINTENANCE"},
		{name: "SPARE_PART", rawQuery: "?division=SPARE_PART", wantDiv: "SPARE_PART"},
		{name: "UTILITY", rawQuery: "?division=UTILITY", wantDiv: "UTILITY"},
		{name: "lowercase_building", rawQuery: "?division=building", wantDiv: "BUILDING"},
		{name: "lowercase_maintenance", rawQuery: "?division=maintenance", wantDiv: "MAINTENANCE"},
		{name: "lowercase_spare_part", rawQuery: "?division=spare_part", wantDiv: "SPARE_PART"},
		{name: "lowercase_utility_padded", rawQuery: "?division=%20utility%20", wantDiv: "UTILITY"},
	}

	for _, tc := range validCases {
		t.Run("valid_"+tc.name, func(t *testing.T) {
			db, state := newCtxStubDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
				return &stubRows{cols: []string{"period_label"}}, nil
			})
			mux := http.NewServeMux()
			NewHandler(&database.Store{DB: db}).RegisterRoutes(mux)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/costs"+tc.rawQuery, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for %q, got %d (body=%s)", tc.rawQuery, rec.Code, rec.Body.String())
			}

			_, qs := state.snapshot()
			if len(qs) != 1 {
				t.Fatalf("expected 1 SQL query, got %d", len(qs))
			}
			if tc.wantDiv == "" {
				if strings.Contains(qs[0].sql, "d.code =") || len(qs[0].args) != 0 {
					t.Errorf("omitted division must not filter by d.code; sql=%s args=%+v", qs[0].sql, qs[0].args)
				}
			} else {
				if !strings.Contains(qs[0].sql, "d.code = $1") {
					t.Errorf("expected parameterized d.code = $1, got sql=%s", qs[0].sql)
				}
				if len(qs[0].args) != 1 || qs[0].args[0].Value != tc.wantDiv {
					t.Errorf("expected bound arg %q, got %+v", tc.wantDiv, qs[0].args)
				}
			}
		})
	}

	invalidCases := []struct {
		name     string
		rawQuery string
	}{
		{name: "empty_string", rawQuery: "?division="},
		{name: "whitespace_only", rawQuery: "?division=%20%20%09"},
		{name: "duplicate_division", rawQuery: "?division=MAINTENANCE&division=UTILITY"},
		{name: "unknown_finance", rawQuery: "?division=FINANCE"},
		{name: "unapproved_project", rawQuery: "?division=PROJECT"},
		{name: "unapproved_workshop", rawQuery: "?division=WORKSHOP"},
		{name: "malformed_hyphen", rawQuery: "?division=SPARE-PART"},
		{name: "malformed_csv", rawQuery: "?division=BUILDING,UTILITY"},
		{name: "sqli_boolean_or", rawQuery: "?division=" + url.QueryEscape("MAINTENANCE' OR '1'='1")},
		{name: "sqli_stacked_drop", rawQuery: "?division=" + url.QueryEscape("UTILITY; DROP TABLE assets; --")},
	}

	for _, ep := range allDashboardEndpoints {
		for _, tc := range invalidCases {
			t.Run(ep+"_invalid_"+tc.name, func(t *testing.T) {
				db, state := newCtxStubDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
					return nil, errors.New("invalid division must never reach SQL")
				})
				mux := http.NewServeMux()
				NewHandler(&database.Store{DB: db}).RegisterRoutes(mux)

				req := httptest.NewRequest(http.MethodGet, ep+tc.rawQuery, nil)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)

				if rec.Code != http.StatusBadRequest {
					t.Fatalf("GET %s%s expected 400, got %d (body=%s)", ep, tc.rawQuery, rec.Code, rec.Body.String())
				}

				var body map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatalf("invalid JSON error body: %v", err)
				}
				if ok, _ := body["success"].(bool); ok {
					t.Errorf("expected success=false")
				}
				errObj, _ := body["error"].(map[string]any)
				if errObj["code"] != "INVALID_FILTER" {
					t.Errorf("expected error.code=INVALID_FILTER, got %v", errObj["code"])
				}
				fields, _ := errObj["fields"].(map[string]any)
				if msg, _ := fields["division"].(string); msg == "" {
					t.Errorf("expected error.fields.division message, got %+v", fields)
				}

				_, qs := state.snapshot()
				if len(qs) != 0 {
					t.Errorf("GET %s%s must reject before DB execution, but ran %d SQL queries", ep, tc.rawQuery, len(qs))
				}
			})
		}
	}
}

func TestDashboardZeroAndNullContractRegressionWithTimeoutGuard(t *testing.T) {
	callIdx := 0
	db, _ := newCtxStubDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
		idx := callIdx
		callIdx++
		switch idx {
		case 0:
			return &stubRows{cols: []string{"status", "count"}, rows: [][]driver.Value{{"ACTIVE", int64(5)}}}, nil
		case 1:
			return &stubRows{cols: []string{"count"}, rows: [][]driver.Value{{int64(0)}}}, nil
		default:
			return &stubRows{cols: []string{"status", "count"}, rows: [][]driver.Value{{"OPEN", int64(2)}}}, nil
		}
	})

	mux := http.NewServeMux()
	NewHandler(&database.Store{DB: db}).RegisterRoutes(mux)

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/dashboard/overview?from=2026-08-01&to=2026-08-15&division=maintenance&wo_type=PREVENTIVE&wo_status=OPEN",
		nil,
	)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	if ok, _ := body["success"].(bool); !ok {
		t.Fatalf("expected success=true, got %+v", body)
	}
	summary := body["data"].(map[string]any)["summary"].(map[string]any)
	if summary["total_assets"] != float64(5) {
		t.Errorf("expected total_assets=5, got %v", summary["total_assets"])
	}
	if summary["open_breakdowns"] != float64(0) {
		t.Errorf("expected open_breakdowns=0 (confirmed zero), got %#v", summary["open_breakdowns"])
	}
	if summary["overdue_work_orders"] != nil || summary["pm_compliance_pct"] != nil {
		t.Errorf("expected unapproved fields nil, got %+v", summary)
	}
	meta := body["meta"].(map[string]any)
	if ts, _ := meta["timestamp_wib"].(string); ts == "" {
		t.Errorf("expected meta.timestamp_wib, got %+v", meta)
	}
}

// Keep io imported cleanly if future stub extensions need io.EOF.
var _ = io.EOF
