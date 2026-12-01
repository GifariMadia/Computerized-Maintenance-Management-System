package assets

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestTechnicianChangeNeedsDivisionApproval(t *testing.T) {
	dsn := os.Getenv("CMMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CMMS_TEST_DATABASE_URL is required for the PostgreSQL role test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	setup := `
		CREATE TEMP TABLE divisions (LIKE public.divisions INCLUDING ALL);
		CREATE TEMP TABLE users (LIKE public.users INCLUDING ALL);
		CREATE TEMP TABLE user_scopes (LIKE public.user_scopes INCLUDING ALL);
		CREATE TEMP TABLE assets (LIKE public.assets INCLUDING ALL);
		ALTER TABLE assets ALTER COLUMN qr_code_value DROP NOT NULL;
		CREATE TEMP TABLE asset_change_requests (LIKE public.asset_change_requests INCLUDING ALL);
		CREATE TEMP TABLE audit_trails (LIKE public.audit_trails INCLUDING ALL);
		CREATE TEMP SEQUENCE role_test_audit_seq;
		ALTER TABLE audit_trails ALTER COLUMN id SET DEFAULT nextval('role_test_audit_seq');
		INSERT INTO divisions SELECT * FROM public.divisions WHERE code IN ('MAINTENANCE', 'UTILITY');
		INSERT INTO users (id, employee_id, username, full_name, email, password_hash, role)
		VALUES
			('11111111-1111-4111-8111-111111111111', 'test-tech', 'test-tech', 'Teknisi Uji', 'tech@example.invalid', 'disabled', 'TECHNICIAN'),
			('22222222-2222-4222-8222-222222222222', 'test-supervisor', 'test-supervisor', 'Supervisor Uji', 'supervisor@example.invalid', 'disabled', 'SUPERVISOR');
		INSERT INTO user_scopes (user_id, division_id, can_approve)
		SELECT '11111111-1111-4111-8111-111111111111'::uuid, id, FALSE FROM divisions WHERE code = 'UTILITY'
		UNION ALL
		SELECT '22222222-2222-4222-8222-222222222222'::uuid, id, TRUE FROM divisions WHERE code = 'UTILITY';
		INSERT INTO assets (id, asset_code, qr_code_value, name, asset_type, category, division_id, criticality)
		SELECT '33333333-3333-4333-8333-333333333333', 'TEST-ROLE', 'TEST-ROLE-QR', 'Motor lama', 'MOTOR', 'Motor', id, 'LOW'
		FROM divisions WHERE code = 'UTILITY';
	`
	if _, err := db.Exec(setup); err != nil {
		t.Fatal(err)
	}

	handler := NewHandler(&database.Store{DB: db}, true)
	assetID := "33333333-3333-4333-8333-333333333333"
	technician := middleware.Actor{UserID: "11111111-1111-4111-8111-111111111111", FullName: "Teknisi Uji", Role: domain.RoleTechnician}
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/assets/"+assetID, bytes.NewBufferString(`{"version":1,"reason":"Koreksi","name":"Motor baru","qr_code_value":""}`))
	request.Header.Set("Content-Type", "application/json")
	request.SetPathValue("id", assetID)
	request = request.WithContext(context.WithValue(request.Context(), middleware.ActorContextKey, technician))
	recorder := httptest.NewRecorder()
	handler.UpdateAsset(recorder, request)
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("expected submitted change, got %d %s", recorder.Code, recorder.Body)
	}
	var submitted struct {
		Data struct {
			RequestID string `json:"request_id"`
			Status    string `json:"request_status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &submitted); err != nil {
		t.Fatal(err)
	}
	if submitted.Data.Status != "PENDING" || submitted.Data.RequestID == "" {
		t.Fatalf("expected pending request, got %s", recorder.Body)
	}
	var name string
	var qr sql.NullString
	if err := db.QueryRow("SELECT name, qr_code_value FROM assets WHERE id = $1", assetID).Scan(&name, &qr); err != nil || name != "Motor lama" || !qr.Valid || qr.String != "TEST-ROLE-QR" {
		t.Fatalf("asset changed before approval: name=%q qr=%v err=%v", name, qr, err)
	}

	supervisor := middleware.Actor{UserID: "22222222-2222-4222-8222-222222222222", FullName: "Supervisor Uji", Role: domain.RoleSupervisor, CanApprove: true}
	review := httptest.NewRequest(http.MethodPost, "/api/v1/assets/"+assetID+"/change-requests/"+submitted.Data.RequestID+"/review", bytes.NewBufferString(`{"decision":"APPROVED"}`))
	review.Header.Set("Content-Type", "application/json")
	review.SetPathValue("id", assetID)
	review.SetPathValue("requestId", submitted.Data.RequestID)
	review = review.WithContext(context.WithValue(review.Context(), middleware.ActorContextKey, supervisor))
	recorder = httptest.NewRecorder()
	handler.ReviewAssetChange(recorder, review)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected approval, got %d %s", recorder.Code, recorder.Body)
	}
	if err := db.QueryRow("SELECT name, qr_code_value FROM assets WHERE id = $1", assetID).Scan(&name, &qr); err != nil || name != "Motor baru" || qr.Valid {
		t.Fatalf("asset not updated after approval: name=%q qr=%v err=%v", name, qr, err)
	}
}
