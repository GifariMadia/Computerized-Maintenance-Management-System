package router_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/config"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/router"
)

func TestHealthReturns503WhenDatabaseDisconnected(t *testing.T) {
	cfg := config.Load()
	h := router.New(cfg, &database.Store{}, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /api/v1/health expected 503 when DB disconnected, got %d", rec.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("GET /api/v1/health invalid JSON: %v", err)
	}
	if ok, _ := body["success"].(bool); ok {
		t.Fatalf("expected success=false on 503 response, got %v", body)
	}
}

func TestModuleEndpointsRespond(t *testing.T) {
	cfg := config.Load()
	h := router.New(cfg, &database.Store{}, nil)

	endpoints := []string{
		"/api/v1/core/divisions",
		"/api/v1/assets",
		"/api/v1/assets/AST-001/machine-card",
	}

	for _, ep := range endpoints {
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200 OK, got %d", ep, rec.Code)
		}

		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("GET %s returned invalid JSON: %v", ep, err)
		}
		if ok, _ := body["success"].(bool); !ok {
			t.Fatalf("GET %s expected success=true, got %v", ep, body)
		}
	}
}

func TestCORSMultiOrigin(t *testing.T) {
	cfg := config.Load()
	cfg.CORSAllowedOrigins = []string{"http://localhost:3000", "http://192.168.10.50:3000"}
	h := router.New(cfg, &database.Store{}, nil)

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/core/divisions", nil)
	req.Header.Set("Origin", "http://192.168.10.50:3000")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for CORS preflight, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://192.168.10.50:3000" {
		t.Fatalf("expected LAN origin echoed, got %q", got)
	}
}

func TestMaintenanceRequiresSessionAndSupervisorRole(t *testing.T) {
	h := router.New(config.Load(), &database.Store{}, nil)
	for _, target := range []string{"/api/v1/breakdowns", "/api/v1/work-orders", "/api/v1/work-orders/example", "/api/v1/spare-parts", "/api/v1/pm-plans", "/api/v1/pm-schedules", "/api/v1/inspections", "/api/v1/inspections/templates", "/api/v1/dashboard/overview", "/api/v1/dashboard/kpi", "/api/v1/dashboard/breakdown-downtime", "/api/v1/dashboard/costs", "/api/v1/dashboard/spare-parts"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("anonymous %s: got %d", target, rec.Code)
		}
	}
	login := func(username string) *http.Cookie {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"identifier":"`+username+`","password":"Password123!"}`))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login %s: %d %s", username, rec.Code, rec.Body.String())
		}
		for _, cookie := range rec.Result().Cookies() {
			if cookie.Name == "cmms_session" {
				return cookie
			}
		}
		t.Fatal("missing session cookie")
		return nil
	}
	technician := login("andi.tek")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/work-orders", nil)
	req.AddCookie(technician)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("authenticated read: %d %s", rec.Code, rec.Body.String())
	}
	for _, action := range []string{"verify", "close"} {
		req = httptest.NewRequest(http.MethodPost, "/api/v1/work-orders/nonexistent/"+action, strings.NewReader(`{"decision":"APPROVE"}`))
		req.AddCookie(technician)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("technician %s: got %d", action, rec.Code)
		}
	}
	supervisor := login("budi.spv")
	req = httptest.NewRequest(http.MethodPost, "/api/v1/work-orders/nonexistent/verify", strings.NewReader(`{"decision":"APPROVE"}`))
	req.AddCookie(supervisor)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("supervisor did not reach verification handler: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(technician)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout: %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/work-orders", nil)
	req.AddCookie(technician)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked session: %d", rec.Code)
	}
}
