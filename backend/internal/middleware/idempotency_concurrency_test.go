package middleware_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestIdempotencyConcurrentAndActorIsolation(t *testing.T) {
	store := middleware.NewIdempotencyStore(nil)
	var calls atomic.Int32
	handler := middleware.Idempotency(store)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		time.Sleep(10 * time.Millisecond)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"id": "qa-record"})
	}))
	makeRequest := func(actor, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/breakdowns", strings.NewReader(body))
		req.Header.Set("Idempotency-Key", "qa-same-key")
		req = req.WithContext(middleware.WithActor(req.Context(), middleware.Actor{UserID: actor}))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	const parallel = 16
	var group sync.WaitGroup
	results := make(chan int, parallel)
	for i := 0; i < parallel; i++ {
		group.Add(1)
		go func() { defer group.Done(); results <- makeRequest("qa-user-one", `{"symptom":"test"}`).Code }()
	}
	group.Wait()
	close(results)
	for code := range results {
		if code != http.StatusCreated {
			t.Fatalf("concurrent response: %d", code)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("handler ran %d times, want once", got)
	}
	if got := makeRequest("qa-user-two", `{"symptom":"test"}`).Code; got != http.StatusConflict {
		t.Fatalf("different actor: %d", got)
	}
	if got := makeRequest("qa-user-one", `{"symptom":"changed"}`).Code; got != http.StatusConflict {
		t.Fatalf("different payload: %d", got)
	}

	largeReq := httptest.NewRequest(http.MethodPost, "/api/v1/breakdowns", bytes.NewReader(make([]byte, (2<<20)+1)))
	largeReq.Header.Set("Idempotency-Key", "qa-large-key")
	largeRec := httptest.NewRecorder()
	handler.ServeHTTP(largeRec, largeReq)
	if largeRec.Code != http.StatusRequestEntityTooLarge || calls.Load() != 1 {
		t.Fatalf("oversized body: status=%d calls=%d", largeRec.Code, calls.Load())
	}
}

func TestSessionVerificationFailsClosedWhenDatabaseUnavailable(t *testing.T) {
	db, err := sql.Open("pgx", "postgres://unused:unused@127.0.0.1:1/unused")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	tokens := middleware.NewTokenManagerWithStore("test-session-secret-at-least-32-bytes", &database.Store{DB: db})
	token, _, _, err := tokens.Sign(middleware.Actor{UserID: "qa-user", Role: domain.RoleTechnician}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tokens.Verify(token); !errors.Is(err, middleware.ErrRevocationUnavailable) {
		t.Fatalf("expected unavailable store, got %v", err)
	}
	handler := middleware.Authenticate(tokens)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/work-orders", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when sessions unavailable, got %d", rec.Code)
	}
}

func TestIdempotencyLeavesUncertainRequestPending(t *testing.T) {
	var calls atomic.Int32
	h := middleware.Idempotency(middleware.NewIdempotencyStore(nil))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	for i, want := range []int{http.StatusInternalServerError, http.StatusConflict} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/breakdowns", strings.NewReader(`{"symptom":"qa"}`))
		req.Header.Set("Idempotency-Key", "qa-uncertain")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("attempt %d: got %d, want %d", i+1, rec.Code, want)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("uncertain operation ran %d times", calls.Load())
	}
}
