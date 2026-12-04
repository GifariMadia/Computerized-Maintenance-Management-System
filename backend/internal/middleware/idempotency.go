package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

const (
	IdempotencyHeader         = "Idempotency-Key"
	IdempotencyReplayHeader   = "X-Idempotency-Replayed"
	maxIdempotencyKeyLen      = 128
	defaultIdempotencyTTL     = 24 * time.Hour
	maxIdempotencyBodyCapture = 2 << 20 // 2 MiB
)

type idempotencyRecord struct {
	Key            string
	UserID         string
	Endpoint       string
	RequestHash    string
	ResponseStatus int
	ResponseBody   []byte
	ExpiresAt      time.Time
}

// IdempotencyStore prevents duplicate mutations on retries (URS 1.3c & 4.12d).
// Supports live PostgreSQL (`idempotency_keys`) and an in-memory fallback.
type IdempotencyStore struct {
	db      *sql.DB
	ttl     time.Duration
	now     func() time.Time
	mu      sync.Mutex
	records map[string]idempotencyRecord
	guardMu sync.Mutex
	guards  map[string]*idempotencyGuard
}

type idempotencyGuard struct {
	mu   sync.Mutex
	refs int
}

// Serialize requests for the same key within this server process.
func (s *IdempotencyStore) lockKey(key string) func() {
	s.guardMu.Lock()
	guard := s.guards[key]
	if guard == nil {
		guard = &idempotencyGuard{}
		s.guards[key] = guard
	}
	guard.refs++
	s.guardMu.Unlock()
	guard.mu.Lock()
	return func() {
		guard.mu.Unlock()
		s.guardMu.Lock()
		guard.refs--
		if guard.refs == 0 {
			delete(s.guards, key)
		}
		s.guardMu.Unlock()
	}
}

func NewIdempotencyStore(store *database.Store) *IdempotencyStore {
	var db *sql.DB
	if store != nil {
		db = store.DB
	}
	return &IdempotencyStore{
		db:      db,
		ttl:     defaultIdempotencyTTL,
		now:     time.Now,
		records: make(map[string]idempotencyRecord),
		guards:  make(map[string]*idempotencyGuard),
	}
}

