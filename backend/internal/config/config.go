package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	fallbackJWTSecretOnce sync.Once
	fallbackJWTSecret     string
)

// Config holds runtime configuration for the CMMS API server.
type Config struct {
	AppEnv                   string
	Port                     string
	DatabaseURL              string
	Timezone                 string
	JWTSecret                string
	MaxFailedLoginAttempt    int
	LockoutDuration          time.Duration
	SessionTimeout           time.Duration
	CORSAllowedOrigins       []string
	AssetRegistrationPreview bool

	// OAuth2 / OIDC SSO pilot configuration (optional, safe defaults)
	OAuthDefaultRedirectBase       string
	OAuthEntraEnabled              bool
	OAuthEntraTenantID             string
	OAuthEntraClientID             string
	OAuthEntraClientSecret         string
	OAuthGoogleEnabled             bool
	OAuthGoogleClientID            string
	OAuthGoogleClientSecret        string
	OAuthCorporateOIDCEnabled      bool
	OAuthCorporateOIDCIssuer       string
	OAuthCorporateOIDCClientID     string
	OAuthCorporateOIDCClientSecret string

	// MinIO / S3-compatible document storage (URS Bab 3 Interfaces)
	MinIOEndpoint  string // Internal Docker/service endpoint, e.g. minio:9000
	MinIOPublicURL string // Browser-accessible base URL, e.g. http://localhost:9000
	MinIOAccessKey string
	MinIOSecretKey string
	MinIOBucket    string
	MinIOUseSSL    bool
}

func Load() Config {
	accessKey := firstNonEmpty(os.Getenv("MINIO_ACCESS_KEY"), os.Getenv("MINIO_ROOT_USER"))
	secretKey := firstNonEmpty(os.Getenv("MINIO_SECRET_KEY"), os.Getenv("MINIO_ROOT_PASSWORD"))

	return Config{
		AppEnv:                   getEnv("APP_ENV", "development"),
		AssetRegistrationPreview: getEnv("APP_ENV", "development") == "development" && getEnv("ASSET_REGISTRATION_PREVIEW", "") == "true",
		Port:                     getEnv("BACKEND_PORT", "8080"),
		DatabaseURL:              strings.TrimSpace(os.Getenv("DATABASE_URL")),
		Timezone:                 getEnv("TZ", "Asia/Jakarta"),
		JWTSecret:                strings.TrimSpace(os.Getenv("JWT_SECRET")),
		MaxFailedLoginAttempt:    getEnvInt("AUTH_MAX_FAILED_ATTEMPTS", 3),
		LockoutDuration:          time.Duration(getEnvInt("AUTH_LOCKOUT_MINUTES", 15)) * time.Minute,
		SessionTimeout:           time.Duration(getEnvInt("SESSION_TIMEOUT_MINUTES", 60)) * time.Minute,
		CORSAllowedOrigins:       parseCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000")),

		OAuthDefaultRedirectBase:       strings.TrimRight(getEnv("OAUTH_REDIRECT_BASE", "http://localhost:3000"), "/"),
		OAuthEntraEnabled:              getEnvBool("OAUTH_ENTRA_ENABLED", true),
		OAuthEntraTenantID:             getEnv("OAUTH_ENTRA_TENANT_ID", "bintangtoedjoe-pilot-tenant"),
		OAuthEntraClientID:             getEnv("OAUTH_ENTRA_CLIENT_ID", "cmms-bt-pulogadung-pilot"),
		OAuthEntraClientSecret:         strings.TrimSpace(os.Getenv("OAUTH_ENTRA_CLIENT_SECRET")),
		OAuthGoogleEnabled:             getEnvBool("OAUTH_GOOGLE_ENABLED", true),
		OAuthGoogleClientID:            getEnv("OAUTH_GOOGLE_CLIENT_ID", "cmms-bt-google-pilot.apps.googleusercontent.com"),
		OAuthGoogleClientSecret:        strings.TrimSpace(os.Getenv("OAUTH_GOOGLE_CLIENT_SECRET")),
		OAuthCorporateOIDCEnabled:      getEnvBool("OAUTH_CORPORATE_OIDC_ENABLED", false),
		OAuthCorporateOIDCIssuer:       strings.TrimRight(getEnv("OAUTH_CORPORATE_OIDC_ISSUER", "https://sso.bintangtoedjoe.internal/realms/cmms"), "/"),
		OAuthCorporateOIDCClientID:     getEnv("OAUTH_CORPORATE_OIDC_CLIENT_ID", "cmms-pulogadung"),
		OAuthCorporateOIDCClientSecret: strings.TrimSpace(os.Getenv("OAUTH_CORPORATE_OIDC_CLIENT_SECRET")),

		MinIOEndpoint:  strings.TrimSpace(os.Getenv("MINIO_ENDPOINT")),
		MinIOPublicURL: strings.TrimRight(strings.TrimSpace(os.Getenv("MINIO_PUBLIC_URL")), "/"),
		MinIOAccessKey: strings.TrimSpace(accessKey),
		MinIOSecretKey: strings.TrimSpace(secretKey),
		MinIOBucket:    getEnv("MINIO_BUCKET", "cmms-documents"),
		MinIOUseSSL:    getEnvBool("MINIO_USE_SSL", false),
	}
}

// EffectiveJWTSecret returns JWTSecret when configured, or an ephemeral process-local
// random 256-bit key for isolated unit tests and local pilot runs without .env.
func (c Config) EffectiveJWTSecret() string {
	if c.JWTSecret != "" {
		return c.JWTSecret
	}
	fallbackJWTSecretOnce.Do(func() {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			fallbackJWTSecret = "cmms-bintang-toedjoe-pulogadung-pilot-jwt-fallback-key"
			return
		}
		fallbackJWTSecret = hex.EncodeToString(buf)
	})
	return fallbackJWTSecret
}

// Validate enforces fail-fast checks so weak or missing secrets are caught at startup.
func (c Config) Validate() error {
	var missing []string
	if c.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if c.JWTSecret == "" {
		missing = append(missing, "JWT_SECRET")
	} else if len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET must be at least 32 characters long")
	}
	if c.MinIOEndpoint != "" {
		if c.MinIOAccessKey == "" {
			missing = append(missing, "MINIO_ACCESS_KEY (or MINIO_ROOT_USER)")
		}
		if c.MinIOSecretKey == "" {
			missing = append(missing, "MINIO_SECRET_KEY (or MINIO_ROOT_PASSWORD)")
		}
		if c.MinIOBucket == "" {
			missing = append(missing, "MINIO_BUCKET")
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	return nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func getEnvInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func parseCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimRight(strings.TrimSpace(p), "/"); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
