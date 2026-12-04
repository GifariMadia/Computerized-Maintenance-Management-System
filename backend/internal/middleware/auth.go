package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

type contextKey string

const (
	ActorContextKey   contextKey = "cmms_actor"
	SessionCookieName            = "cmms_session"
	jwtIssuer                    = "cmms-bt-pulogadung"
)

// ActorScope represents a single Division x Area permission slice attached to an Actor (URS 1.2).
type ActorScope struct {
	DivisionCode domain.DivisionCode `json:"division_code"`
	AreaCode     string              `json:"area_code,omitempty"`
	CanApprove   bool                `json:"can_approve"`
	CanVerify    bool                `json:"can_verify"`
	CanExport    bool                `json:"can_export"`
}

// Actor represents an authenticated user and their authorized scope (URS 1.1 & 1.2).
type Actor struct {
	UserID     string
	EmployeeID string
	Username   string
	FullName   string
	Email      string
	Role       domain.Role
	Divisions  []domain.DivisionCode
	Scopes     []ActorScope
	CanApprove bool
	CanVerify  bool
	CanExport  bool
	TokenID    string
	ExpiresAt  time.Time
	AuthMethod string
}

// WithActor injects an authenticated Actor into ctx.
func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, ActorContextKey, actor)
}

func ActorFromContext(ctx context.Context) (Actor, bool) {
	actor, ok := ctx.Value(ActorContextKey).(Actor)
	return actor, ok
}

// jwtHeader & jwtClaims implement standard RFC 7519 HS256 JWT without external dependencies.
type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type jwtClaims struct {
	Sub        string                `json:"sub"`
	Emp        string                `json:"emp,omitempty"`
	Usr        string                `json:"usr"`
	Name       string                `json:"name"`
	Email      string                `json:"email,omitempty"`
	Role       domain.Role           `json:"role"`
	Divs       []domain.DivisionCode `json:"divs,omitempty"`
	Scopes     []ActorScope          `json:"scopes,omitempty"`
	CanApprove bool                  `json:"can_approve,omitempty"`
	CanVerify  bool                  `json:"can_verify,omitempty"`
	CanExport  bool                  `json:"can_export,omitempty"`
	AuthMethod string                `json:"amr,omitempty"`
	JTI        string                `json:"jti"`
	Iss        string                `json:"iss"`
	Iat        int64                 `json:"iat"`
	Exp        int64                 `json:"exp"`
}

var (
	ErrInvalidToken          = errors.New("invalid token")
	ErrExpiredToken          = errors.New("token expired")
	ErrRevokedToken          = errors.New("token revoked")
	ErrRevocationUnavailable = errors.New("session revocation store unavailable")
)

// TokenManager issues, validates, and revokes HS256 JWTs for CMMS sessions.
type TokenManager struct {
	secret    []byte
	now       func() time.Time
	mu        sync.RWMutex
	revokedJT map[string]time.Time
	db        *sql.DB
}

// NewTokenManagerWithStore shares logout revocations across backend instances.
func NewTokenManagerWithStore(secret string, store *database.Store) *TokenManager {
	tm := NewTokenManager(secret)
	if store != nil {
		tm.db = store.DB
	}
	return tm
}

func NewTokenManager(secret string) *TokenManager {
	if strings.TrimSpace(secret) == "" {
		secret = "cmms-bt-pulogadung-ephemeral-secret-key"
	}
	return &TokenManager{
		secret:    []byte(secret),
		now:       time.Now,
		revokedJT: make(map[string]time.Time),
	}
}

