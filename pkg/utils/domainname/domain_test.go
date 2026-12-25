package domainname

import "testing"

func TestNormalize(t *testing.T) {
	for raw, want := range map[string]string{" Example.COM. ": "example.com", "https://Example.com:8443/admin": "example.com", "例子.中国": "xn--fsqu00a.xn--fiqs8s"} {
		got, err := Normalize(raw)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"", "localhost", "127.0.0.1", "https://127.0.0.1", "*.example.com", "a..com", "-a.com", "ftp://example.com", "https://user:password@example.com", "example.com/path", "example.com:443"} {
		if _, err := Normalize(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}
