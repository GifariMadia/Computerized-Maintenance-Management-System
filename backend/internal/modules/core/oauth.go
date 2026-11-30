package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/config"
)

const oauthStateTTL = 10 * time.Minute

var (
	ErrOAuthProviderNotFound = errors.New("oauth provider not found")
	ErrOAuthProviderDisabled = errors.New("oauth provider disabled")
	ErrInvalidRedirectURI    = errors.New("invalid redirect_uri")
	ErrInvalidOAuthState     = errors.New("invalid or expired oauth state")
	ErrInvalidOAuthCode      = errors.New("invalid oauth authorization code")
	ErrInvalidPKCEVerifier   = errors.New("invalid pkce code_verifier")
)

// OAuthProviderInfo describes a configured SSO/OAuth2 provider for GET /api/v1/auth/oauth/providers.
type OAuthProviderInfo struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Protocol    string   `json:"protocol"`
	Issuer      string   `json:"issuer"`
	Scopes      []string `json:"scopes"`
	Enabled     bool     `json:"enabled"`
	PilotMode   bool     `json:"pilot_mode"`
	Status      string   `json:"status"`
	Description string   `json:"description"`
}

type oauthProviderConfig struct {
	Info         OAuthProviderInfo
	AuthEndpoint string
	TokenURL     string
	UserInfoURL  string
	ClientID     string
	ClientSecret string
}

