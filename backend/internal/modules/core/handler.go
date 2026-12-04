package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/config"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/storage"
)

// Handler owns Track 1 endpoints: Health, Auth & OAuth2 (URS 1.1), RBAC/Scopes (URS 1.2),
// Idempotency (URS 1.3), and Immutable ALCOA Audit Trail (URS 1.4).
type Handler struct {
	store       *database.Store
	storage     *storage.Client
	cfg         config.Config
	repo        coreRepository
	tokens      *middleware.TokenManager
	audit       *middleware.AuditStore
	idempotency *middleware.IdempotencyStore
	oauth       *OAuthManager
	now         func() time.Time
}

func NewHandler(store *database.Store, objStorage *storage.Client) *Handler {
	cfg := config.Load()
	return newHandlerWithConfig(cfg, store, objStorage)
}

func newHandlerWithConfig(cfg config.Config, store *database.Store, objStorage *storage.Client) *Handler {
	if cfg.MaxFailedLoginAttempt <= 0 {
		cfg.MaxFailedLoginAttempt = 3
	}
	if cfg.LockoutDuration <= 0 {
		cfg.LockoutDuration = 15 * time.Minute
	}
	if cfg.SessionTimeout <= 0 {
		cfg.SessionTimeout = 60 * time.Minute
	}

	auditStore := middleware.NewAuditStore(store, store == nil || store.DB == nil)
	middleware.SetDefaultAuditRecorder(auditStore)

	return &Handler{
		store:       store,
		storage:     objStorage,
		cfg:         cfg,
		repo:        newCoreRepository(store),
		tokens:      middleware.NewTokenManagerWithStore(cfg.EffectiveJWTSecret(), store),
		audit:       auditStore,
		idempotency: middleware.NewIdempotencyStore(store),
		oauth:       NewOAuthManager(cfg),
		now:         nowWIB,
	}
}

// TokenManager exposes the JWT verifier so other handlers/tests can wire Authenticate middleware.
func (h *Handler) TokenManager() *middleware.TokenManager {
	return h.tokens
}

// AuditStore exposes the reusable ALCOA AuditRecorder.
func (h *Handler) AuditStore() *middleware.AuditStore {
	return h.audit
}

// IdempotencyStore exposes the reusable Idempotency-Key store.
func (h *Handler) IdempotencyStore() *middleware.IdempotencyStore {
	return h.idempotency
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	authMW := middleware.Authenticate(h.tokens)
	adminOrLeadMW := middleware.RequireRolesWithAudit(h.audit,
		domain.RoleAdministrator,
		domain.RoleManager,
		domain.RoleSupervisor,
	)
	adminOnlyMW := middleware.RequireRolesWithAudit(h.audit, domain.RoleAdministrator)
	idempMW := middleware.Idempotency(h.idempotency)

	// Public Health & Divisions
	mux.HandleFunc("GET /api/v1/health", h.Health)
	mux.HandleFunc("GET /api/v1/core/divisions", h.ListDivisions)

	// URS 1.1 Authentication & Session Management
	mux.HandleFunc("POST /api/v1/auth/login", h.Login)
	mux.HandleFunc("POST /api/v1/auth/logout", h.Logout)
	mux.Handle("GET /api/v1/auth/me", authMW(http.HandlerFunc(h.Me)))
	mux.Handle("GET /api/v1/auth/login-logs", authMW(adminOrLeadMW(http.HandlerFunc(h.ListLoginLogs))))

	// URS 1.1 OAuth2 / OIDC SSO Pilot
	mux.HandleFunc("GET /api/v1/auth/oauth/providers", h.ListOAuthProviders)
	mux.HandleFunc("GET /api/v1/auth/oauth/{provider}/start", h.StartOAuth)
	mux.HandleFunc("POST /api/v1/auth/oauth/{provider}/callback", h.CallbackOAuth)

	// URS 1.2 RBAC Users & Multi-dimensional Scopes
	mux.Handle("GET /api/v1/core/users", authMW(adminOrLeadMW(http.HandlerFunc(h.ListUsers))))
	mux.Handle("GET /api/v1/core/users/{id}/scopes", authMW(http.HandlerFunc(h.GetUserScopes)))
	mux.Handle("PUT /api/v1/core/users/{id}/scopes", authMW(adminOnlyMW(idempMW(http.HandlerFunc(h.UpdateUserScopes)))))

	// URS 1.4 Immutable ALCOA Audit Trail
	mux.Handle("GET /api/v1/core/audit-trails", authMW(adminOrLeadMW(http.HandlerFunc(h.ListAuditTrails))))
}

