package redact

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRecursiveRedaction(t *testing.T) {
	v := map[string]any{"config": map[string]any{"password": "alpha-secret"}, "nested": []any{map[string]any{"apiToken": "beta-secret", "status": "ok"}}, "message": "failed https://host.example/key?token=gamma-secret Bearer delta-secret -----BEGIN PRIVATE KEY-----\nsecret\n-----END PRIVATE KEY-----"}
	b, err := json.Marshal(Value(v))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"alpha-secret", "beta-secret", "gamma-secret", "delta-secret", "BEGIN PRIVATE KEY"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("secret not redacted: %s", secret)
		}
	}
	if !strings.Contains(string(b), "ok") {
		t.Fatal("safe context was lost")
	}
}
