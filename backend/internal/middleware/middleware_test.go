package middleware_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

func TestTokenManagerSignVerifyAndRevoke(t *testing.T) {
	tm := middleware.NewTokenManager("test-secret-key-at-least-32-characters-long")
	actor := middleware.Actor{
		UserID:     "11111111-1111-4111-8111-111111111101",
		EmployeeID: "BT-IT-001",
		Username:   "gifari.it",
		FullName:   "Gifari Madia",
		Email:      "gifari.madia@bintangtoedjoe.com",
		Role:       domain.RoleAdministrator,
		Divisions:  []domain.DivisionCode{domain.DivisionMaintenance, domain.DivisionUtility},
		CanApprove: true,
		CanVerify:  true,
		CanExport:  true,
	}

	tok, jti, exp, err := tm.Sign(actor, 30*time.Minute)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}
	if jti == "" || exp.IsZero() {
		t.Fatalf("expected non-empty jti and expiry")
	}

	verified, err := tm.Verify(tok)
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if verified.UserID != actor.UserID || verified.Role != actor.Role || !verified.CanApprove {
		t.Fatalf("verified actor mismatch: %+v", verified)
	}

	// Tampered signature must fail.
	tampered := tok[:len(tok)-2] + "aa"
	if _, err := tm.Verify(tampered); !errors.Is(err, middleware.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for tampered JWT, got %v", err)
	}

	// Wrong signing secret must fail.
	otherTM := middleware.NewTokenManager("completely-different-secret-key-32-chars")
	if _, err := otherTM.Verify(tok); !errors.Is(err, middleware.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for wrong secret, got %v", err)
	}

	// Revocation must reject the token.
	tm.Revoke(jti, exp)
	if _, err := tm.Verify(tok); !errors.Is(err, middleware.ErrRevokedToken) {
		t.Fatalf("expected ErrRevokedToken after Revoke, got %v", err)
	}
}

func TestAuthenticateBearerAndCookie(t *testing.T) {
	tm := middleware.NewTokenManager("test-secret-key-at-least-32-characters-long")
	tok, _, _, err := tm.Sign(middleware.Actor{
		UserID:   "user-1",
		Username: "budi.spv",
		FullName: "Budi Santoso",
		Role:     domain.RoleSupervisor,
	}, 15*time.Minute)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}

	protected := middleware.Authenticate(tm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := middleware.ActorFromContext(r.Context())
		if !ok {
			t.Fatal("expected actor in context")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(actor.Username))
	}))

	// 1. No credentials -> 401
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/test", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// 2. Bearer header -> 200
	reqBearer := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
	reqBearer.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	protected.ServeHTTP(rec, reqBearer)
	if rec.Code != http.StatusOK || rec.Body.String() != "budi.spv" {
		t.Fatalf("expected 200 with Bearer token, got %d %q", rec.Code, rec.Body.String())
	}

	// 3. HttpOnly cookie -> 200
	reqCookie := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
	reqCookie.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: tok})
	rec = httptest.NewRecorder()
	protected.ServeHTTP(rec, reqCookie)
	if rec.Code != http.StatusOK || rec.Body.String() != "budi.spv" {
		t.Fatalf("expected 200 with session cookie, got %d %q", rec.Code, rec.Body.String())
	}
}

