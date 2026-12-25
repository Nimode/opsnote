package ucloudussl

import "testing"

func TestMatchesDomains(t *testing.T) {
	names := []string{"a.test", "b.test"}
	if !matchesDomains(" b.test, a.test ", names) {
		t.Fatal("SAN order should not matter")
	}
	for _, s := range []string{"a.test", "a.test,c.test", "a.test,a.test", "a.test,b.test,c.test"} {
		if matchesDomains(s, names) {
			t.Errorf("incorrect SAN match for %q", s)
		}
	}
	if matchesDomains("", nil) {
		t.Error("empty SAN list accepted")
	}
}