// ============================================================================
// Health & Divisions
// ============================================================================

// Health returns 200 OK only when PostgreSQL (and MinIO if configured) are reachable;
// otherwise returns 503 Service Unavailable.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dbHealthy := h.store != nil && h.store.Healthy(ctx)
	dbStatus := "disconnected"
	if dbHealthy {
		dbStatus = "connected"
	}

	storageConfigured := h.storage != nil && h.storage.Configured()
	storageHealthy := true
	storageStatus := "not_configured"
	if storageConfigured {
		storageHealthy = h.storage.Healthy(ctx)
		if storageHealthy {
			storageStatus = "connected"
		} else {
			storageStatus = "disconnected"
		}
	}

	payload := map[string]any{
		"service":  "cmms-backend",
		"site":     "PT Bintang Toedjoe Site Pulogadung",
		"database": dbStatus,
		"storage": map[string]any{
			"status": storageStatus,
			"bucket": h.storageBucket(),
		},
		"timezone": "Asia/Jakarta (WIB)",
	}

	if !dbHealthy || !storageHealthy {
		payload["status"] = "degraded"
		response.JSON(w, http.StatusServiceUnavailable, payload)
		return
	}

	payload["status"] = "ok"
	response.JSON(w, http.StatusOK, payload)
}

func (h *Handler) storageBucket() string {
	if h.storage == nil {
		return ""
	}
	return h.storage.Bucket()
}

func (h *Handler) ListDivisions(w http.ResponseWriter, r *http.Request) {
	if h.store != nil && h.store.DB != nil {
		rows, err := h.store.DB.QueryContext(r.Context(), `
			SELECT id::text, code, name, COALESCE(description, '')
			FROM divisions
			WHERE is_active = TRUE
			ORDER BY code ASC
		`)
		if err != nil {
			response.Fail(w, http.StatusInternalServerError, "DB_QUERY_FAILED", "Gagal membaca data divisi dari basis data.", nil)
			return
		}
		defer rows.Close()

		var items []map[string]string
		for rows.Next() {
			var id, code, name, desc string
			if err := rows.Scan(&id, &code, &name, &desc); err != nil {
				response.Fail(w, http.StatusInternalServerError, "DB_SCAN_FAILED", "Gagal memproses data divisi.", nil)
				return
			}
			items = append(items, map[string]string{
				"id":          id,
				"code":        code,
				"name":        name,
				"description": desc,
			})
		}
		if err := rows.Err(); err != nil {
			response.Fail(w, http.StatusInternalServerError, "DB_ROWS_FAILED", "Gagal menyelesaikan pembacaan data divisi.", nil)
			return
		}
		response.JSON(w, http.StatusOK, items)
		return
	}

	items := make([]map[string]string, 0, len(pilotDivisions))
	for _, d := range pilotDivisions {
		items = append(items, map[string]string{
			"id":          d.ID,
			"code":        string(d.Code),
			"name":        d.Name,
			"description": d.Description,
		})
	}
	response.JSON(w, http.StatusOK, items)
}

