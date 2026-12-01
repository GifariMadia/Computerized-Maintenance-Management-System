package assets

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/database"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestRegistrationWithOptionalQR(t *testing.T) {
	dsn := os.Getenv("CMMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CMMS_TEST_DATABASE_URL is required for the PostgreSQL test")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	_, err = db.Exec(`
		CREATE TEMP TABLE divisions (LIKE public.divisions INCLUDING ALL);
		CREATE TEMP TABLE plants_areas (LIKE public.plants_areas INCLUDING ALL);
		CREATE TEMP TABLE assets (LIKE public.assets INCLUDING ALL);
		ALTER TABLE assets ALTER COLUMN qr_code_value DROP NOT NULL;
		CREATE TEMP TABLE asset_documents (LIKE public.asset_documents INCLUDING ALL);
		CREATE TEMP TABLE audit_trails (LIKE public.audit_trails INCLUDING ALL);
		CREATE TEMP SEQUENCE qr_test_audit_seq;
		ALTER TABLE audit_trails ALTER COLUMN id SET DEFAULT nextval('qr_test_audit_seq');
		INSERT INTO divisions SELECT * FROM public.divisions WHERE code = 'MAINTENANCE';
	`)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(&database.Store{DB: db}, true)
	create := func(code, qrJSON string) *httptest.ResponseRecorder {
		t.Helper()
		body := `{"asset_code":"` + code + `","name":"Motor uji","asset_type":"MOTOR","category":"Motor","division_code":"MAINTENANCE","criticality":"LOW"` + qrJSON + `}`
		request := httptest.NewRequest(http.MethodPost, "/api/v1/assets", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		handler.CreateAsset(recorder, request)
		return recorder
	}
	for _, tc := range []struct {
		code, qr string
	}{
		{"NO-QR-1", ""},
		{"NO-QR-2", `,"qr_code_value":""`},
		{"NO-QR-3", `,"qr_code_value":"   "`},
		{"NO-QR-4", `,"qr_code_value":null`},
	} {
		recorder := create(tc.code, tc.qr)
		if recorder.Code != http.StatusCreated {
			t.Fatalf("create %s: got %d %s", tc.code, recorder.Code, recorder.Body)
		}
	}
	var nullCount int
	if err := db.QueryRow("SELECT count(*) FROM assets WHERE qr_code_value IS NULL").Scan(&nullCount); err != nil || nullCount != 4 {
		t.Fatalf("expected four NULL QR values, got %d: %v", nullCount, err)
	}
	first := create("WITH-QR", `,"qr_code_value":" QR-EXISTING "`)
	if first.Code != http.StatusCreated {
		t.Fatalf("create with QR: got %d %s", first.Code, first.Body)
	}
	duplicate := create("OTHER-CODE", `,"qr_code_value":"QR-EXISTING"`)
	if duplicate.Code != http.StatusConflict || !strings.Contains(duplicate.Body.String(), "QR_CODE_CONFLICT") {
		t.Fatalf("duplicate QR: got %d %s", duplicate.Code, duplicate.Body)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/assets/qr/QR-EXISTING", nil)
	request.SetPathValue("qr", "QR-EXISTING")
	recorder := httptest.NewRecorder()
	handler.QueryAssetByQR(recorder, request)
	var result struct {
		Data struct {
			AssetCode string `json:"asset_code"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusOK || result.Data.AssetCode != "WITH-QR" {
		t.Fatalf("lookup existing QR: got %d %s", recorder.Code, recorder.Body)
	}
}
