package core

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/config"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
)

type envelopeResp struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code              string            `json:"code"`
		Message           string            `json:"message"`
		Fields            map[string]string `json:"fields"`
		RemainingAttempts *int              `json:"remaining_attempts"`
		LockedUntil       string            `json:"locked_until"`
		LockoutMinutes    *int              `json:"lockout_minutes"`
	} `json:"error"`
	Meta struct {
		TimestampWIB string `json:"timestamp_wib"`
	} `json:"meta"`
}

func newTestCoreMux(t *testing.T) (*Handler, *http.ServeMux) {
	t.Helper()
	cfg := config.Load()
	cfg.JWTSecret = "unit-test-jwt-secret-key-32-chars-minimum"
	cfg.MaxFailedLoginAttempt = 3
	cfg.LockoutDuration = 15 * time.Minute
	cfg.SessionTimeout = 60 * time.Minute
	cfg.CORSAllowedOrigins = []string{"http://localhost:3000"}
	cfg.OAuthDefaultRedirectBase = "http://localhost:3000"

	h := newHandlerWithConfig(cfg, nil, nil)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	return h, mux
}

func doJSONRequest(t *testing.T, mux *http.ServeMux, method, target string, body any, headers map[string]string, cookies ...*http.Cookie) (*httptest.ResponseRecorder, envelopeResp) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request body: %v", err)
		}
	}
	req := httptest.NewRequest(method, target, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	var env envelopeResp
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s %s invalid JSON (%d): %v | raw=%s", method, target, rec.Code, err, rec.Body.String())
	}
	return rec, env
}

func loginAs(t *testing.T, mux *http.ServeMux, identifier, password string) (LoginResponse, *http.Cookie) {
	t.Helper()
	rec, env := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/login", LoginRequest{
		Identifier: identifier,
		Password:   password,
	}, nil)
	if rec.Code != http.StatusOK || !env.Success {
		t.Fatalf("loginAs(%s) failed: status=%d body=%s", identifier, rec.Code, rec.Body.String())
	}
	var data LoginResponse
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	var sessionCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == middleware.SessionCookieName {
			sessionCookie = c
			break
		}
	}
	return data, sessionCookie
}

func TestLoginMeAndLogoutFlow(t *testing.T) {
	_, mux := newTestCoreMux(t)

	// Login by username, employee_id, and email must all succeed.
	for _, id := range []string{"gifari.it", "BT-MTC-002", "andi.pratama@bintangtoedjoe.com"} {
		loginData, cookie := loginAs(t, mux, id, "Password123!")
		if loginData.AccessToken == "" || loginData.TokenType != "Bearer" {
			t.Fatalf("expected Bearer token for %s, got %+v", id, loginData)
		}
		if loginData.SessionTimeoutMinutes != 60 || loginData.ExpiresAt == "" {
			t.Fatalf("expected session metadata for %s, got %+v", id, loginData)
		}
		if cookie == nil || !cookie.HttpOnly || cookie.Value == "" {
			t.Fatalf("expected HttpOnly session cookie for %s", id)
		}

		// GET /api/v1/auth/me with Bearer token
		recMe, envMe := doJSONRequest(t, mux, http.MethodGet, "/api/v1/auth/me", nil, map[string]string{
			"Authorization": "Bearer " + loginData.AccessToken,
		})
		if recMe.Code != http.StatusOK || !envMe.Success {
			t.Fatalf("GET /auth/me with Bearer failed for %s: %d %s", id, recMe.Code, recMe.Body.String())
		}

		// GET /api/v1/auth/me with HttpOnly cookie
		recCookieMe, _ := doJSONRequest(t, mux, http.MethodGet, "/api/v1/auth/me", nil, nil, cookie)
		if recCookieMe.Code != http.StatusOK {
			t.Fatalf("GET /auth/me with cookie failed for %s: %d", id, recCookieMe.Code)
		}
	}

	// Logout revokes token and clears cookie.
	adminLogin, cookie := loginAs(t, mux, "gifari.it", "Password123!")
	recOut, envOut := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/logout", nil, map[string]string{
		"Authorization": "Bearer " + adminLogin.AccessToken,
	}, cookie)
	if recOut.Code != http.StatusOK || !envOut.Success {
		t.Fatalf("POST /auth/logout failed: %d %s", recOut.Code, recOut.Body.String())
	}

	var clearedCookie *http.Cookie
	for _, c := range recOut.Result().Cookies() {
		if c.Name == middleware.SessionCookieName {
			clearedCookie = c
			break
		}
	}
	if clearedCookie == nil || clearedCookie.MaxAge >= 0 {
		t.Fatalf("expected session cookie cleared with MaxAge<0, got %+v", clearedCookie)
	}

	// Reusing revoked token must return 401 SESSION_REVOKED.
	recAfter, envAfter := doJSONRequest(t, mux, http.MethodGet, "/api/v1/auth/me", nil, map[string]string{
		"Authorization": "Bearer " + adminLogin.AccessToken,
	})
	if recAfter.Code != http.StatusUnauthorized || envAfter.Error == nil || envAfter.Error.Code != "SESSION_REVOKED" {
		t.Fatalf("expected 401 SESSION_REVOKED after logout, got %d %+v", recAfter.Code, envAfter.Error)
	}
}