// ============================================================================
// URS 1.1 Auth Endpoints: Login, Logout, Me, Login Logs
// ============================================================================

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeAuthError(w, http.StatusBadRequest, authErrorPayload{
			Code:    "INVALID_PAYLOAD",
			Message: "Format permintaan masuk tidak valid.",
		})
		return
	}

	req.Identifier = strings.TrimSpace(req.Identifier)
	fields := map[string]string{}
	if req.Identifier == "" {
		fields["identifier"] = "Username, NIK, atau email wajib diisi."
	}
	if req.Password == "" {
		fields["password"] = "Kata sandi wajib diisi."
	}
	if len(fields) > 0 {
		writeAuthError(w, http.StatusBadRequest, authErrorPayload{
			Code:    "VALIDATION_ERROR",
			Message: "Lengkapi kredensial masuk Anda terlebih dahulu.",
			Fields:  fields,
		})
		return
	}

	ctx := r.Context()
	now := h.now()
	ipAddr := middleware.ClientIP(r)
	userAgent := r.UserAgent()
	lockoutMinutes := int(math.Ceil(h.cfg.LockoutDuration.Minutes()))
	if lockoutMinutes <= 0 {
		lockoutMinutes = 15
	}

	user, err := h.repo.FindUserByIdentifier(ctx, req.Identifier)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			_ = h.repo.InsertLoginLog(ctx, nil, req.Identifier, false, "INVALID_CREDENTIALS", ipAddr, userAgent, now)
			writeAuthError(w, http.StatusUnauthorized, authErrorPayload{
				Code:    "INVALID_CREDENTIALS",
				Message: "Username, NIK, atau kata sandi tidak sesuai. Periksa kembali kredensial Anda.",
			})
			return
		}
		writeAuthError(w, http.StatusInternalServerError, authErrorPayload{
			Code:    "AUTH_STORE_ERROR",
			Message: "Terjadi gangguan saat memeriksa akun pengguna.",
		})
		return
	}

	uid := user.ID
	if !user.IsActive {
		_ = h.repo.InsertLoginLog(ctx, &uid, req.Identifier, false, "ACCOUNT_INACTIVE", ipAddr, userAgent, now)
		writeAuthError(w, http.StatusForbidden, authErrorPayload{
			Code:    "ACCOUNT_INACTIVE",
			Message: "Akun Anda berstatus nonaktif. Hubungi Administrator IT untuk verifikasi status akun.",
		})
		return
	}

	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		_ = h.repo.InsertLoginLog(ctx, &uid, req.Identifier, false, "ACCOUNT_LOCKED", ipAddr, userAgent, now)
		writeAuthError(w, http.StatusLocked, authErrorPayload{
			Code:           "ACCOUNT_LOCKED",
			Message:        fmt.Sprintf("Akun dikunci sementara selama %d menit karena %d kali percobaan gagal (URS 1.1).", lockoutMinutes, h.cfg.MaxFailedLoginAttempt),
			LockedUntil:    user.LockedUntil.In(wibLocation()).Format(time.RFC3339),
			LockoutMinutes: intPtr(lockoutMinutes),
		})
		return
	}

	if !VerifyPassword(req.Password, user.PasswordHash) {
		attempts, lockedUntil, err := h.repo.RecordFailedAttempt(ctx, user.ID, h.cfg.MaxFailedLoginAttempt, h.cfg.LockoutDuration, now)
		if err != nil {
			writeAuthError(w, http.StatusInternalServerError, authErrorPayload{
				Code:    "AUTH_UPDATE_ERROR",
				Message: "Gagal mencatat percobaan masuk.",
			})
			return
		}

		if lockedUntil != nil && lockedUntil.After(now) {
			_ = h.repo.InsertLoginLog(ctx, &uid, req.Identifier, false, "ACCOUNT_LOCKED", ipAddr, userAgent, now)
			writeAuthError(w, http.StatusLocked, authErrorPayload{
				Code:           "ACCOUNT_LOCKED",
				Message:        fmt.Sprintf("Akun dikunci sementara selama %d menit karena %d kali percobaan gagal (URS 1.1).", lockoutMinutes, h.cfg.MaxFailedLoginAttempt),
				LockedUntil:    lockedUntil.In(wibLocation()).Format(time.RFC3339),
				LockoutMinutes: intPtr(lockoutMinutes),
			})
			return
		}

		remaining := h.cfg.MaxFailedLoginAttempt - attempts
		if remaining < 0 {
			remaining = 0
		}
		_ = h.repo.InsertLoginLog(ctx, &uid, req.Identifier, false, "INVALID_CREDENTIALS", ipAddr, userAgent, now)
		writeAuthError(w, http.StatusUnauthorized, authErrorPayload{
			Code:              "INVALID_CREDENTIALS",
			Message:           fmt.Sprintf("Username, NIK, atau kata sandi tidak sesuai. Sisa percobaan sebelum akun dikunci: %d.", remaining),
			RemainingAttempts: intPtr(remaining),
		})
		return
	}

	if err := h.repo.RecordLoginSuccess(ctx, user.ID, now); err != nil {
		writeAuthError(w, http.StatusInternalServerError, authErrorPayload{
			Code:    "AUTH_UPDATE_ERROR",
			Message: "Gagal memperbarui status sesi pengguna.",
		})
		return
	}
	user.LastLoginAt = &now
	_ = h.repo.InsertLoginLog(ctx, &uid, req.Identifier, true, "", ipAddr, userAgent, now)

	loginResp, err := h.issueSession(w, r, user, "password", "")
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, authErrorPayload{
			Code:    "TOKEN_ISSUE_FAILED",
			Message: "Gagal membuat token sesi CMMS.",
		})
		return
	}

	response.JSON(w, http.StatusOK, loginResp)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var revokeErr error
	if raw := middleware.ExtractToken(r); raw != "" {
		if actor, err := h.tokens.VerifyContext(r.Context(), raw); err == nil {
			revokeErr = h.tokens.RevokeContext(r.Context(), actor.TokenID, actor.ExpiresAt)
		} else if errors.Is(err, middleware.ErrRevocationUnavailable) {
			revokeErr = err
		}
	}

	if revokeErr != nil {
		response.Fail(w, http.StatusServiceUnavailable, "SESSION_STORE_UNAVAILABLE", "Logout belum dapat dipastikan. Coba lagi saat layanan tersedia.", nil)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.isSecureCookie(r),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
	response.JSON(w, http.StatusOK, map[string]any{
		"logged_out": true,
		"message":    "Sesi CMMS berhasil ditutup dengan aman.",
	})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.ActorFromContext(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan (URS 1.1).", nil)
		return
	}

	user, err := h.repo.FindUserByID(r.Context(), actor.UserID)
	if err != nil {
		response.Fail(w, http.StatusUnauthorized, "USER_NOT_FOUND", "Akun sesi tidak ditemukan.", nil)
		return
	}
	if !user.IsActive {
		response.Fail(w, http.StatusForbidden, "ACCOUNT_INACTIVE", "Akun Anda berstatus nonaktif.", nil)
		return
	}

	timeoutMin := int(h.cfg.SessionTimeout.Minutes())
	if timeoutMin <= 0 {
		timeoutMin = 60
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"user":                    user.toAuthUser(),
		"expires_at":              actor.ExpiresAt.In(wibLocation()).Format(time.RFC3339),
		"session_timeout_minutes": timeoutMin,
		"auth_method":             actor.AuthMethod,
	})
}

