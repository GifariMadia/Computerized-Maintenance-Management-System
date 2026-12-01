package assets

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/response"
)

func TestTechnicianRegistrationIsNotSavedWithoutApproval(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/assets", strings.NewReader("{}"))
	request = request.WithContext(context.WithValue(request.Context(), middleware.ActorContextKey, middleware.Actor{Role: domain.RoleTechnician}))
	recorder := httptest.NewRecorder()
	NewHandler(nil, true).CreateAsset(recorder, request)

	var result response.Envelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusNotImplemented || result.Error == nil || result.Error.Code != "REGISTRATION_APPROVAL_UNAVAILABLE" {
		t.Fatalf("expected registration approval to be unavailable, got %d %s", recorder.Code, recorder.Body)
	}
}

func TestCreateAssetRequiresPreview(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/assets", strings.NewReader("{}"))
	recorder := httptest.NewRecorder()
	NewHandler(nil, false).CreateAsset(recorder, request)

	if recorder.Code != http.StatusNotImplemented {
		t.Fatalf("expected preview disabled status 501, got %d", recorder.Code)
	}
}

func TestCreateAssetReturnsFieldValidation(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/assets", strings.NewReader(`{
		"asset_code": "   ",
		"qr_code_value": "QR-TEST",
		"name": "Motor uji",
		"asset_type": "PRODUCTION_MACHINE",
		"category": "Motor",
		"serial_number": "SN\u0000INVALID",
		"division_code": "MAINTENANCE",
		"criticality": "UNKNOWN"
	}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	NewHandler(nil, true).CreateAsset(recorder, request)

	var result response.Envelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusBadRequest || result.Error == nil || result.Error.Code != "VALIDATION_ERROR" {
		t.Fatalf("expected 400 validation error, got %d %s", recorder.Code, recorder.Body)
	}
	for _, field := range []string{"asset_code", "criticality", "serial_number"} {
		if result.Error.Fields[field] == "" {
			t.Errorf("expected validation message for %s", field)
		}
	}
}
