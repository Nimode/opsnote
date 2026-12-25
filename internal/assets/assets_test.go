package assets

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
)

func TestEncryptPasswordHook(t *testing.T) {
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	cryptor, err := GetCryptor(app)
	if err != nil {
		t.Fatal(err)
	}

	originalPassword := "  original password  "
	originalCiphertext, err := EncryptString(cryptor, originalPassword)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name      string
		body      map[string]any
		want      string
		unchanged bool
	}{
		{"omitted", map[string]any{"name": "renamed"}, originalPassword, true},
		{"empty", map[string]any{FieldLoginPassword: ""}, originalPassword, true},
		{"mask", map[string]any{FieldLoginPassword: PasswordMask}, originalPassword, true},
		{"clear", map[string]any{FieldLoginPassword: PasswordClearMarker}, "", false},
		{"replacement", map[string]any{FieldLoginPassword: "replacement"}, "replacement", false},
		{"cipher prefix in plaintext", map[string]any{FieldLoginPassword: "enc:password"}, "enc:password", false},
		{"whitespace", map[string]any{FieldLoginPassword: "  replacement  "}, "  replacement  ", false},
		{"field modifier", map[string]any{FieldLoginPassword + ":autogenerate": "generated-password"}, "generated-password", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			collection := core.NewBaseCollection(CollectionNameWebsites)
			collection.Fields.Add(&core.TextField{Name: FieldLoginPassword})
			record := core.NewRecord(collection)
			record.Id = "testrecord00001"
			record.Set(FieldLoginPassword, originalCiphertext)
			if err := record.PostScan(); err != nil {
				t.Fatal(err)
			}
			for key, value := range tc.body {
				record.Set(key, value)
			}

			body, err := json.Marshal(tc.body)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(string(body)))
			request.Header.Set("Content-Type", "application/json")
			event := &core.RecordRequestEvent{
				RequestEvent: &core.RequestEvent{
					App: app,
					Event: router.Event{
						Request:  request,
						Response: httptest.NewRecorder(),
					},
				},
				Record: record,
			}
			if err := encryptPasswordHook(event); err != nil {
				t.Fatal(err)
			}
			saved := record.GetString(FieldLoginPassword)
			if tc.unchanged && saved != originalCiphertext {
				t.Fatal("unchanged password was rewritten")
			}
			if tc.want != "" && !IsEncrypted(saved) {
				t.Fatal("password was not encrypted")
			}
			plain, err := DecryptString(cryptor, saved)
			if err != nil {
				t.Fatal(err)
			}
			if plain != tc.want {
				t.Fatalf("password = %q, want %q", plain, tc.want)
			}
		})
	}
}