func (h *Handler) ListLoginLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var filter loginLogFilter
	if raw := strings.TrimSpace(q.Get("succeeded")); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			filter.Succeeded = &parsed
		}
	}
	filter.Search = firstNonEmptyStr(q.Get("search"), q.Get("q"))
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		if n, err := strconv.Atoi(rawLimit); err == nil {
			filter.Limit = n
		}
	}

	items, total, err := h.repo.ListLoginLogs(r.Context(), filter)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, "LOGIN_LOGS_FAILED", "Gagal memuat riwayat percobaan login.", nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": total,
		"policy": AuthPolicySummary{
			MaxFailedAttempts:     h.cfg.MaxFailedLoginAttempt,
			LockoutMinutes:        int(math.Ceil(h.cfg.LockoutDuration.Minutes())),
			SessionTimeoutMinutes: int(math.Ceil(h.cfg.SessionTimeout.Minutes())),
			Timezone:              h.cfg.Timezone,
		},
	})
}

// ============================================================================
// URS 1.1 OAuth2 / OIDC SSO Pilot Endpoints
// ============================================================================

func (h *Handler) ListOAuthProviders(w http.ResponseWriter, _ *http.Request) {
	response.JSON(w, http.StatusOK, map[string]any{
		"providers":              h.oauth.ListProviders(),
		"callback_path_template": "/api/v1/auth/oauth/{provider}/callback",
		"pkce_method":            "S256",
	})
}

