package maintenance

import "testing"

func TestIsValidUUIDAndNullableUUID(t *testing.T) {
	valid := []string{
		"11111111-1111-4111-8111-000000000001",
		"a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d",
		"A1B2C3D4-E5F6-4A7B-8C9D-0E1F2A3B4C5D",
	}
	for _, s := range valid {
		if !isValidUUID(s) {
			t.Errorf("isValidUUID(%q) = false, want true", s)
		}
		if got := nullableUUID(s); got != s {
			t.Errorf("nullableUUID(%q) = %v, want %q", s, got, s)
		}
	}

	invalid := []string{
		"",
		"   ",
		"not-a-uuid",
		"WO-2026-0001",
		"11111111-1111-4111-8111-00000000000g", // non-hex 'g'
		"11111111111141118111000000000001",     // missing hyphens
	}
	for _, s := range invalid {
		if isValidUUID(s) {
			t.Errorf("isValidUUID(%q) = true, want false", s)
		}
		if got := nullableUUID(s); got != nil {
			t.Errorf("nullableUUID(%q) = %v, want nil", s, got)
		}
	}
}
