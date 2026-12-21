package core

import "testing"

func TestNormalizeIDRejectsRepeatedPrefixes(t *testing.T) {
	for _, ref := range []string{"T-T12", "t-t12", "T-T0001"} {
		if id, ok := NormalizeID(ref); ok {
			t.Errorf("malformed reference %q resolves to %s", ref, id)
		}
	}
	for _, ref := range []string{"T-0012", "t-12", "12", "T12"} {
		if id, ok := NormalizeID(ref); !ok || id != "T-0012" {
			t.Errorf("valid reference %q: %q %v", ref, id, ok)
		}
	}
}