func (h *Handler) StartOAuth(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	redirectURI := r.URL.Query().Get("redirect_uri")
	clientCodeChallenge := r.URL.Query().Get("code_challenge")

	res, err := h.oauth.Start(provider, redirectURI, clientCodeChallenge)
	if err != nil {
		switch {
		case errors.Is(err, ErrOAuthProviderNotFound):
			response.Fail(w, http.StatusNotFound, "OAUTH_PROVIDER_NOT_FOUND", "Penyedia OAuth2/SSO tidak dikenal.", nil)
		case errors.Is(err, ErrOAuthProviderDisabled):
			response.Fail(w, http.StatusBadRequest, "OAUTH_PROVIDER_DISABLED", "Penyedia OAuth2/SSO belum diaktifkan oleh Administrator IT.", nil)
		case errors.Is(err, ErrInvalidRedirectURI):
			response.Fail(w, http.StatusBadRequest, "INVALID_REDIRECT_URI", "Parameter redirect_uri tidak diizinkan demi keamanan (anti open-redirect).", nil)
		case errors.Is(err, ErrInvalidPKCEVerifier):
			response.Fail(w, http.StatusBadRequest, "INVALID_PKCE_CHALLENGE", "Parameter PKCE code_challenge tidak valid (harus 43-128 karakter S256).", nil)
		default:
			response.Fail(w, http.StatusInternalServerError, "OAUTH_START_FAILED", "Gagal menginisialisasi alur autentikasi OAuth2/PKCE.", nil)
		}
		return
	}

	response.JSON(w, http.StatusOK, res)
}

func (h *Handler) CallbackOAuth(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	var req OAuthCallbackRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		response.Fail(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Format payload callback OAuth2 tidak valid.", nil)
		return
	}

	ctx := r.Context()
	now := h.now()
	ipAddr := middleware.ClientIP(r)
	userAgent := r.UserAgent()
	logInput := firstNonEmptyStr(req.Email, "oauth:"+provider)

	identity, err := h.oauth.Complete(ctx, provider, req)
	if err != nil {
		code := "OAUTH_CALLBACK_FAILED"
		status := http.StatusBadRequest
		msg := "Validasi callback OAuth2 gagal."
		switch {
		case errors.Is(err, ErrOAuthProviderNotFound):
			status = http.StatusNotFound
			code = "OAUTH_PROVIDER_NOT_FOUND"
			msg = "Penyedia OAuth2/SSO tidak dikenal."
		case errors.Is(err, ErrOAuthProviderDisabled):
			code = "OAUTH_PROVIDER_DISABLED"
			msg = "Penyedia OAuth2/SSO belum diaktifkan."
		case errors.Is(err, ErrInvalidOAuthState):
			code = "INVALID_OAUTH_STATE"
			msg = "Token state OAuth2 tidak valid, kedaluwarsa, atau sudah pernah digunakan."
		case errors.Is(err, ErrInvalidPKCEVerifier):
			code = "INVALID_PKCE_VERIFIER"
			msg = "Verifikasi PKCE code_verifier tidak cocok dengan code_challenge."
		case errors.Is(err, ErrInvalidOAuthCode):
			code = "INVALID_OAUTH_CODE"
			msg = "Kode otorisasi OAuth2 tidak valid."
		}
		_ = h.repo.InsertLoginLog(ctx, nil, logInput, false, code, ipAddr, userAgent, now)
		response.Fail(w, status, code, msg, nil)
		return
	}

	user, err := h.repo.FindUserByIdentifier(ctx, identity.Email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			_ = h.repo.InsertLoginLog(ctx, nil, identity.Email, false, "OAUTH_USER_NOT_PROVISIONED", ipAddr, userAgent, now)
			_ = h.audit.RecordAudit(ctx, middleware.AuditEntry{
				ActorName:   identity.Email,
				ActorRole:   "UNPROVISIONED",
				Action:      "ACCESS_DENIED",
				EntityType:  "OAUTH_SESSION",
				EntityID:    identity.Provider,
				ReferenceNo: "OAUTH:" + identity.Provider,
				Reason:      "Email SSO belum terdaftar pada master pengguna CMMS (URS 1.1)",
				AfterData: map[string]any{
					"provider": identity.Provider,
					"email":    identity.Email,
				},
				IPAddress: ipAddr,
			})
			response.Fail(w, http.StatusForbidden, "OAUTH_USER_NOT_PROVISIONED", "Akun SSO Anda belum terdaftar di CMMS. Hubungi Administrator IT untuk provisioning peran.", nil)
			return
		}
		response.Fail(w, http.StatusInternalServerError, "AUTH_STORE_ERROR", "Gagal memetakan akun CMMS untuk SSO.", nil)
		return
	}

	uid := user.ID
	if !user.IsActive {
		_ = h.repo.InsertLoginLog(ctx, &uid, identity.Email, false, "ACCOUNT_INACTIVE", ipAddr, userAgent, now)
		writeAuthError(w, http.StatusForbidden, authErrorPayload{
			Code:    "ACCOUNT_INACTIVE",
			Message: "Akun CMMS Anda berstatus nonaktif. Hubungi Administrator IT.",
		})
		return
	}

	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		lockoutMinutes := int(math.Ceil(h.cfg.LockoutDuration.Minutes()))
		_ = h.repo.InsertLoginLog(ctx, &uid, identity.Email, false, "ACCOUNT_LOCKED", ipAddr, userAgent, now)
		writeAuthError(w, http.StatusLocked, authErrorPayload{
			Code:           "ACCOUNT_LOCKED",
			Message:        fmt.Sprintf("Akun dikunci sementara selama %d menit (URS 1.1).", lockoutMinutes),
			LockedUntil:    user.LockedUntil.In(wibLocation()).Format(time.RFC3339),
			LockoutMinutes: intPtr(lockoutMinutes),
		})
		return
	}

	if err := h.repo.RecordLoginSuccess(ctx, user.ID, now); err != nil {
		response.Fail(w, http.StatusInternalServerError, "AUTH_UPDATE_ERROR", "Gagal memperbarui waktu login pengguna.", nil)
		return
	}
	user.LastLoginAt = &now

	_ = h.repo.InsertLoginLog(ctx, &uid, identity.Email, true, "", ipAddr, userAgent, now)
	_ = h.audit.RecordAudit(ctx, middleware.AuditEntry{
		ActorID:     user.ID,
		ActorName:   user.FullName,
		ActorRole:   string(user.Role),
		Action:      "CREATE",
		EntityType:  "OAUTH_SESSION",
		EntityID:    user.ID,
		ReferenceNo: "OAUTH:" + identity.Provider,
		Reason:      fmt.Sprintf("Autentikasi SSO OAuth2/OIDC berhasil melalui provider %s", identity.Provider),
		AfterData: map[string]any{
			"provider": identity.Provider,
			"subject":  identity.Subject,
			"email":    user.Email,
		},
		IPAddress: ipAddr,
	})

	loginResp, err := h.issueSession(w, r, user, "oauth2", identity.Provider)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, "TOKEN_ISSUE_FAILED", "Gagal menerbitkan sesi JWT CMMS.", nil)
		return
	}

	response.JSON(w, http.StatusOK, loginResp)
}

