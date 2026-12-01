package assets

import (
	"context"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/middleware"
	"github.com/GifariMadia/Computerized-Maintenance-Management-System/backend/internal/shared/domain"
)

func TestAssetQueryDivisionScope(t *testing.T) {
	for _, test := range []struct {
		name      string
		actor     middleware.Actor
		divisions []string
	}{
		{"supervisor is limited to assigned division", middleware.Actor{Role: domain.RoleSupervisor, Divisions: []domain.DivisionCode{domain.DivisionUtility}}, []string{"UTILITY"}},
		{"supervisor without a division sees no assets", middleware.Actor{Role: domain.RoleSupervisor}, []string{}},
		{"manager may see all divisions", middleware.Actor{Role: domain.RoleManager}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("GET", "/api/v1/assets", nil)
			request = request.WithContext(context.WithValue(request.Context(), middleware.ActorContextKey, test.actor))
			if got := assetQueryDivisionScope(request); !reflect.DeepEqual(got, test.divisions) {
				t.Fatalf("division scope = %v, want %v", got, test.divisions)
			}
		})
	}
}

func TestAssetQueryValidUUID(t *testing.T) {
	for _, test := range []struct {
		value string
		valid bool
	}{
		{"00000000-0000-4000-8000-000000000001", true},
		{"A0000000-0000-4000-8000-000000000001", true},
		{"00000000000040008000000000000001", true},
		{"00000000x0000-4000-8000-000000000001", false},
		{"00000000-0000-4000-8000-00000000000Z", false},
	} {
		if got := assetQueryValidUUID(test.value); got != test.valid {
			t.Errorf("assetQueryValidUUID(%q) = %t, want %t", test.value, got, test.valid)
		}
	}
}