func (s *IdempotencyStore) lookup(ctx context.Context, key string) (*idempotencyRecord, error) {
	now := s.now().UTC()
	if s.db != nil {
		var rec idempotencyRecord
		var body []byte
		var status sql.NullInt64
		err := s.db.QueryRowContext(ctx, `
			SELECT key, COALESCE(user_id::text, ''), endpoint, request_hash,
			       response_status, COALESCE(response_body, '{}'::jsonb), expires_at
			FROM idempotency_keys
			WHERE key = $1 AND expires_at > NOW()
		`, key).Scan(
			&rec.Key, &rec.UserID, &rec.Endpoint, &rec.RequestHash,
			&status, &body, &rec.ExpiresAt,
		)
		if err == sql.ErrNoRows {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		rec.ResponseBody = body
		if status.Valid {
			rec.ResponseStatus = int(status.Int64)
		}
		return &rec, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[key]
	if !ok {
		return nil, nil
	}
	if !rec.ExpiresAt.After(now) {
		delete(s.records, key)
		return nil, nil
	}
	copied := rec
	copied.ResponseBody = append([]byte(nil), rec.ResponseBody...)
	return &copied, nil
}

// reserve claims a key before running the business operation. A unique key
// in PostgreSQL arbitrates between instances; a pending claim is never replayed.
func (s *IdempotencyStore) reserve(ctx context.Context, rec idempotencyRecord) (bool, error) {
	rec.ExpiresAt = s.now().UTC().Add(s.ttl)
	if s.db != nil {
		var userID any
		if isLikelyUUID(rec.UserID) {
			userID = rec.UserID
		}
		var claimed string
		err := s.db.QueryRowContext(ctx, `INSERT INTO idempotency_keys (key, user_id, endpoint, request_hash, response_status, response_body, expires_at)
			VALUES ($1, $2, $3, $4, NULL, NULL, $5)
			ON CONFLICT (key) DO UPDATE SET user_id=EXCLUDED.user_id, endpoint=EXCLUDED.endpoint,
			request_hash=EXCLUDED.request_hash, response_status=NULL, response_body=NULL, expires_at=EXCLUDED.expires_at
			WHERE idempotency_keys.expires_at <= NOW() RETURNING key`,
			rec.Key, userID, rec.Endpoint, rec.RequestHash, rec.ExpiresAt).Scan(&claimed)
		if err == sql.ErrNoRows {
			return false, nil
		}
		return err == nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, exists := s.records[rec.Key]; exists && old.ExpiresAt.After(s.now().UTC()) {
		return false, nil
	}
	s.records[rec.Key] = rec
	return true, nil
}

func (s *IdempotencyStore) save(ctx context.Context, rec idempotencyRecord) error {
	now := s.now().UTC()
	if rec.ExpiresAt.IsZero() {
		rec.ExpiresAt = now.Add(s.ttl)
	}
	if s.db != nil {
		var bodyJSON any
		if json.Valid(rec.ResponseBody) {
			bodyJSON = rec.ResponseBody
		}
		result, err := s.db.ExecContext(ctx, `UPDATE idempotency_keys SET response_status=$2, response_body=$3
			WHERE key=$1 AND endpoint=$4 AND request_hash=$5 AND response_status IS NULL`,
			rec.Key, rec.ResponseStatus, bodyJSON, rec.Endpoint, rec.RequestHash)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return sql.ErrNoRows
		}
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.records {
		if !v.ExpiresAt.After(now) {
			delete(s.records, k)
		}
	}
	if _, exists := s.records[rec.Key]; !exists {
		return sql.ErrNoRows
	}
	copied := rec
	copied.ResponseBody = append([]byte(nil), rec.ResponseBody...)
	s.records[rec.Key] = copied
	return nil
}

type captureResponseWriter struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (w *captureResponseWriter) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
}

func (w *captureResponseWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.buf.Write(p)
}

// Idempotency replays cached responses for repeated POST/PUT/PATCH requests sharing an Idempotency-Key,
// and returns 409 IDEMPOTENCY_CONFLICT if the same key is reused with a different endpoint or payload.
func Idempotency(store *IdempotencyStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if store == nil || (r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodPatch) {
				next.ServeHTTP(w, r)
				return
			}

			key := strings.TrimSpace(r.Header.Get(IdempotencyHeader))
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}
			if len(key) > maxIdempotencyKeyLen {
				response.Fail(w, http.StatusBadRequest, "INVALID_IDEMPOTENCY_KEY", "Header Idempotency-Key melebihi batas maksimum 128 karakter (URS 1.3).", nil)
				return
			}
			unlock := store.lockKey(key)
			defer unlock()

			var bodyBytes []byte
			if r.Body != nil {
				var err error
				bodyBytes, err = io.ReadAll(io.LimitReader(r.Body, maxIdempotencyBodyCapture+1))
				if err != nil {
					response.Fail(w, http.StatusBadRequest, "INVALID_BODY", "Gagal membaca body permintaan.", nil)
					return
				}
				if len(bodyBytes) > maxIdempotencyBodyCapture {
					response.Fail(w, http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "Ukuran permintaan melebihi batas.", nil)
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			}

			sum := sha256.Sum256(bodyBytes)
			reqHash := hex.EncodeToString(sum[:])
			endpoint := r.Method + " " + r.URL.Path

			actor, _ := ActorFromContext(r.Context())
			claim := idempotencyRecord{Key: key, UserID: actor.UserID, Endpoint: endpoint, RequestHash: reqHash}
			claimed, err := store.reserve(r.Context(), claim)
			if err != nil {
				response.Fail(w, http.StatusInternalServerError, "IDEMPOTENCY_LOOKUP_FAILED", "Gagal memeriksa kunci idempotensi.", nil)
				return
			}
			if !claimed {
				existing, err := store.lookup(r.Context(), key)
				if err != nil || existing == nil {
					response.Fail(w, http.StatusServiceUnavailable, "IDEMPOTENCY_LOOKUP_FAILED", "Status permintaan belum dapat dipastikan. Periksa data sebelum mencoba lagi.", nil)
					return
				}
				if existing.UserID != actor.UserID || existing.Endpoint != endpoint || existing.RequestHash != reqHash {
					response.Fail(w, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "Idempotency-Key sudah digunakan pada permintaan dengan payload atau endpoint berbeda (URS 1.3).", nil)
					return
				}
				if existing.ResponseStatus == 0 {
					response.Fail(w, http.StatusConflict, "IDEMPOTENCY_PENDING", "Permintaan masih diproses atau hasilnya belum pasti. Periksa data sebelum mencoba lagi.", nil)
					return
				}
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set(IdempotencyReplayHeader, "true")
				status := existing.ResponseStatus
				w.WriteHeader(status)
				_, _ = w.Write(existing.ResponseBody)
				return
			}

			capture := &captureResponseWriter{ResponseWriter: w}
			next.ServeHTTP(capture, r)

			status := capture.status
			if status == 0 {
				status = http.StatusOK
			}
			if status >= 500 {
				response.Fail(w, status, "RESULT_UNCERTAIN", "Operasi belum dapat dipastikan. Periksa data sebelum mencoba lagi.", nil)
				return
			}
			if status < 500 {
				if err := store.save(r.Context(), idempotencyRecord{
					Key:            key,
					UserID:         actor.UserID,
					Endpoint:       endpoint,
					RequestHash:    reqHash,
					ResponseStatus: status,
					ResponseBody:   capture.buf.Bytes(),
				}); err != nil {
					response.Fail(w, http.StatusInternalServerError, "IDEMPOTENCY_SAVE_FAILED", "Operasi mungkin sudah tersimpan. Periksa data sebelum mencoba lagi.", nil)
					return
				}
			}
			w.WriteHeader(status)
			_, _ = w.Write(capture.buf.Bytes())
		})
	}
}
