package middleware

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
)

const auditRecorderContextKey contextKey = "cmms_audit_recorder"

// Allowed ALCOA audit actions matching database/migrations/001_core_auth_rbac_audit.sql CHECK constraint.
var allowedAuditActions = map[string]struct{}{
	"CREATE":        {},
	"UPDATE":        {},
	"CANCEL":        {},
	"APPROVE":       {},
	"REJECT":        {},
	"VERIFY":        {},
	"REWORK":        {},
	"CLOSE":         {},
	"DEACTIVATE":    {},
	"EXPORT":        {},
	"ACCESS_DENIED": {},
	"CORRECTION":    {},
}

// AuditEntry represents a single immutable GxP/ALCOA audit trail record (URS 1.4).
type AuditEntry struct {
	ID          int64     `json:"id"`
	ActorID     string    `json:"actor_id,omitempty"`
	ActorName   string    `json:"actor_name"`
	ActorRole   string    `json:"actor_role"`
	Action      string    `json:"action"`
	EntityType  string    `json:"entity_type"`
	EntityID    string    `json:"entity_id"`
	ReferenceNo string    `json:"reference_no,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	BeforeData  any       `json:"before_data,omitempty"`
	AfterData   any       `json:"after_data,omitempty"`
	IPAddress   string    `json:"ip_address,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// AuditFilter defines query parameters for GET /api/v1/core/audit-trails.
type AuditFilter struct {
	Action     string
	EntityType string
	EntityID   string
	ActorRole  string
	Search     string
	From       *time.Time
	To         *time.Time
	Limit      int
	Offset     int
}

// AuditRecorder is the reusable append-only interface for recording ALCOA audit events.
type AuditRecorder interface {
	RecordAudit(ctx context.Context, entry AuditEntry) error
}

// AuditStore persists immutable audit entries into PostgreSQL when available,
// or into a thread-safe append-only in-memory pilot store when running without DB.
type AuditStore struct {
	db     *sql.DB
	mu     sync.RWMutex
	nextID int64
	items  []AuditEntry
}

var (
	defaultAuditMu       sync.RWMutex
	defaultAuditRecorder AuditRecorder
)

// SetDefaultAuditRecorder configures the fallback AuditRecorder used by middleware
// helpers such as RequireRoles and RequireScope.
func SetDefaultAuditRecorder(rec AuditRecorder) {
	defaultAuditMu.Lock()
	defer defaultAuditMu.Unlock()
	defaultAuditRecorder = rec
}

// DefaultAuditRecorder returns the currently registered fallback AuditRecorder.
func DefaultAuditRecorder() AuditRecorder {
	defaultAuditMu.RLock()
	defer defaultAuditMu.RUnlock()
	return defaultAuditRecorder
}

// WithAuditRecorder binds an AuditRecorder to a request context.
func WithAuditRecorder(ctx context.Context, rec AuditRecorder) context.Context {
	return context.WithValue(ctx, auditRecorderContextKey, rec)
}

// AuditRecorderFromContext resolves an AuditRecorder from context, falling back to DefaultAuditRecorder.
func AuditRecorderFromContext(ctx context.Context) AuditRecorder {
	if rec, ok := ctx.Value(auditRecorderContextKey).(AuditRecorder); ok && rec != nil {
		return rec
	}
	return DefaultAuditRecorder()
}

// NewAuditStore initializes an AuditStore backed by PostgreSQL if store.DB != nil,
// or an append-only in-memory pilot store otherwise.
func NewAuditStore(store *database.Store, seedPilot bool) *AuditStore {
	var db *sql.DB
	if store != nil {
		db = store.DB
	}
	as := &AuditStore{
		db:     db,
		nextID: 1000,
		items:  make([]AuditEntry, 0, 32),
	}
	if db == nil && seedPilot {
		as.seedPilotEntries()
	}
	return as
}

func (s *AuditStore) seedPilotEntries() {
	loc := wibLocation()
	now := time.Now().In(loc)
	seeds := []AuditEntry{
		{
			ActorID:     "11111111-1111-4111-8111-111111111101",
			ActorName:   "Gifari Madia",
			ActorRole:   "ADMINISTRATOR",
			Action:      "CREATE",
			EntityType:  "OAUTH_PROVIDER",
			EntityID:    "entra_id",
			ReferenceNo: "SSO-INIT-001",
			Reason:      "Aktivasi konfigurasi pilot OAuth2/OIDC Microsoft Entra ID untuk CMMS Site Pulogadung",
			AfterData: map[string]any{
				"provider":    "entra_id",
				"pkce_method": "S256",
				"enabled":     true,
			},
			IPAddress: "192.168.10.15",
			CreatedAt: now.Add(-4 * time.Hour),
		},
		{
			ActorID:     "11111111-1111-4111-8111-111111111101",
			ActorName:   "Gifari Madia",
			ActorRole:   "ADMINISTRATOR",
			Action:      "UPDATE",
			EntityType:  "USER_SCOPE",
			EntityID:    "11111111-1111-4111-8111-111111111102",
			ReferenceNo: "SCOPE-BT-MTC-002",
			Reason:      "Pemberian kewenangan verifikasi dan persetujuan WO Divisi Maintenance (URS 1.2)",
			BeforeData: map[string]any{
				"division_code": "MAINTENANCE",
				"can_approve":   false,
				"can_verify":    true,
				"can_export":    true,
			},
			AfterData: map[string]any{
				"division_code": "MAINTENANCE",
				"can_approve":   true,
				"can_verify":    true,
				"can_export":    true,
			},
			IPAddress: "192.168.10.15",
			CreatedAt: now.Add(-2 * time.Hour),
		},
		{
			ActorID:     "11111111-1111-4111-8111-111111111103",
			ActorName:   "Andi Pratama",
			ActorRole:   "TECHNICIAN",
			Action:      "ACCESS_DENIED",
			EntityType:  "USER_SCOPE",
			EntityID:    "PUT /api/v1/core/users/11111111-1111-4111-8111-111111111102/scopes",
			ReferenceNo: "RBAC-DENY-001",
			Reason:      "Peran TECHNICIAN tidak memiliki kewenangan mengubah matriks hak akses pengguna (URS 1.2c)",
			AfterData: map[string]any{
				"required_roles": []string{"ADMINISTRATOR"},
				"actor_role":     "TECHNICIAN",
			},
			IPAddress: "192.168.10.42",
			CreatedAt: now.Add(-45 * time.Minute),
		},
	}

	for _, e := range seeds {
		s.nextID++
		e.ID = s.nextID
		s.items = append(s.items, e)
	}
}

// RecordAudit appends an immutable ALCOA audit event. Updates and deletes are never supported.
func (s *AuditStore) RecordAudit(ctx context.Context, entry AuditEntry) error {
	action := strings.ToUpper(strings.TrimSpace(entry.Action))
	if _, ok := allowedAuditActions[action]; !ok {
		return fmt.Errorf("invalid ALCOA audit action: %q", entry.Action)
	}
	entry.Action = action
	if strings.TrimSpace(entry.ActorName) == "" {
		entry.ActorName = "System"
	}
	if strings.TrimSpace(entry.ActorRole) == "" {
		entry.ActorRole = "SYSTEM"
	}
	if strings.TrimSpace(entry.EntityType) == "" {
		entry.EntityType = "SYSTEM"
	}
	if strings.TrimSpace(entry.EntityID) == "" {
		entry.EntityID = "-"
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().In(wibLocation())
	}

	if s.db != nil {
		beforeJSON, err := marshalNullableJSON(entry.BeforeData)
		if err != nil {
			return fmt.Errorf("marshal audit before_data: %w", err)
		}
		afterJSON, err := marshalNullableJSON(entry.AfterData)
		if err != nil {
			return fmt.Errorf("marshal audit after_data: %w", err)
		}

		var actorID any
		if isLikelyUUID(entry.ActorID) {
			actorID = entry.ActorID
		}
		var ipAddr any
		if ip := normalizeIP(entry.IPAddress); ip != "" {
			ipAddr = ip
		}

		_, err = s.db.ExecContext(ctx, `
			INSERT INTO audit_trails (
				actor_id, actor_name, actor_role, action,
				entity_type, entity_id, reference_no, reason,
				before_data, after_data, ip_address, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), $9, $10, $11::inet, $12)
		`,
			actorID,
			entry.ActorName,
			entry.ActorRole,
			entry.Action,
			entry.EntityType,
			entry.EntityID,
			entry.ReferenceNo,
			entry.Reason,
			beforeJSON,
			afterJSON,
			ipAddr,
			entry.CreatedAt,
		)
		return err
	}

	cloned := cloneAuditEntry(entry)
	s.mu.Lock()
	s.nextID++
	cloned.ID = s.nextID
	s.items = append(s.items, cloned)
	s.mu.Unlock()
	return nil
}

// ListAudits queries audit trail records ordered newest-first with ALCOA filters.
func (s *AuditStore) ListAudits(ctx context.Context, filter AuditFilter) ([]AuditEntry, int, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	if s.db != nil {
		return s.listAuditsPostgres(ctx, filter, limit, offset)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	actionFilter := strings.ToUpper(strings.TrimSpace(filter.Action))
	entityTypeFilter := strings.ToUpper(strings.TrimSpace(filter.EntityType))
	entityIDFilter := strings.TrimSpace(filter.EntityID)
	actorRoleFilter := strings.ToUpper(strings.TrimSpace(filter.ActorRole))
	searchFilter := strings.ToLower(strings.TrimSpace(filter.Search))

	matched := make([]AuditEntry, 0, len(s.items))
	// Iterate reverse for newest-first order.
	for i := len(s.items) - 1; i >= 0; i-- {
		it := s.items[i]
		if actionFilter != "" && strings.ToUpper(it.Action) != actionFilter {
			continue
		}
		if entityTypeFilter != "" && strings.ToUpper(it.EntityType) != entityTypeFilter {
			continue
		}
		if entityIDFilter != "" && it.EntityID != entityIDFilter {
			continue
		}
		if actorRoleFilter != "" && strings.ToUpper(it.ActorRole) != actorRoleFilter {
			continue
		}
		if filter.From != nil && it.CreatedAt.Before(*filter.From) {
			continue
		}
		if filter.To != nil && it.CreatedAt.After(*filter.To) {
			continue
		}
		if searchFilter != "" {
			haystack := strings.ToLower(strings.Join([]string{
				it.ActorName,
				it.ActorRole,
				it.Action,
				it.EntityType,
				it.EntityID,
				it.ReferenceNo,
				it.Reason,
				it.IPAddress,
			}, " "))
			if !strings.Contains(haystack, searchFilter) {
				continue
			}
		}
		matched = append(matched, cloneAuditEntry(it))
	}

	total := len(matched)
	if offset >= total {
		return []AuditEntry{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return matched[offset:end], total, nil
}

func (s *AuditStore) listAuditsPostgres(ctx context.Context, filter AuditFilter, limit, offset int) ([]AuditEntry, int, error) {
	var conds []string
	var args []any
	argIdx := 1

	if v := strings.ToUpper(strings.TrimSpace(filter.Action)); v != "" {
		conds = append(conds, fmt.Sprintf("action = $%d", argIdx))
		args = append(args, v)
		argIdx++
	}
	if v := strings.ToUpper(strings.TrimSpace(filter.EntityType)); v != "" {
		conds = append(conds, fmt.Sprintf("UPPER(entity_type) = $%d", argIdx))
		args = append(args, v)
		argIdx++
	}
	if v := strings.TrimSpace(filter.EntityID); v != "" {
		conds = append(conds, fmt.Sprintf("entity_id = $%d", argIdx))
		args = append(args, v)
		argIdx++
	}
	if v := strings.ToUpper(strings.TrimSpace(filter.ActorRole)); v != "" {
		conds = append(conds, fmt.Sprintf("UPPER(actor_role) = $%d", argIdx))
		args = append(args, v)
		argIdx++
	}
	if filter.From != nil {
		conds = append(conds, fmt.Sprintf("created_at >= $%d", argIdx))
		args = append(args, *filter.From)
		argIdx++
	}
	if filter.To != nil {
		conds = append(conds, fmt.Sprintf("created_at <= $%d", argIdx))
		args = append(args, *filter.To)
		argIdx++
	}
	if v := strings.TrimSpace(filter.Search); v != "" {
		pattern := "%" + v + "%"
		conds = append(conds, fmt.Sprintf("(actor_name ILIKE $%d OR entity_type ILIKE $%d OR entity_id ILIKE $%d OR COALESCE(reference_no, '') ILIKE $%d OR COALESCE(reason, '') ILIKE $%d)", argIdx, argIdx, argIdx, argIdx, argIdx))
		args = append(args, pattern)
		argIdx++
	}

	whereClause := ""
	if len(conds) > 0 {
		whereClause = "WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	countQuery := "SELECT COUNT(*) FROM audit_trails " + whereClause
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := fmt.Sprintf(`
		SELECT id, COALESCE(actor_id::text, ''), actor_name, actor_role, action,
		       entity_type, entity_id, COALESCE(reference_no, ''), COALESCE(reason, ''),
		       before_data, after_data, COALESCE(host(ip_address), ''), created_at
		FROM audit_trails
		%s
		ORDER BY created_at DESC, id DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, argIdx, argIdx+1)
	queryArgs := append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	loc := wibLocation()
	items := make([]AuditEntry, 0, limit)
	for rows.Next() {
		var (
			item       AuditEntry
			beforeRaw  []byte
			afterRaw   []byte
			createdAt  time.Time
		)
		if err := rows.Scan(
			&item.ID,
			&item.ActorID,
			&item.ActorName,
			&item.ActorRole,
			&item.Action,
			&item.EntityType,
			&item.EntityID,
			&item.ReferenceNo,
			&item.Reason,
			&beforeRaw,
			&afterRaw,
			&item.IPAddress,
			&createdAt,
		); err != nil {
			return nil, 0, err
		}
		if len(beforeRaw) > 0 {
			var v any
			if err := json.Unmarshal(beforeRaw, &v); err == nil {
				item.BeforeData = v
			}
		}
		if len(afterRaw) > 0 {
			var v any
			if err := json.Unmarshal(afterRaw, &v); err == nil {
				item.AfterData = v
			}
		}
		item.CreatedAt = createdAt.In(loc)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// AuditRequestLogger records request latency and mutation metadata.
func AuditRequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("[CMMS-API] %s %s (%s) ip=%q idempotency_key=%q",
			r.Method,
			r.URL.Path,
			time.Since(start).Round(time.Millisecond),
			ClientIP(r),
			r.Header.Get("Idempotency-Key"),
		)
	})
}

// ClientIP extracts the best-effort client IP address from reverse-proxy headers or RemoteAddr.
func ClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := normalizeIP(parts[0]); ip != "" {
			return ip
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if ip := normalizeIP(xri); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil {
		if ip := normalizeIP(host); ip != "" {
			return ip
		}
	}
	return normalizeIP(r.RemoteAddr)
}

func normalizeIP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	ip := net.ParseIP(trimmed)
	if ip == nil {
		return ""
	}
	return ip.String()
}

func isLikelyUUID(raw string) bool {
	s := strings.TrimSpace(raw)
	if len(s) != 36 {
		return false
	}
	for i, ch := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if ch != '-' {
				return false
			}
			continue
		}
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}

func marshalNullableJSON(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func cloneAuditEntry(in AuditEntry) AuditEntry {
	out := in
	if in.BeforeData != nil {
		if b, err := json.Marshal(in.BeforeData); err == nil {
			var v any
			if err := json.Unmarshal(b, &v); err == nil {
				out.BeforeData = v
			}
		}
	}
	if in.AfterData != nil {
		if b, err := json.Marshal(in.AfterData); err == nil {
			var v any
			if err := json.Unmarshal(b, &v); err == nil {
				out.AfterData = v
			}
		}
	}
	return out
}

func wibLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}