// Sign creates a signed HS256 JWT for actor valid for ttl.
func (tm *TokenManager) Sign(actor Actor, ttl time.Duration) (string, string, time.Time, error) {
	if ttl <= 0 {
		ttl = 60 * time.Minute
	}
	now := tm.now().UTC()
	exp := now.Add(ttl)

	jti := actor.TokenID
	if jti == "" {
		buf := make([]byte, 16)
		if _, err := rand.Read(buf); err != nil {
			return "", "", time.Time{}, fmt.Errorf("generate jti: %w", err)
		}
		jti = hex.EncodeToString(buf)
	}

	headerBytes, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", "", time.Time{}, err
	}

	authMethod := actor.AuthMethod
	if authMethod == "" {
		authMethod = "password"
	}

	claims := jwtClaims{
		Sub:        actor.UserID,
		Emp:        actor.EmployeeID,
		Usr:        actor.Username,
		Name:       actor.FullName,
		Email:      actor.Email,
		Role:       actor.Role,
		Divs:       actor.Divisions,
		Scopes:     actor.Scopes,
		CanApprove: actor.CanApprove,
		CanVerify:  actor.CanVerify,
		CanExport:  actor.CanExport,
		AuthMethod: authMethod,
		JTI:        jti,
		Iss:        jwtIssuer,
		Iat:        now.Unix(),
		Exp:        exp.Unix(),
	}
	claimsBytes, err := json.Marshal(claims)
	if err != nil {
		return "", "", time.Time{}, err
	}

	enc := base64.RawURLEncoding
	unsigned := enc.EncodeToString(headerBytes) + "." + enc.EncodeToString(claimsBytes)
	sig := tm.signBytes([]byte(unsigned))
	token := unsigned + "." + enc.EncodeToString(sig)
	return token, jti, exp.In(wibLocation()), nil
}

// Verify validates signature, algorithm, expiration, and revocation status, returning the Actor.
func (tm *TokenManager) Verify(token string) (Actor, error) {
	return tm.VerifyContext(context.Background(), token)
}

func (tm *TokenManager) VerifyContext(ctx context.Context, token string) (Actor, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return Actor{}, ErrInvalidToken
	}

	enc := base64.RawURLEncoding
	headerBytes, err := enc.DecodeString(parts[0])
	if err != nil {
		return Actor{}, ErrInvalidToken
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return Actor{}, ErrInvalidToken
	}
	if hdr.Alg != "HS256" || (hdr.Typ != "" && strings.ToUpper(hdr.Typ) != "JWT") {
		return Actor{}, ErrInvalidToken
	}

	gotSig, err := enc.DecodeString(parts[2])
	if err != nil {
		return Actor{}, ErrInvalidToken
	}
	expectedSig := tm.signBytes([]byte(parts[0] + "." + parts[1]))
	if subtle.ConstantTimeCompare(gotSig, expectedSig) != 1 {
		return Actor{}, ErrInvalidToken
	}

	claimsBytes, err := enc.DecodeString(parts[1])
	if err != nil {
		return Actor{}, ErrInvalidToken
	}
	var claims jwtClaims
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return Actor{}, ErrInvalidToken
	}
	if claims.Sub == "" || claims.Role == "" || claims.Iss != jwtIssuer {
		return Actor{}, ErrInvalidToken
	}
	if tm.now().UTC().Unix() >= claims.Exp {
		return Actor{}, ErrExpiredToken
	}
	if claims.JTI == "" {
		return Actor{}, ErrInvalidToken
	}
	revoked, err := tm.isRevokedContext(ctx, claims.JTI)
	if err != nil {
		return Actor{}, ErrRevocationUnavailable
	}
	if revoked {
		return Actor{}, ErrRevokedToken
	}

	return Actor{
		UserID:     claims.Sub,
		EmployeeID: claims.Emp,
		Username:   claims.Usr,
		FullName:   claims.Name,
		Email:      claims.Email,
		Role:       claims.Role,
		Divisions:  claims.Divs,
		Scopes:     claims.Scopes,
		CanApprove: claims.CanApprove,
		CanVerify:  claims.CanVerify,
		CanExport:  claims.CanExport,
		TokenID:    claims.JTI,
		ExpiresAt:  time.Unix(claims.Exp, 0).In(wibLocation()),
		AuthMethod: claims.AuthMethod,
	}, nil
}

// Revoke invalidates a token ID until its expiration timestamp (logout).
func (tm *TokenManager) Revoke(jti string, expiresAt time.Time) {
	_ = tm.RevokeContext(context.Background(), jti, expiresAt)
}