func TestLoginInvalidCredentialsLockoutAndInactive(t *testing.T) {
	h, mux := newTestCoreMux(t)
	baseNow := time.Date(2026, 11, 30, 10, 0, 0, 0, wibLocation())
	currentNow := baseNow
	h.now = func() time.Time { return currentNow }

	// 1st failed attempt -> 401 INVALID_CREDENTIALS, remaining_attempts = 2
	rec1, env1 := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/login", LoginRequest{
		Identifier: "andi.tek",
		Password:   "wrong-1",
	}, nil)
	if rec1.Code != http.StatusUnauthorized || env1.Error == nil || env1.Error.Code != "INVALID_CREDENTIALS" {
		t.Fatalf("attempt 1 expected 401 INVALID_CREDENTIALS, got %d %+v", rec1.Code, env1.Error)
	}
	if env1.Error.RemainingAttempts == nil || *env1.Error.RemainingAttempts != 2 {
		t.Fatalf("attempt 1 expected remaining_attempts=2, got %+v", env1.Error.RemainingAttempts)
	}

	// 2nd failed attempt -> 401 INVALID_CREDENTIALS, remaining_attempts = 1
	rec2, env2 := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/login", LoginRequest{
		Identifier: "andi.tek",
		Password:   "wrong-2",
	}, nil)
	if rec2.Code != http.StatusUnauthorized || env2.Error == nil || env2.Error.RemainingAttempts == nil || *env2.Error.RemainingAttempts != 1 {
		t.Fatalf("attempt 2 expected 401 remaining_attempts=1, got %d %+v", rec2.Code, env2.Error)
	}

	// 3rd failed attempt -> 423 ACCOUNT_LOCKED with locked_until & lockout_minutes=15
	rec3, env3 := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/login", LoginRequest{
		Identifier: "andi.tek",
		Password:   "wrong-3",
	}, nil)
	if rec3.Code != http.StatusLocked || env3.Error == nil || env3.Error.Code != "ACCOUNT_LOCKED" {
		t.Fatalf("attempt 3 expected 423 ACCOUNT_LOCKED, got %d %+v", rec3.Code, env3.Error)
	}
	if env3.Error.LockedUntil == "" || env3.Error.LockoutMinutes == nil || *env3.Error.LockoutMinutes != 15 {
		t.Fatalf("expected locked_until and lockout_minutes=15, got %+v", env3.Error)
	}

	// Even with correct password while still locked -> 423 ACCOUNT_LOCKED
	rec4, env4 := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/login", LoginRequest{
		Identifier: "andi.tek",
		Password:   "Password123!",
	}, nil)
	if rec4.Code != http.StatusLocked || env4.Error == nil || env4.Error.Code != "ACCOUNT_LOCKED" {
		t.Fatalf("expected 423 while locked even with valid password, got %d %+v", rec4.Code, env4.Error)
	}

	// Advance clock past 15-minute lockout -> login succeeds again!
	currentNow = baseNow.Add(16 * time.Minute)
	rec5, env5 := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/login", LoginRequest{
		Identifier: "andi.tek",
		Password:   "Password123!",
	}, nil)
	if rec5.Code != http.StatusOK || !env5.Success {
		t.Fatalf("expected login success after lockout expiry, got %d %s", rec5.Code, rec5.Body.String())
	}

	// Inactive user -> 403 ACCOUNT_INACTIVE
	recInactive, envInactive := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/login", LoginRequest{
		Identifier: "agus.nonaktif",
		Password:   "Password123!",
	}, nil)
	if recInactive.Code != http.StatusForbidden || envInactive.Error == nil || envInactive.Error.Code != "ACCOUNT_INACTIVE" {
		t.Fatalf("expected 403 ACCOUNT_INACTIVE, got %d %+v", recInactive.Code, envInactive.Error)
	}

	// Verify login logs recorded failures and successes (using Admin session).
	adminLogin, _ := loginAs(t, mux, "gifari.it", "Password123!")
	recLogs, envLogs := doJSONRequest(t, mux, http.MethodGet, "/api/v1/auth/login-logs?search=andi.tek", nil, map[string]string{
		"Authorization": "Bearer " + adminLogin.AccessToken,
	})
	if recLogs.Code != http.StatusOK || !envLogs.Success {
		t.Fatalf("GET /auth/login-logs failed: %d %s", recLogs.Code, recLogs.Body.String())
	}
	var logPayload struct {
		Items  []LoginLogItem    `json:"items"`
		Total  int               `json:"total"`
		Policy AuthPolicySummary `json:"policy"`
	}
	if err := json.Unmarshal(envLogs.Data, &logPayload); err != nil {
		t.Fatalf("decode login-logs: %v", err)
	}
	if logPayload.Total < 5 || logPayload.Policy.LockoutMinutes != 15 || logPayload.Policy.MaxFailedAttempts != 3 {
		t.Fatalf("unexpected login-logs payload: total=%d policy=%+v", logPayload.Total, logPayload.Policy)
	}
}