// ============================================================================
// URS 1.2 RBAC Users & Scopes Endpoints
// ============================================================================

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := h.repo.ListUsers(r.Context(), userFilter{
		Role:     q.Get("role"),
		Division: q.Get("division"),
		Search:   firstNonEmptyStr(q.Get("search"), q.Get("q")),
	})
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, "USERS_LIST_FAILED", "Gagal membaca daftar pengguna CMMS.", nil)
		return
	}
	response.JSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": len(items),
	})
}

func (h *Handler) GetUserScopes(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.ActorFromContext(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan (URS 1.1).", nil)
		return
	}

	targetID := strings.TrimSpace(r.PathValue("id"))
	if targetID == "" {
		response.Fail(w, http.StatusBadRequest, "INVALID_USER_ID", "ID pengguna wajib disertakan.", nil)
		return
	}

	isSelf := actor.UserID == targetID
	isPrivileged := actor.Role == domain.RoleAdministrator || actor.Role == domain.RoleManager || actor.Role == domain.RoleSupervisor
	if !isSelf && !isPrivileged {
		_ = h.audit.RecordAudit(r.Context(), middleware.AuditEntry{
			ActorID:     actor.UserID,
			ActorName:   actor.FullName,
			ActorRole:   string(actor.Role),
			Action:      "ACCESS_DENIED",
			EntityType:  "USER_SCOPE",
			EntityID:    targetID,
			ReferenceNo: "SCOPE_READ_DENIED",
			Reason:      fmt.Sprintf("Peran %s tidak berwenang melihat cakupan pengguna %s (URS 1.2c)", actor.Role, targetID),
			IPAddress:   middleware.ClientIP(r),
		})
		response.Fail(w, http.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki kewenangan melihat cakupan pengguna lain (URS 1.2).", nil)
		return
	}

	user, err := h.repo.FindUserByID(r.Context(), targetID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			response.Fail(w, http.StatusNotFound, "USER_NOT_FOUND", "Pengguna tidak ditemukan.", nil)
			return
		}
		response.Fail(w, http.StatusInternalServerError, "USER_SCOPE_FETCH_FAILED", "Gagal memuat cakupan pengguna.", nil)
		return
	}

	response.JSON(w, http.StatusOK, UserScopesResponse{
		UserID:   user.ID,
		Username: user.Username,
		FullName: user.FullName,
		Role:     user.Role,
		Scopes:   user.Scopes,
	})
}