func (tm *TokenManager) RevokeContext(ctx context.Context, jti string, expiresAt time.Time) error {
	if strings.TrimSpace(jti) == "" {
		return nil
	}
	now := tm.now().UTC()
	if expiresAt.IsZero() {
		expiresAt = now.Add(24 * time.Hour)
	}
	if tm.db != nil {
		_, err := tm.db.ExecContext(ctx, `INSERT INTO revoked_sessions(token_id, expires_at) VALUES ($1,$2)
			ON CONFLICT(token_id) DO UPDATE SET expires_at=GREATEST(revoked_sessions.expires_at, EXCLUDED.expires_at)`, jti, expiresAt.UTC())
		if err != nil {
			return ErrRevocationUnavailable
		}
	}
	tm.mu.Lock()
	for id, exp := range tm.revokedJT {
		if exp.Before(now) {
			delete(tm.revokedJT, id)
		}
	}
	tm.revokedJT[jti] = expiresAt.UTC()
	tm.mu.Unlock()
	return nil
}

func (tm *TokenManager) isRevokedContext(ctx context.Context, jti string) (bool, error) {
	if tm.IsRevoked(jti) {
		return true, nil
	}
	if tm.db == nil {
		return false, nil
	}
	var revoked bool
	err := tm.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM revoked_sessions WHERE token_id=$1 AND expires_at>now())`, jti).Scan(&revoked)
	return revoked, err
}

// Refresh permissions from the database so a changed scope or disabled account
// takes effect without waiting for an already-issued token to expire.
func (tm *TokenManager) currentActor(ctx context.Context, actor Actor) (Actor, error) {
	if tm.db == nil {
		return actor, nil
	}
	var role string
	var active bool
	var scopesJSON []byte
	err := tm.db.QueryRowContext(ctx, `SELECT u.role, u.is_active,
		COALESCE(jsonb_agg(jsonb_build_object(
			'division_code', d.code, 'area_code', COALESCE(a.code,''),
			'can_approve', s.can_approve, 'can_verify', s.can_verify, 'can_export', s.can_export
		)) FILTER (WHERE d.code IS NOT NULL AND (s.area_id IS NULL OR a.id IS NOT NULL)), '[]'::jsonb)
		FROM users u LEFT JOIN user_scopes s ON s.user_id=u.id
		LEFT JOIN divisions d ON d.id=s.division_id AND d.is_active
		LEFT JOIN plants_areas a ON a.id=s.area_id AND a.is_active
		WHERE u.id::text=$1 GROUP BY u.id`, actor.UserID).Scan(&role, &active, &scopesJSON)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
		return Actor{}, ErrInvalidToken
	}
	if err != nil {
		return Actor{}, ErrRevocationUnavailable
	}
	var scopes []ActorScope
	if err = json.Unmarshal(scopesJSON, &scopes); err != nil {
		return Actor{}, ErrRevocationUnavailable
	}
	actor.Role = domain.Role(role)
	actor.Scopes = scopes
	actor.Divisions = nil
	actor.CanApprove, actor.CanVerify, actor.CanExport = false, false, false
	seen := make(map[domain.DivisionCode]bool)
	for _, scope := range scopes {
		if !seen[scope.DivisionCode] {
			actor.Divisions = append(actor.Divisions, scope.DivisionCode)
			seen[scope.DivisionCode] = true
		}
		actor.CanApprove = actor.CanApprove || scope.CanApprove
		actor.CanVerify = actor.CanVerify || scope.CanVerify
		actor.CanExport = actor.CanExport || scope.CanExport
	}
	return actor, nil
}

func (tm *TokenManager) IsRevoked(jti string) bool {
	if strings.TrimSpace(jti) == "" {
		return false
	}
	tm.mu.RLock()
	exp, exists := tm.revokedJT[jti]
	tm.mu.RUnlock()
	if !exists {
		return false
	}
	return tm.now().UTC().Before(exp)
}

func (tm *TokenManager) signBytes(data []byte) []byte {
	mac := hmac.New(sha256.New, tm.secret)
	mac.Write(data)
	return mac.Sum(nil)
}

// ExtractToken retrieves a JWT from Authorization: Bearer <token> or the HttpOnly cmms_session cookie.
func ExtractToken(r *http.Request) string {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(authHeader) > 7 && strings.EqualFold(authHeader[:7], "Bearer ") {
		if tok := strings.TrimSpace(authHeader[7:]); tok != "" {
			return tok
		}
	}
	if cookie, err := r.Cookie(SessionCookieName); err == nil {
		if tok := strings.TrimSpace(cookie.Value); tok != "" {
			return tok
		}
	}
	return ""
}

// Authenticate verifies JWT from Bearer header or HttpOnly cookie and populates ActorContextKey.
func Authenticate(tm *TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if tm == nil {
				response.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Layanan verifikasi sesi belum diinisialisasi.", nil)
				return
			}
			raw := ExtractToken(r)
			if raw == "" {
				response.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan untuk mengakses fungsi ini (URS 1.1).", nil)
				return
			}
			actor, err := tm.VerifyContext(r.Context(), raw)
			if err == nil {
				actor, err = tm.currentActor(r.Context(), actor)
			}
			if err != nil {
				if errors.Is(err, ErrRevocationUnavailable) {
					response.Fail(w, http.StatusServiceUnavailable, "SESSION_STORE_UNAVAILABLE", "Status sesi belum dapat diperiksa. Coba lagi.", nil)
					return
				}
				code := "UNAUTHORIZED"
				msg := "Token sesi tidak valid atau sudah berakhir. Silakan masuk kembali (URS 1.1)."
				if errors.Is(err, ErrExpiredToken) {
					code = "SESSION_EXPIRED"
					msg = "Sesi Anda telah berakhir. Silakan masuk kembali (URS 1.1)."
				} else if errors.Is(err, ErrRevokedToken) {
					code = "SESSION_REVOKED"
					msg = "Sesi Anda telah ditutup. Silakan masuk kembali (URS 1.1)."
				}
				response.Fail(w, http.StatusUnauthorized, code, msg, nil)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithActor(r.Context(), actor)))
		})
	}
}

// OptionalAuthenticate attaches Actor to context if a valid token is present without rejecting anonymous requests.
func OptionalAuthenticate(tm *TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if tm != nil {
				if raw := ExtractToken(r); raw != "" {
					if actor, err := tm.Verify(raw); err == nil {
						r = r.WithContext(WithActor(r.Context(), actor))
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireRoles enforces role-based access control and records ACCESS_DENIED audit events (URS 1.2c).
func RequireRoles(allowed ...domain.Role) func(http.Handler) http.Handler {
	return RequireRolesWithAudit(nil, allowed...)
}

// RequireRolesWithAudit enforces RBAC using an explicit AuditRecorder (falling back to context/default recorder).
func RequireRolesWithAudit(recorder AuditRecorder, allowed ...domain.Role) func(http.Handler) http.Handler {
	allowedSet := make(map[domain.Role]struct{}, len(allowed))
	allowedNames := make([]string, 0, len(allowed))
	for _, role := range allowed {
		allowedSet[role] = struct{}{}
		allowedNames = append(allowedNames, string(role))
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := ActorFromContext(r.Context())
			if !ok {
				response.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan untuk mengakses fungsi ini (URS 1.1).", nil)
				return
			}
			if _, ok := allowedSet[actor.Role]; !ok {
				recordAccessDenied(r, recorder, actor, "ROLE_MISMATCH",
					fmt.Sprintf("Peran %s tidak memiliki kewenangan mengakses %s %s (diperlukan: %s)",
						actor.Role, r.Method, r.URL.Path, strings.Join(allowedNames, "/")),
					map[string]any{
						"required_roles": allowedNames,
						"actor_role":     actor.Role,
						"method":         r.Method,
						"path":           r.URL.Path,
					},
				)
				response.Fail(w, http.StatusForbidden, "FORBIDDEN", "Akses di luar kewenangan peran atau cakupan divisi Anda (URS 1.2).", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ScopeRequirement specifies multi-dimensional Division and action permissions (URS 1.2).
type ScopeRequirement struct {
	Division           domain.DivisionCode
	DivisionQueryParam string // Optional query parameter name (e.g. "division") to resolve required division dynamically.
	RequireApprove     bool
	RequireVerify      bool
	RequireExport      bool
}

// RequireScope enforces division and Approve/Verify/Export scope checks and logs ACCESS_DENIED events (URS 1.2).
func RequireScope(req ScopeRequirement) func(http.Handler) http.Handler {
	return RequireScopeWithAudit(nil, req)
}

// RequireScopeWithAudit enforces ScopeRequirement with an explicit AuditRecorder.
func RequireScopeWithAudit(recorder AuditRecorder, req ScopeRequirement) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := ActorFromContext(r.Context())
			if !ok {
				response.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan untuk mengakses fungsi ini (URS 1.1).", nil)
				return
			}

			requiredDiv := req.Division
			if requiredDiv == "" && req.DivisionQueryParam != "" {
				if raw := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get(req.DivisionQueryParam))); raw != "" {
					requiredDiv = domain.DivisionCode(raw)
				}
			}

			if !actorSatisfiesScope(actor, requiredDiv, req.RequireApprove, req.RequireVerify, req.RequireExport) {
				recordAccessDenied(r, recorder, actor, "SCOPE_MISMATCH",
					fmt.Sprintf("Cakupan divisi/izin tidak memenuhi syarat pada %s %s (divisi=%s approve=%t verify=%t export=%t)",
						r.Method, r.URL.Path, requiredDiv, req.RequireApprove, req.RequireVerify, req.RequireExport),
					map[string]any{
						"required_division": requiredDiv,
						"require_approve":   req.RequireApprove,
						"require_verify":    req.RequireVerify,
						"require_export":    req.RequireExport,
						"actor_divisions":   actor.Divisions,
						"actor_role":        actor.Role,
					},
				)
				response.Fail(w, http.StatusForbidden, "FORBIDDEN", "Cakupan divisi atau hak persetujuan/verifikasi/ekspor Anda tidak mencukupi (URS 1.2).", nil)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func actorSatisfiesScope(actor Actor, requiredDiv domain.DivisionCode, needApprove, needVerify, needExport bool) bool {
	// If detailed multi-dimensional scopes are attached, evaluate per-division accurately.
	if len(actor.Scopes) > 0 {
		for _, sc := range actor.Scopes {
			if requiredDiv != "" && sc.DivisionCode != requiredDiv {
				continue
			}
			if needApprove && !sc.CanApprove {
				continue
			}
			if needVerify && !sc.CanVerify {
				continue
			}
			if needExport && !sc.CanExport {
				continue
			}
			return true
		}
		return false
	}

	// Fallback for lightweight Actor structs populated only with aggregate fields.
	if requiredDiv != "" {
		found := false
		for _, d := range actor.Divisions {
			if d == requiredDiv {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if needApprove && !actor.CanApprove {
		return false
	}
	if needVerify && !actor.CanVerify {
		return false
	}
	if needExport && !actor.CanExport {
		return false
	}
	return true
}

func recordAccessDenied(r *http.Request, explicit AuditRecorder, actor Actor, refNo, reason string, details map[string]any) {
	rec := explicit
	if rec == nil {
		rec = AuditRecorderFromContext(r.Context())
	}
	if rec == nil {
		return
	}
	_ = rec.RecordAudit(r.Context(), AuditEntry{
		ActorID:     actor.UserID,
		ActorName:   firstNonEmptyString(actor.FullName, actor.Username, "Unknown"),
		ActorRole:   string(actor.Role),
		Action:      "ACCESS_DENIED",
		EntityType:  "HTTP_ENDPOINT",
		EntityID:    fmt.Sprintf("%s %s", r.Method, r.URL.Path),
		ReferenceNo: refNo,
		Reason:      reason,
		AfterData:   details,
		IPAddress:   ClientIP(r),
	})
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