func TestOAuthPKCEStateAndCallbackSecurity(t *testing.T) {
	_, mux := newTestCoreMux(t)

	// 1. List providers
	recProv, envProv := doJSONRequest(t, mux, http.MethodGet, "/api/v1/auth/oauth/providers", nil, nil)
	if recProv.Code != http.StatusOK || !envProv.Success {
		t.Fatalf("GET /auth/oauth/providers failed: %d", recProv.Code)
	}
	var provData struct {
		Providers []OAuthProviderInfo `json:"providers"`
	}
	if err := json.Unmarshal(envProv.Data, &provData); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(provData.Providers) < 3 {
		t.Fatalf("expected >=3 providers, got %d", len(provData.Providers))
	}

	// 2. Disabled provider rejected
	recDisabled, envDisabled := doJSONRequest(t, mux, http.MethodGet, "/api/v1/auth/oauth/corporate_oidc/start", nil, nil)
	if recDisabled.Code != http.StatusBadRequest || envDisabled.Error.Code != "OAUTH_PROVIDER_DISABLED" {
		t.Fatalf("expected 400 OAUTH_PROVIDER_DISABLED, got %d %+v", recDisabled.Code, envDisabled.Error)
	}

	// 3. Open-redirect attempts rejected
	for _, badRedirect := range []string{"https://evil.example/phish", "//evil.example/phish", "javascript:alert(1)"} {
		target := "/api/v1/auth/oauth/entra_id/start?redirect_uri=" + url.QueryEscape(badRedirect)
		recBad, envBad := doJSONRequest(t, mux, http.MethodGet, target, nil, nil)
		if recBad.Code != http.StatusBadRequest || envBad.Error.Code != "INVALID_REDIRECT_URI" {
			t.Fatalf("expected 400 INVALID_REDIRECT_URI for %q, got %d %+v", badRedirect, recBad.Code, envBad.Error)
		}
	}

	// 4. Start valid OAuth flow with safe relative redirect_uri
	recStart, envStart := doJSONRequest(t, mux, http.MethodGet, "/api/v1/auth/oauth/entra_id/start?redirect_uri=%2Fadmin", nil, nil)
	if recStart.Code != http.StatusOK || !envStart.Success {
		t.Fatalf("GET /auth/oauth/entra_id/start failed: %d %s", recStart.Code, recStart.Body.String())
	}
	var startResp OAuthStartResponse
	if err := json.Unmarshal(envStart.Data, &startResp); err != nil {
		t.Fatalf("decode start response: %v", err)
	}
	if startResp.State == "" || startResp.CodeChallenge == "" || startResp.CodeChallengeMethod != "S256" || !strings.Contains(startResp.AuthorizationURL, "code_challenge=") {
		t.Fatalf("unexpected OAuth start response: %+v", startResp)
	}

	// 5. Wrong provider with valid state fails
	recWrongProv, envWrongProv := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/oauth/google_workspace/callback", OAuthCallbackRequest{
		State: startResp.State,
		Code:  "pilot-code-admin",
	}, nil)
	if recWrongProv.Code != http.StatusBadRequest || envWrongProv.Error.Code != "INVALID_OAUTH_STATE" {
		t.Fatalf("expected 400 INVALID_OAUTH_STATE on wrong provider, got %d %+v", recWrongProv.Code, envWrongProv.Error)
	}

	// 6. Start fresh state and test invalid PKCE verifier rejection
	recStart2, envStart2 := doJSONRequest(t, mux, http.MethodGet, "/api/v1/auth/oauth/entra_id/start", nil, nil)
	var startResp2 OAuthStartResponse
	_ = json.Unmarshal(envStart2.Data, &startResp2)
	if recStart2.Code != http.StatusOK {
		t.Fatalf("second start failed: %d", recStart2.Code)
	}
	recBadPKCE, envBadPKCE := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/oauth/entra_id/callback", OAuthCallbackRequest{
		State:        startResp2.State,
		Code:         "pilot-code-admin",
		CodeVerifier: "tampered-wrong-pkce-verifier",
	}, nil)
	if recBadPKCE.Code != http.StatusBadRequest || envBadPKCE.Error.Code != "INVALID_PKCE_VERIFIER" {
		t.Fatalf("expected 400 INVALID_PKCE_VERIFIER, got %d %+v", recBadPKCE.Code, envBadPKCE.Error)
	}

	// 7. Full valid OAuth callback -> issues JWT + cookie + logs audit trail
	recStart3, envStart3 := doJSONRequest(t, mux, http.MethodGet, "/api/v1/auth/oauth/entra_id/start", nil, nil)
	var startResp3 OAuthStartResponse
	_ = json.Unmarshal(envStart3.Data, &startResp3)
	if recStart3.Code != http.StatusOK {
		t.Fatalf("third start failed: %d", recStart3.Code)
	}

	recCB, envCB := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/oauth/entra_id/callback", OAuthCallbackRequest{
		State: startResp3.State,
		Code:  "pilot-code-admin",
	}, nil)
	if recCB.Code != http.StatusOK || !envCB.Success {
		t.Fatalf("valid OAuth callback failed: %d %s", recCB.Code, recCB.Body.String())
	}
	var cbData LoginResponse
	if err := json.Unmarshal(envCB.Data, &cbData); err != nil {
		t.Fatalf("decode callback login data: %v", err)
	}
	if cbData.AccessToken == "" || cbData.Provider != "entra_id" || cbData.AuthMethod != "oauth2" || cbData.User.Username != "gifari.it" {
		t.Fatalf("unexpected callback session data: %+v", cbData)
	}

	// 8. Replaying consumed state must fail (single-use)
	recReplay, envReplay := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/oauth/entra_id/callback", OAuthCallbackRequest{
		State: startResp3.State,
		Code:  "pilot-code-admin",
	}, nil)
	if recReplay.Code != http.StatusBadRequest || envReplay.Error.Code != "INVALID_OAUTH_STATE" {
		t.Fatalf("expected 400 INVALID_OAUTH_STATE on state replay, got %d %+v", recReplay.Code, envReplay.Error)
	}

	// 9. Verify OAUTH_SESSION audit trail was recorded
	recAudit, envAudit := doJSONRequest(t, mux, http.MethodGet, "/api/v1/core/audit-trails?entity_type=OAUTH_SESSION", nil, map[string]string{
		"Authorization": "Bearer " + cbData.AccessToken,
	})
	if recAudit.Code != http.StatusOK || !envAudit.Success {
		t.Fatalf("GET /core/audit-trails failed: %d", recAudit.Code)
	}
	var auditResp struct {
		Immutable bool                    `json:"immutable"`
		Items     []middleware.AuditEntry `json:"items"`
		Total     int                     `json:"total"`
	}
	_ = json.Unmarshal(envAudit.Data, &auditResp)
	if !auditResp.Immutable || auditResp.Total < 1 {
		t.Fatalf("expected immutable OAUTH_SESSION audit entry, got %+v", auditResp)
	}

	// 10. Client-initiated PKCE S256 requires matching code_verifier on callback
	clientVerifier := "client-generated-pkce-verifier-with-sufficient-entropy-123456"
	clientChallenge := computePKCES256(clientVerifier)
	recPKCEStart, envPKCEStart := doJSONRequest(t, mux, http.MethodGet, "/api/v1/auth/oauth/google_workspace/start?code_challenge="+url.QueryEscape(clientChallenge), nil, nil)
	if recPKCEStart.Code != http.StatusOK {
		t.Fatalf("client PKCE start failed: %d %s", recPKCEStart.Code, recPKCEStart.Body.String())
	}
	var pkceStart OAuthStartResponse
	_ = json.Unmarshal(envPKCEStart.Data, &pkceStart)
	recPKCECB, envPKCECB := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/oauth/google_workspace/callback", OAuthCallbackRequest{
		State:        pkceStart.State,
		Code:         "pilot-code-supervisor",
		CodeVerifier: clientVerifier,
	}, nil)
	if recPKCECB.Code != http.StatusOK || !envPKCECB.Success {
		t.Fatalf("client PKCE callback with valid verifier failed: %d %s", recPKCECB.Code, recPKCECB.Body.String())
	}

	// 11. Unprovisioned OAuth email rejected with 403 OAUTH_USER_NOT_PROVISIONED
	recUnprovStart, envUnprovStart := doJSONRequest(t, mux, http.MethodGet, "/api/v1/auth/oauth/entra_id/start", nil, nil)
	var unprovStart OAuthStartResponse
	_ = json.Unmarshal(envUnprovStart.Data, &unprovStart)
	if recUnprovStart.Code != http.StatusOK {
		t.Fatalf("unprovisioned start failed: %d", recUnprovStart.Code)
	}
	recUnprovCB, envUnprovCB := doJSONRequest(t, mux, http.MethodPost, "/api/v1/auth/oauth/entra_id/callback", OAuthCallbackRequest{
		State: unprovStart.State,
		Code:  "pilot-email:unknown.person@external.example",
	}, nil)
	if recUnprovCB.Code != http.StatusForbidden || envUnprovCB.Error.Code != "OAUTH_USER_NOT_PROVISIONED" {
		t.Fatalf("expected 403 OAUTH_USER_NOT_PROVISIONED, got %d %+v", recUnprovCB.Code, envUnprovCB.Error)
	}
}