func (h *Handler) UpdateUserScopes(w http.ResponseWriter, r *http.Request) {
	actor, ok := middleware.ActorFromContext(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan (URS 1.1).", nil)
		return
	}

	targetID := strings.TrimSpace(r.PathValue("id"))
	if targetID == "" {
		response.Fail(w, http.StatusBadRequest, "INVALID_USER_ID", "ID pengguna wajib disertakan.", nil)
		return
	}

	var req UpdateScopesRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&req); err != nil {
		response.Fail(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Format pembaruan cakupan tidak valid.", nil)
		return
	}

	user, err := h.repo.FindUserByID(r.Context(), targetID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			response.Fail(w, http.StatusNotFound, "USER_NOT_FOUND", "Pengguna tidak ditemukan.", nil)
			return
		}
		response.Fail(w, http.StatusInternalServerError, "USER_FETCH_FAILED", "Gagal membaca data pengguna.", nil)
		return
	}

	beforeScopes, afterScopes, err := h.repo.ReplaceUserScopes(r.Context(), targetID, req.Scopes)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidDivision):
			response.Fail(w, http.StatusBadRequest, "INVALID_DIVISION", "Kode divisi tidak valid. Gunakan MAINTENANCE, UTILITY, BUILDING, atau SPARE_PART.", nil)
		case errors.Is(err, ErrDuplicateScope):
			response.Fail(w, http.StatusConflict, "DUPLICATE_SCOPE", "Kombinasi divisi dan area duplikat dalam satu permintaan.", nil)
		default:
			response.Fail(w, http.StatusInternalServerError, "SCOPE_UPDATE_FAILED", "Gagal menyimpan perubahan cakupan pengguna.", nil)
		}
		return
	}

	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = fmt.Sprintf("Pembaruan matriks cakupan divisi/izin untuk %s (URS 1.2)", user.Username)
	}

	_ = h.audit.RecordAudit(r.Context(), middleware.AuditEntry{
		ActorID:     actor.UserID,
		ActorName:   actor.FullName,
		ActorRole:   string(actor.Role),
		Action:      "UPDATE",
		EntityType:  "USER_SCOPE",
		EntityID:    user.ID,
		ReferenceNo: "SCOPE-" + user.EmployeeID,
		Reason:      reason,
		BeforeData:  map[string]any{"scopes": beforeScopes},
		AfterData:   map[string]any{"scopes": afterScopes},
		IPAddress:   middleware.ClientIP(r),
	})

	response.JSON(w, http.StatusOK, UserScopesResponse{
		UserID:   user.ID,
		Username: user.Username,
		FullName: user.FullName,
		Role:     user.Role,
		Scopes:   afterScopes,
	})
}

// ============================================================================
// URS 1.4 Immutable ALCOA Audit Trail Endpoint
// ============================================================================

