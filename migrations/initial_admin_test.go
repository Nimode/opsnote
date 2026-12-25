package migrations

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pocketbase/pocketbase/core"
)

func TestInitialPasswordFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "password")
	pass := "File-Fixture-Admin-2026!"
	if err := os.WriteFile(file, []byte(pass+"\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CERTIMATE_ADMIN_PASSWORD_FILE", file)
	t.Setenv("CERTIMATE_ADMIN_PASSWORD", "")
	t.Setenv("CERTIMATE_ADMIN_USERNAME", "file-admin")
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	defer pb.ResetBootstrapState()
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	a, err := pb.FindAuthRecordByEmail(core.CollectionNameSuperusers, "file-admin@opsnote.local")
	if err != nil || !a.ValidatePassword(pass) {
		t.Fatal("password file not used")
	}
}

func TestInitialAdminCredentials(t *testing.T) {
	cases := []struct {
		name     string
		username string
		password string
		email    string
		wantPass string
	}{
		{"default", "", "", "", ""},
		{"username override", " operator ", "Fixture-Password-Safe-42", "operator@opsnote.local", "Fixture-Password-Safe-42"},
		{"email override", " owner@example.com ", "Fixture-Password-Safe-42", "owner@example.com", "Fixture-Password-Safe-42"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CERTIMATE_ADMIN_USERNAME", tc.username)
			t.Setenv("CERTIMATE_ADMIN_PASSWORD_FILE", "")
			t.Setenv("CERTIMATE_ADMIN_PASSWORD", tc.password)
			app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
			t.Cleanup(func() {
				if err := app.ResetBootstrapState(); err != nil {
					t.Error(err)
				}
			})
			if err := app.Bootstrap(); err != nil {
				t.Fatal(err)
			}
			if err := app.RunAllMigrations(); err != nil {
				t.Fatal(err)
			}
			records, err := app.FindAllRecords(core.CollectionNameSuperusers)
			if err != nil {
				t.Fatal(err)
			}
			if tc.password == "" {
				if len(records) != 0 {
					t.Fatal("unexpected initial administrator")
				}
				return
			}
			if len(records) != 1 {
				t.Fatalf("admin count = %d, want 1", len(records))
			}
			if got := records[0].Email(); got != tc.email {
				t.Fatalf("identity = %q, want %q", got, tc.email)
			}
			if !records[0].ValidatePassword(tc.wantPass) {
				t.Fatal("initial password does not match")
			}
		})
	}
}