func TestRBACScopesAuditAndIdempotency(t *testing.T) {
	_, mux := newTestCoreMux(t)

	adminLogin, _ := loginAs(t, mux, "gifari.it", "Password123!")
	techLogin, _ := loginAs(t, mux, "andi.tek", "Password123!")

	targetUserID := "11111111-1111-4111-8111-111111111103" // andi.tek

	// 1. Technician attempting to mutate scopes -> 403 FORBIDDEN + ACCESS_DENIED audit log
	recDeny, envDeny := doJSONRequest(t, mux, http.MethodPut, "/api/v1/core/users/"+targetUserID+"/scopes", UpdateScopesRequest{
		Reason: "Unauthorized escalation attempt",
		Scopes: []ScopeInput{{DivisionCode: "MAINTENANCE", CanApprove: true, CanVerify: true, CanExport: true}},
	}, map[string]string{
		"Authorization": "Bearer " + techLogin.AccessToken,
	})
	if recDeny.Code != http.StatusForbidden || envDeny.Error.Code != "FORBIDDEN" {
		t.Fatalf("expected 403 FORBIDDEN for technician scope update, got %d %+v", recDeny.Code, envDeny.Error)
	}

	// 2. Technician reading own scopes succeeds; reading another user's scopes -> 403 + ACCESS_DENIED
	recSelf, _ := doJSONRequest(t, mux, http.MethodGet, "/api/v1/core/users/"+targetUserID+"/scopes", nil, map[string]string{
		"Authorization": "Bearer " + techLogin.AccessToken,
	})
	if recSelf.Code != http.StatusOK {
		t.Fatalf("expected 200 for self scope read, got %d", recSelf.Code)
	}
	recOther, _ := doJSONRequest(t, mux, http.MethodGet, "/api/v1/core/users/11111111-1111-4111-8111-111111111102/scopes", nil, map[string]string{
		"Authorization": "Bearer " + techLogin.AccessToken,
	})
	if recOther.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-user scope read by technician, got %d", recOther.Code)
	}

	// 3. Admin updates scopes with Idempotency-Key -> 200 OK + UPDATE audit trail with before/after data
	updateBody := UpdateScopesRequest{
		Reason: "Delegasi ekspor laporan shift divisi Maintenance dan Utility",
		Scopes: []ScopeInput{
			{DivisionCode: "MAINTENANCE", AreaCode: "PROD-SOLID", CanApprove: false, CanVerify: true, CanExport: true},
			{DivisionCode: "UTILITY", AreaCode: "UTIL-HVAC", CanApprove: false, CanVerify: false, CanExport: true},
		},
	}
	recUpd, envUpd := doJSONRequest(t, mux, http.MethodPut, "/api/v1/core/users/"+targetUserID+"/scopes", updateBody, map[string]string{
		"Authorization":   "Bearer " + adminLogin.AccessToken,
		"Idempotency-Key": "scope-update-tx-001",
	})
	if recUpd.Code != http.StatusOK || !envUpd.Success {
		t.Fatalf("admin scope update failed: %d %s", recUpd.Code, recUpd.Body.String())
	}
	var updatedScopes UserScopesResponse
	if err := json.Unmarshal(envUpd.Data, &updatedScopes); err != nil {
		t.Fatalf("decode updated scopes: %v", err)
	}
	if len(updatedScopes.Scopes) != 2 || !updatedScopes.Scopes[0].CanVerify {
		t.Fatalf("unexpected updated scopes: %+v", updatedScopes.Scopes)
	}

	// 4. Replaying exact same PUT with same Idempotency-Key replays cached response
	recReplay, _ := doJSONRequest(t, mux, http.MethodPut, "/api/v1/core/users/"+targetUserID+"/scopes", updateBody, map[string]string{
		"Authorization":   "Bearer " + adminLogin.AccessToken,
		"Idempotency-Key": "scope-update-tx-001",
	})
	if recReplay.Code != http.StatusOK || recReplay.Header().Get(middleware.IdempotencyReplayHeader) != "true" {
		t.Fatalf("expected idempotent replay 200 with replay header, got %d header=%q", recReplay.Code, recReplay.Header().Get(middleware.IdempotencyReplayHeader))
	}

	// 5. Same Idempotency-Key with modified payload -> 409 IDEMPOTENCY_CONFLICT
	conflictBody := UpdateScopesRequest{
		Reason: "Different payload",
		Scopes: []ScopeInput{{DivisionCode: "BUILDING", CanExport: true}},
	}
	recConflict, envConflict := doJSONRequest(t, mux, http.MethodPut, "/api/v1/core/users/"+targetUserID+"/scopes", conflictBody, map[string]string{
		"Authorization":   "Bearer " + adminLogin.AccessToken,
		"Idempotency-Key": "scope-update-tx-001",
	})
	if recConflict.Code != http.StatusConflict || envConflict.Error.Code != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("expected 409 IDEMPOTENCY_CONFLICT, got %d %+v", recConflict.Code, envConflict.Error)
	}

	// 6. Verify both ACCESS_DENIED and UPDATE (only 1 update, not 2!) exist in audit trail
	recDenyAudits, envDenyAudits := doJSONRequest(t, mux, http.MethodGet, "/api/v1/core/audit-trails?action=ACCESS_DENIED", nil, map[string]string{
		"Authorization": "Bearer " + adminLogin.AccessToken,
	})
	if recDenyAudits.Code != http.StatusOK {
		t.Fatalf("GET audit-trails ACCESS_DENIED failed: %d", recDenyAudits.Code)
	}
	var denyAuditResp struct {
		Items []middleware.AuditEntry `json:"items"`
		Total int                     `json:"total"`
	}
	_ = json.Unmarshal(envDenyAudits.Data, &denyAuditResp)
	if denyAuditResp.Total < 2 {
		t.Fatalf("expected at least 2 ACCESS_DENIED audit entries, got %d", denyAuditResp.Total)
	}

	recUpdAudits, envUpdAudits := doJSONRequest(t, mux, http.MethodGet, "/api/v1/core/audit-trails?action=UPDATE&entity_type=USER_SCOPE&entity_id="+targetUserID, nil, map[string]string{
		"Authorization": "Bearer " + adminLogin.AccessToken,
	})
	if recUpdAudits.Code != http.StatusOK {
		t.Fatalf("GET audit-trails UPDATE failed: %d", recUpdAudits.Code)
	}
	var updAuditResp struct {
		Items []middleware.AuditEntry `json:"items"`
		Total int                     `json:"total"`
	}
	_ = json.Unmarshal(envUpdAudits.Data, &updAuditResp)
	if updAuditResp.Total != 1 {
		t.Fatalf("expected exactly 1 UPDATE USER_SCOPE audit entry (idempotency prevents duplicates), got %d", updAuditResp.Total)
	}
	if updAuditResp.Items[0].BeforeData == nil || updAuditResp.Items[0].AfterData == nil {
		t.Fatalf("expected before_data and after_data populated on UPDATE audit entry: %+v", updAuditResp.Items[0])
	}
}