// OAuthStartResponse is returned by GET /api/v1/auth/oauth/{provider}/start.
type OAuthStartResponse struct {
	Provider            string `json:"provider"`
	ProviderName        string `json:"provider_name"`
	AuthorizationURL    string `json:"authorization_url"`
	State               string `json:"state"`
	Nonce               string `json:"nonce"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	RedirectURI         string `json:"redirect_uri"`
	ExpiresAt           string `json:"expires_at"`
	PilotMode           bool   `json:"pilot_mode"`
	PilotCodeHint       string `json:"pilot_code_hint,omitempty"`
}

// OAuthCallbackRequest is submitted to POST /api/v1/auth/oauth/{provider}/callback.
type OAuthCallbackRequest struct {
	State        string `json:"state"`
	Code         string `json:"code"`
	CodeVerifier string `json:"code_verifier,omitempty"`
	Email        string `json:"email,omitempty"`
}

type oauthStateRecord struct {
	Provider      string
	CodeVerifier  string
	CodeChallenge string
	ClientPKCE    bool
	Nonce         string
	RedirectURI   string
	CreatedAt     time.Time
	ExpiresAt     time.Time
}

type oauthIdentity struct {
	Email    string
	Subject  string
	Provider string
}

// OAuthManager manages OIDC/OAuth2 providers, PKCE/state issuance, and callback verification.
type OAuthManager struct {
	providers      map[string]oauthProviderConfig
	providerOrder  []string
	allowedOrigins []string
	defaultBase    string
	now            func() time.Time
	httpClient     *http.Client

	mu     sync.Mutex
	states map[string]oauthStateRecord
}

func NewOAuthManager(cfg config.Config) *OAuthManager {
	entraTenant := cfg.OAuthEntraTenantID
	if entraTenant == "" {
		entraTenant = "bintangtoedjoe-pilot-tenant"
	}
	entraIssuer := fmt.Sprintf("https://login.microsoftonline.com/%s/v2.0", entraTenant)
	entraPilot := strings.TrimSpace(cfg.OAuthEntraClientSecret) == ""
	entraStatus := "CONFIG_REQUIRED"
	if cfg.OAuthEntraEnabled {
		if entraPilot {
			entraStatus = "PILOT_READY"
		} else {
			entraStatus = "CONNECTED"
		}
	}

	googlePilot := strings.TrimSpace(cfg.OAuthGoogleClientSecret) == ""
	googleStatus := "CONFIG_REQUIRED"
	if cfg.OAuthGoogleEnabled {
		if googlePilot {
			googleStatus = "PILOT_READY"
		} else {
			googleStatus = "CONNECTED"
		}
	}

	corpIssuer := cfg.OAuthCorporateOIDCIssuer
	if corpIssuer == "" {
		corpIssuer = "https://sso.bintangtoedjoe.internal/realms/cmms"
	}
	corpPilot := strings.TrimSpace(cfg.OAuthCorporateOIDCClientSecret) == ""
	corpStatus := "CONFIG_REQUIRED"
	if cfg.OAuthCorporateOIDCEnabled {
		if corpPilot {
			corpStatus = "PILOT_READY"
		} else {
			corpStatus = "CONNECTED"
		}
	}

	providers := map[string]oauthProviderConfig{
		"entra_id": {
			Info: OAuthProviderInfo{
				ID:          "entra_id",
				Name:        "Microsoft Entra ID (Corporate SSO)",
				Protocol:    "OIDC / OAuth2 PKCE (S256)",
				Issuer:      entraIssuer,
				Scopes:      []string{"openid", "profile", "email"},
				Enabled:     cfg.OAuthEntraEnabled,
				PilotMode:   entraPilot,
				Status:      entraStatus,
				Description: "Autentikasi akun korporat PT Bintang Toedjoe (Microsoft 365 / Entra ID).",
			},
			AuthEndpoint: fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/authorize", entraTenant),
			TokenURL:     fmt.Sprintf("https://login.microsoftonline.com/%s/oauth2/v2.0/token", entraTenant),
			UserInfoURL:  "https://graph.microsoft.com/oidc/userinfo",
			ClientID:     cfg.OAuthEntraClientID,
			ClientSecret: cfg.OAuthEntraClientSecret,
		},
		"google_workspace": {
			Info: OAuthProviderInfo{
				ID:          "google_workspace",
				Name:        "Google Workspace SSO",
				Protocol:    "OIDC / OAuth2 PKCE (S256)",
				Issuer:      "https://accounts.google.com",
				Scopes:      []string{"openid", "profile", "email"},
				Enabled:     cfg.OAuthGoogleEnabled,
				PilotMode:   googlePilot,
				Status:      googleStatus,
				Description: "Login terfederasi menggunakan akun Google Workspace internal.",
			},
			AuthEndpoint: "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL:     "https://oauth2.googleapis.com/token",
			UserInfoURL:  "https://openidconnect.googleapis.com/v1/userinfo",
			ClientID:     cfg.OAuthGoogleClientID,
			ClientSecret: cfg.OAuthGoogleClientSecret,
		},
		"corporate_oidc": {
			Info: OAuthProviderInfo{
				ID:          "corporate_oidc",
				Name:        "Internal OIDC Identity Provider",
				Protocol:    "OIDC / OAuth2 PKCE (S256)",
				Issuer:      corpIssuer,
				Scopes:      []string{"openid", "profile", "email"},
				Enabled:     cfg.OAuthCorporateOIDCEnabled,
				PilotMode:   corpPilot,
				Status:      corpStatus,
				Description: "Penyedia identitas OIDC on-premise (Keycloak/ADFS) untuk jaringan internal pabrik.",
			},
			AuthEndpoint: corpIssuer + "/protocol/openid-connect/auth",
			TokenURL:     corpIssuer + "/protocol/openid-connect/token",
			UserInfoURL:  corpIssuer + "/protocol/openid-connect/userinfo",
			ClientID:     cfg.OAuthCorporateOIDCClientID,
			ClientSecret: cfg.OAuthCorporateOIDCClientSecret,
		},
	}

	defaultBase := strings.TrimRight(strings.TrimSpace(cfg.OAuthDefaultRedirectBase), "/")
	if defaultBase == "" {
		defaultBase = "http://localhost:3000"
	}

	allowed := make([]string, 0, len(cfg.CORSAllowedOrigins)+1)
	allowed = append(allowed, defaultBase)
	for _, o := range cfg.CORSAllowedOrigins {
		if trimmed := strings.TrimRight(strings.TrimSpace(o), "/"); trimmed != "" && trimmed != "*" {
			allowed = append(allowed, trimmed)
		}
	}

	return &OAuthManager{
		providers:      providers,
		providerOrder:  []string{"entra_id", "google_workspace", "corporate_oidc"},
		allowedOrigins: allowed,
		defaultBase:    defaultBase,
		now:            time.Now,
		httpClient:     &http.Client{Timeout: 8 * time.Second},
		states:         make(map[string]oauthStateRecord),
	}
}

func (m *OAuthManager) ListProviders() []OAuthProviderInfo {
	out := make([]OAuthProviderInfo, 0, len(m.providerOrder))
	for _, id := range m.providerOrder {
		if p, ok := m.providers[id]; ok {
			out = append(out, p.Info)
		}
	}
	return out
}

func (m *OAuthManager) getProvider(providerID string) (oauthProviderConfig, error) {
	id := strings.ToLower(strings.TrimSpace(providerID))
	p, ok := m.providers[id]
	if !ok {
		return oauthProviderConfig{}, ErrOAuthProviderNotFound
	}
	if !p.Info.Enabled {
		return oauthProviderConfig{}, ErrOAuthProviderDisabled
	}
	return p, nil
}

// Start generates a cryptographically random PKCE S256 verifier/challenge (or binds a valid
// client-supplied S256 code_challenge), state, and nonce.
func (m *OAuthManager) Start(providerID, rawRedirectURI, clientCodeChallenge string) (OAuthStartResponse, error) {
	p, err := m.getProvider(providerID)
	if err != nil {
		return OAuthStartResponse{}, err
	}

	redirectURI, err := m.validateRedirectURI(p.Info.ID, rawRedirectURI)
	if err != nil {
		return OAuthStartResponse{}, err
	}

	state, err := randomURLToken(32)
	if err != nil {
		return OAuthStartResponse{}, fmt.Errorf("generate oauth state: %w", err)
	}
	nonce, err := randomURLToken(24)
	if err != nil {
		return OAuthStartResponse{}, fmt.Errorf("generate oauth nonce: %w", err)
	}

	var codeVerifier, codeChallenge string
	clientPKCE := false
	if cc := strings.TrimSpace(clientCodeChallenge); cc != "" {
		if len(cc) < 43 || len(cc) > 128 {
			return OAuthStartResponse{}, ErrInvalidPKCEVerifier
		}
		codeChallenge = cc
		clientPKCE = true
	} else {
		codeVerifier, err = randomURLToken(32)
		if err != nil {
			return OAuthStartResponse{}, fmt.Errorf("generate pkce verifier: %w", err)
		}
		codeChallenge = computePKCES256(codeVerifier)
	}

	now := m.now().UTC()
	expiresAt := now.Add(oauthStateTTL)

	m.mu.Lock()
	for k, v := range m.states {
		if !v.ExpiresAt.After(now) {
			delete(m.states, k)
		}
	}
	m.states[state] = oauthStateRecord{
		Provider:      p.Info.ID,
		CodeVerifier:  codeVerifier,
		CodeChallenge: codeChallenge,
		ClientPKCE:    clientPKCE,
		Nonce:         nonce,
		RedirectURI:   redirectURI,
		CreatedAt:     now,
		ExpiresAt:     expiresAt,
	}
	m.mu.Unlock()

	authURL, err := url.Parse(p.AuthEndpoint)
	if err != nil {
		return OAuthStartResponse{}, fmt.Errorf("invalid provider auth endpoint: %w", err)
	}
	q := authURL.Query()
	q.Set("client_id", p.ClientID)
	q.Set("response_type", "code")
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", strings.Join(p.Info.Scopes, " "))
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", codeChallenge)
	q.Set("code_challenge_method", "S256")
	authURL.RawQuery = q.Encode()

	resp := OAuthStartResponse{
		Provider:            p.Info.ID,
		ProviderName:        p.Info.Name,
		AuthorizationURL:    authURL.String(),
		State:               state,
		Nonce:               nonce,
		CodeChallenge:       codeChallenge,
		CodeChallengeMethod: "S256",
		RedirectURI:         redirectURI,
		ExpiresAt:           expiresAt.In(wibLocation()).Format(time.RFC3339),
		PilotMode:           p.Info.PilotMode,
	}
	if p.Info.PilotMode {
		resp.PilotCodeHint = "pilot-code-admin"
	}
	return resp, nil
}

// Complete atomically consumes the OAuth state, validates PKCE & authorization code,
// and resolves the external identity (email) for CMMS user mapping.
func (m *OAuthManager) Complete(ctx context.Context, providerID string, req OAuthCallbackRequest) (oauthIdentity, error) {
	p, err := m.getProvider(providerID)
	if err != nil {
		return oauthIdentity{}, err
	}

	state := strings.TrimSpace(req.State)
	code := strings.TrimSpace(req.Code)
	if state == "" {
		return oauthIdentity{}, ErrInvalidOAuthState
	}
	if code == "" {
		return oauthIdentity{}, ErrInvalidOAuthCode
	}

	now := m.now().UTC()
	m.mu.Lock()
	rec, exists := m.states[state]
	if exists {
		// Single-use: consume immediately to prevent replay attacks.
		delete(m.states, state)
	}
	m.mu.Unlock()

	if !exists || rec.Provider != p.Info.ID || !rec.ExpiresAt.After(now) {
		return oauthIdentity{}, ErrInvalidOAuthState
	}

	// Verify PKCE code_verifier whenever client-initiated PKCE was used or caller passes one explicitly.
	verifier := strings.TrimSpace(req.CodeVerifier)
	if rec.ClientPKCE && verifier == "" {
		return oauthIdentity{}, ErrInvalidPKCEVerifier
	}
	if verifier != "" {
		gotChallenge := computePKCES256(verifier)
		if subtle.ConstantTimeCompare([]byte(gotChallenge), []byte(rec.CodeChallenge)) != 1 {
			return oauthIdentity{}, ErrInvalidPKCEVerifier
		}
		if rec.CodeVerifier == "" {
			rec.CodeVerifier = verifier
		}
	}

	if !p.Info.PilotMode {
		return m.exchangeLiveToken(ctx, p, code, rec)
	}

	// Pilot offline/LAN mode requires an explicit pilot authorization code prefix.
	if !strings.HasPrefix(code, "pilot-") {
		return oauthIdentity{}, ErrInvalidOAuthCode
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" {
		switch code {
		case "pilot-code-admin", "pilot-admin":
			email = "gifari.madia@bintangtoedjoe.com"
		case "pilot-code-supervisor", "pilot-supervisor":
			email = "budi.santoso@bintangtoedjoe.com"
		case "pilot-code-technician", "pilot-technician":
			email = "andi.pratama@bintangtoedjoe.com"
		case "pilot-code-manager", "pilot-manager":
			email = "rainer.wijaya@bintangtoedjoe.com"
		case "pilot-code-inspector", "pilot-inspector":
			email = "lovi.elec@bintangtoedjoe.com"
		case "pilot-code-sparepart", "pilot-sparepart":
			email = "siti.rahma@bintangtoedjoe.com"
		default:
			if strings.HasPrefix(code, "pilot-email:") {
				email = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(code, "pilot-email:")))
			} else {
				return oauthIdentity{}, ErrInvalidOAuthCode
			}
		}
	}

	if email == "" || !strings.Contains(email, "@") {
		return oauthIdentity{}, ErrInvalidOAuthCode
	}

	return oauthIdentity{
		Email:    email,
		Subject:  fmt.Sprintf("%s:%s", p.Info.ID, email),
		Provider: p.Info.ID,
	}, nil
}

func (m *OAuthManager) exchangeLiveToken(ctx context.Context, p oauthProviderConfig, code string, rec oauthStateRecord) (oauthIdentity, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", p.ClientID)
	form.Set("client_secret", p.ClientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", rec.RedirectURI)
	form.Set("code_verifier", rec.CodeVerifier)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return oauthIdentity{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res, err := m.httpClient.Do(req)
	if err != nil {
		return oauthIdentity{}, fmt.Errorf("oauth token exchange failed: %w", err)
	}
	defer res.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return oauthIdentity{}, ErrInvalidOAuthCode
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return oauthIdentity{}, ErrInvalidOAuthCode
	}
	if tokenResp.AccessToken == "" {
		return oauthIdentity{}, ErrInvalidOAuthCode
	}

	userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, p.UserInfoURL, nil)
	if err != nil {
		return oauthIdentity{}, err
	}
	userReq.Header.Set("Authorization", "Bearer "+tokenResp.AccessToken)

	userRes, err := m.httpClient.Do(userReq)
	if err != nil {
		return oauthIdentity{}, fmt.Errorf("oauth userinfo request failed: %w", err)
	}
	defer userRes.Body.Close()

	userBody, _ := io.ReadAll(io.LimitReader(userRes.Body, 1<<20))
	if userRes.StatusCode < 200 || userRes.StatusCode >= 300 {
		return oauthIdentity{}, ErrInvalidOAuthCode
	}

	var userInfo struct {
		Sub   string `json:"sub"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal(userBody, &userInfo); err != nil || strings.TrimSpace(userInfo.Email) == "" {
		return oauthIdentity{}, ErrInvalidOAuthCode
	}

	return oauthIdentity{
		Email:    strings.ToLower(strings.TrimSpace(userInfo.Email)),
		Subject:  userInfo.Sub,
		Provider: p.Info.ID,
	}, nil
}

