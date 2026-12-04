package core

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

// AuthScope matches frontend/src/lib/types.ts AuthScope exactly.
type AuthScope struct {
	ID           string              `json:"id,omitempty"`
	DivisionCode domain.DivisionCode `json:"division_code"`
	DivisionName string              `json:"division_name"`
	AreaCode     *string             `json:"area_code"`
	AreaName     *string             `json:"area_name"`
	CanApprove   bool                `json:"can_approve"`
	CanVerify    bool                `json:"can_verify"`
	CanExport    bool                `json:"can_export"`
}

// AuthUser matches frontend/src/lib/types.ts AuthUser exactly.
type AuthUser struct {
	ID          string      `json:"id"`
	EmployeeID  string      `json:"employee_id"`
	Username    string      `json:"username"`
	FullName    string      `json:"full_name"`
	Email       string      `json:"email"`
	Role        domain.Role `json:"role"`
	IsActive    bool        `json:"is_active,omitempty"`
	Scopes      []AuthScope `json:"scopes"`
	LastLoginAt *string     `json:"last_login_at"`
}

// LoginRequest matches frontend/src/lib/types.ts LoginRequest.
type LoginRequest struct {
	Identifier string `json:"identifier"`
	Password   string `json:"password"`
	RememberMe bool   `json:"remember_me,omitempty"`
}

// LoginResponse matches frontend/src/lib/types.ts LoginResponse (plus Bearer token fields).
type LoginResponse struct {
	User                  AuthUser `json:"user"`
	AccessToken           string   `json:"access_token"`
	TokenType             string   `json:"token_type"`
	ExpiresAt             string   `json:"expires_at"`
	SessionTimeoutMinutes int      `json:"session_timeout_minutes"`
	Provider              string   `json:"provider,omitempty"`
	AuthMethod            string   `json:"auth_method,omitempty"`
}

// LoginLogItem mirrors auth_login_logs (URS 1.1b).
type LoginLogItem struct {
	ID            string  `json:"id"`
	UserID        *string `json:"user_id"`
	UsernameInput string  `json:"username_input"`
	FullName      string  `json:"full_name,omitempty"`
	Succeeded     bool    `json:"succeeded"`
	FailureReason *string `json:"failure_reason"`
	IPAddress     string  `json:"ip_address,omitempty"`
	UserAgent     string  `json:"user_agent,omitempty"`
	OccurredAt    string  `json:"occurred_at"`
}

// AuthPolicySummary exposes active URS 1.1 session/lockout configuration.
type AuthPolicySummary struct {
	MaxFailedAttempts     int    `json:"max_failed_attempts"`
	LockoutMinutes        int    `json:"lockout_minutes"`
	SessionTimeoutMinutes int    `json:"session_timeout_minutes"`
	Timezone              string `json:"timezone"`
}

// ScopeInput is used in PUT /api/v1/core/users/{id}/scopes.
type ScopeInput struct {
	DivisionCode domain.DivisionCode `json:"division_code"`
	AreaCode     string              `json:"area_code,omitempty"`
	CanApprove   bool                `json:"can_approve"`
	CanVerify    bool                `json:"can_verify"`
	CanExport    bool                `json:"can_export"`
}

type UpdateScopesRequest struct {
	Reason string       `json:"reason"`
	Scopes []ScopeInput `json:"scopes"`
}

type UserScopesResponse struct {
	UserID   string      `json:"user_id"`
	Username string      `json:"username"`
	FullName string      `json:"full_name"`
	Role     domain.Role `json:"role"`
	Scopes   []AuthScope `json:"scopes"`
}

// authErrorPayload matches frontend/src/lib/types.ts ApiEnvelope.error (including URS 1.1 lockout fields).
type authErrorPayload struct {
	Code              string            `json:"code"`
	Message           string            `json:"message"`
	Fields            map[string]string `json:"fields,omitempty"`
	RemainingAttempts *int              `json:"remaining_attempts,omitempty"`
	LockedUntil       string            `json:"locked_until,omitempty"`
	LockoutMinutes    *int              `json:"lockout_minutes,omitempty"`
}

type authErrorEnvelope struct {
	Success bool             `json:"success"`
	Error   authErrorPayload `json:"error"`
	Meta    response.Meta    `json:"meta"`
}

func writeAuthError(w http.ResponseWriter, status int, errPayload authErrorPayload) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(authErrorEnvelope{
		Success: false,
		Error:   errPayload,
		Meta: response.Meta{
			TimestampWIB: nowWIB().Format(time.RFC3339),
		},
	})
}

func wibLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

func nowWIB() time.Time {
	return time.Now().In(wibLocation())
}

func formatWIBPtr(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	s := t.In(wibLocation()).Format(time.RFC3339)
	return &s
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	v := s
	return &v
}

func intPtr(v int) *int {
	x := v
	return &x
}