func TestRequireRolesAndScopeAuditAccessDenied(t *testing.T) {
	auditStore := middleware.NewAuditStore(nil, false)
	middleware.SetDefaultAuditRecorder(auditStore)

	techActor := middleware.Actor{
		UserID:   "11111111-1111-4111-8111-111111111103",
		Username: "andi.tek",
		FullName: "Andi Pratama",
		Role:     domain.RoleTechnician,
		Divisions: []domain.DivisionCode{
			domain.DivisionMaintenance,
		},
		Scopes: []middleware.ActorScope{
			{
				DivisionCode: domain.DivisionMaintenance,
				CanApprove:   false,
				CanVerify:    false,
				CanExport:    false,
			},
		},
	}

	// Role rejection -> 403 + ACCESS_DENIED audit event
	roleProtected := middleware.RequireRoles(domain.RoleAdministrator, domain.RoleSupervisor)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/work-orders/WO-1/verify", nil)
	req = req.WithContext(middleware.WithActor(req.Context(), techActor))
	rec := httptest.NewRecorder()
	roleProtected.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on role mismatch, got %d", rec.Code)
	}

	// Scope rejection (requires UTILITY + Verify) -> 403 + ACCESS_DENIED audit event
	scopeProtected := middleware.RequireScope(middleware.ScopeRequirement{
		Division:      domain.DivisionUtility,
		RequireVerify: true,
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/work-orders/WO-2/verify", nil)
	req2 = req2.WithContext(middleware.WithActor(req2.Context(), techActor))
	rec2 := httptest.NewRecorder()
	scopeProtected.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on scope mismatch, got %d", rec2.Code)
	}

	// Matching scope (MAINTENANCE, no verify required) -> 200
	allowedScope := middleware.RequireScope(middleware.ScopeRequirement{
		DivisionQueryParam: "division",
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/assets?division=MAINTENANCE", nil)
	req3 = req3.WithContext(middleware.WithActor(req3.Context(), techActor))
	rec3 := httptest.NewRecorder()
	allowedScope.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 for authorized division scope, got %d", rec3.Code)
	}

	items, total, err := auditStore.ListAudits(context.Background(), middleware.AuditFilter{Action: "ACCESS_DENIED"})
	if err != nil {
		t.Fatalf("ListAudits failed: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("expected 2 ACCESS_DENIED audit records, got total=%d len=%d", total, len(items))
	}
}

func TestAuditStoreRejectsInvalidALCOAAction(t *testing.T) {
	store := middleware.NewAuditStore(nil, false)
	err := store.RecordAudit(context.Background(), middleware.AuditEntry{
		ActorName:  "Tester",
		ActorRole:  "ADMINISTRATOR",
		Action:     "DELETE_EVERYTHING",
		EntityType: "WORK_ORDER",
		EntityID:   "WO-1",
	})
	if err == nil {
		t.Fatal("expected invalid ALCOA action to be rejected")
	}
}

func TestIdempotencyReplayAndConflict(t *testing.T) {
	store := middleware.NewIdempotencyStore(nil)
	callCount := 0
	h := middleware.Idempotency(store)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"created": true, "seq": callCount})
	}))

	// 1st request executes handler.
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/work-orders", bytes.NewBufferString(`{"title":"Check Motor"}`))
	req1.Header.Set("Idempotency-Key", "idem-key-001")
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusCreated || callCount != 1 {
		t.Fatalf("expected 201 and callCount=1, got %d count=%d", rec1.Code, callCount)
	}

	// 2nd identical request replays cached response without executing handler again.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/work-orders", bytes.NewBufferString(`{"title":"Check Motor"}`))
	req2.Header.Set("Idempotency-Key", "idem-key-001")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusCreated || callCount != 1 {
		t.Fatalf("expected replayed 201 and callCount=1, got %d count=%d", rec2.Code, callCount)
	}
	if rec2.Header().Get(middleware.IdempotencyReplayHeader) != "true" {
		t.Fatalf("expected %s=true header", middleware.IdempotencyReplayHeader)
	}
	if rec2.Body.String() != rec1.Body.String() {
		t.Fatalf("replayed body mismatch: %q vs %q", rec2.Body.String(), rec1.Body.String())
	}

	// 3rd request reusing same key with different payload -> 409 IDEMPOTENCY_CONFLICT.
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/work-orders", bytes.NewBufferString(`{"title":"Different Payload"}`))
	req3.Header.Set("Idempotency-Key", "idem-key-001")
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusConflict {
		t.Fatalf("expected 409 on payload conflict, got %d", rec3.Code)
	}

	// Overlong key (>128 chars) -> 400.
	req4 := httptest.NewRequest(http.MethodPost, "/api/v1/work-orders", bytes.NewBufferString(`{}`))
	req4.Header.Set("Idempotency-Key", strings.Repeat("k", 129))
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on overlong key, got %d", rec4.Code)
	}
}
