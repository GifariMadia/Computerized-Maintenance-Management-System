package assets

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
)

func TestWorkflowPreviewRequiresLoopback(t *testing.T) {
	for _, tc := range []struct {
		name, remote string
		preview      bool
		wantRole     string
	}{
		{"loopback editor", "127.0.0.1:1234", true, "TECHNICIAN"},
		{"IPv6 loopback editor", "[::1]:1234", true, "TECHNICIAN"},
		{"remote visitor", "192.0.2.10:1234", true, ""},
		{"disabled preview", "127.0.0.1:1234", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPatch, "/api/v1/assets/test", nil)
			request.RemoteAddr = tc.remote
			actor, err := NewHandler(nil, tc.preview).workflowActor(request, "write")
			if tc.wantRole == "" {
				var problem *workflowProblem
				if !errors.As(err, &problem) || problem.Status != http.StatusUnauthorized {
					t.Fatalf("want 401, got %v", err)
				}
				return
			}
			if err != nil || actor.Role != tc.wantRole || !actor.Preview {
				t.Fatalf("unexpected preview actor %#v, %v", actor, err)
			}
		})
	}
}

func TestWorkflowReviewNeedsApprovalPermission(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/assets/test/change-requests/test/review", nil)
	actor := middleware.Actor{
		UserID:   "11111111-1111-4111-8111-111111111111",
		FullName: "Supervisor",
		Role:     "SUPERVISOR",
	}
	handler := NewHandler(nil, false)
	ctx := context.WithValue(request.Context(), middleware.ActorContextKey, actor)
	var problem *workflowProblem
	if _, err := handler.workflowActor(request.WithContext(ctx), "review"); !errors.As(err, &problem) || problem.Status != http.StatusForbidden {
		t.Fatalf("want 403, got %v", err)
	}

	actor.CanApprove = true
	ctx = context.WithValue(request.Context(), middleware.ActorContextKey, actor)
	reviewer, err := handler.workflowActor(request.WithContext(ctx), "review")
	if err != nil || reviewer.ID != actor.UserID || reviewer.Preview {
		t.Fatalf("unexpected reviewer %#v, %v", reviewer, err)
	}
}

func TestWorkflowIDRequiresCanonicalSeparators(t *testing.T) {
	if !workflowID("11111111-1111-4111-8111-111111111111") {
		t.Fatal("expected valid UUID to be accepted")
	}
	if workflowID("11111111x1111x4111x8111x111111111111") {
		t.Fatal("accepted UUID with invalid separators")
	}
}
