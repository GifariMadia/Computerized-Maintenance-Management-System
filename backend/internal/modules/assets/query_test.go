package assets

import "testing"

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