// validateRedirectURI strictly prevents open-redirect attacks by permitting only:
// 1. Default configured base redirect URI when raw is empty
// 2. Relative internal paths starting with single "/" (blocking "//" and "/\")
// 3. Absolute http/https URLs whose scheme+host matches an allowed origin.
func (m *OAuthManager) validateRedirectURI(providerID, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fmt.Sprintf("%s/login?oauth_provider=%s", m.defaultBase, url.QueryEscape(providerID)), nil
	}

	if strings.HasPrefix(trimmed, "/") {
		if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/\\") || strings.ContainsAny(trimmed, "\r\n") {
			return "", ErrInvalidRedirectURI
		}
		return m.defaultBase + trimmed, nil
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", ErrInvalidRedirectURI
	}
	if parsed.User != nil {
		return "", ErrInvalidRedirectURI
	}

	candidateOrigin := strings.ToLower(parsed.Scheme + "://" + parsed.Host)
	for _, allowed := range m.allowedOrigins {
		allowedParsed, err := url.Parse(allowed)
		if err != nil || allowedParsed.Host == "" {
			continue
		}
		if strings.ToLower(allowedParsed.Scheme+"://"+allowedParsed.Host) == candidateOrigin {
			return parsed.String(), nil
		}
	}

	return "", ErrInvalidRedirectURI
}

func randomURLToken(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func computePKCES256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