func (h *Handler) ListAuditTrails(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := middleware.AuditFilter{
		Action:     q.Get("action"),
		EntityType: q.Get("entity_type"),
		EntityID:   q.Get("entity_id"),
		ActorRole:  q.Get("actor_role"),
		Search:     firstNonEmptyStr(q.Get("search"), q.Get("q")),
	}
	if v := strings.TrimSpace(q.Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			filter.Limit = n
		}
	}
	if v := strings.TrimSpace(q.Get("offset")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			filter.Offset = n
		}
	}
	if v := strings.TrimSpace(q.Get("from")); v != "" {
		if parsed, ok := parseFilterTime(v, false); ok {
			filter.From = &parsed
		}
	}
	if v := strings.TrimSpace(q.Get("to")); v != "" {
		if parsed, ok := parseFilterTime(v, true); ok {
			filter.To = &parsed
		}
	}

	items, total, err := h.audit.ListAudits(r.Context(), filter)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, "AUDIT_QUERY_FAILED", "Gagal membaca catatan audit trail ALCOA.", nil)
		return
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"module":    "core-audit-trail",
		"urs_ref":   []string{"1.4", "ALCOA-1.1", "ALCOA-1.4"},
		"immutable": true,
		"items":     items,
		"total":     total,
		"limit":     limit,
		"offset":    filter.Offset,
	})
}

// ============================================================================
// Session & Helper Utilities
// ============================================================================

func (h *Handler) issueSession(w http.ResponseWriter, r *http.Request, user *userRecord, authMethod, provider string) (LoginResponse, error) {
	actor := buildActorFromUser(user, authMethod)
	token, _, expiresAt, err := h.tokens.Sign(actor, h.cfg.SessionTimeout)
	if err != nil {
		return LoginResponse{}, err
	}

	maxAge := int(h.cfg.SessionTimeout.Seconds())
	if maxAge <= 0 {
		maxAge = 3600
	}

	http.SetCookie(w, &http.Cookie{
		Name:     middleware.SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.isSecureCookie(r),
		MaxAge:   maxAge,
		Expires:  expiresAt,
	})

	timeoutMin := int(math.Ceil(h.cfg.SessionTimeout.Minutes()))
	if timeoutMin <= 0 {
		timeoutMin = 60
	}

	return LoginResponse{
		User:                  user.toAuthUser(),
		AccessToken:           token,
		TokenType:             "Bearer",
		ExpiresAt:             expiresAt.In(wibLocation()).Format(time.RFC3339),
		SessionTimeoutMinutes: timeoutMin,
		Provider:              provider,
		AuthMethod:            authMethod,
	}, nil
}

func buildActorFromUser(user *userRecord, authMethod string) middleware.Actor {
	divSeen := make(map[domain.DivisionCode]struct{}, len(user.Scopes))
	divs := make([]domain.DivisionCode, 0, len(user.Scopes))
	actorScopes := make([]middleware.ActorScope, 0, len(user.Scopes))
	var canApprove, canVerify, canExport bool

	for _, sc := range user.Scopes {
		if _, ok := divSeen[sc.DivisionCode]; !ok {
			divSeen[sc.DivisionCode] = struct{}{}
			divs = append(divs, sc.DivisionCode)
		}
		if sc.CanApprove {
			canApprove = true
		}
		if sc.CanVerify {
			canVerify = true
		}
		if sc.CanExport {
			canExport = true
		}
		areaCode := ""
		if sc.AreaCode != nil {
			areaCode = *sc.AreaCode
		}
		actorScopes = append(actorScopes, middleware.ActorScope{
			DivisionCode: sc.DivisionCode,
			AreaCode:     areaCode,
			CanApprove:   sc.CanApprove,
			CanVerify:    sc.CanVerify,
			CanExport:    sc.CanExport,
		})
	}

	return middleware.Actor{
		UserID:     user.ID,
		EmployeeID: user.EmployeeID,
		Username:   user.Username,
		FullName:   user.FullName,
		Email:      user.Email,
		Role:       user.Role,
		Divisions:  divs,
		Scopes:     actorScopes,
		CanApprove: canApprove,
		CanVerify:  canVerify,
		CanExport:  canExport,
		AuthMethod: authMethod,
	}
}

func (h *Handler) isSecureCookie(r *http.Request) bool {
	if strings.EqualFold(h.cfg.AppEnv, "production") {
		return true
	}
	if r != nil && r.TLS != nil {
		return true
	}
	return r != nil && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func parseFilterTime(raw string, endOfDay bool) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, true
	}
	if t, err := time.ParseInLocation("2006-01-02", raw, wibLocation()); err == nil {
		if endOfDay {
			return t.Add(24*time.Hour - time.Nanosecond), true
		}
		return t, true
	}
	return time.Time{}, false
}

func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
