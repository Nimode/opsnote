package security_test

import (
	"archive/zip"
	"context"
	"encoding/json"
	"encoding/pem"
	"github.com/certimate-go/certimate/internal/security"
	_ "github.com/certimate-go/certimate/migrations"
	"github.com/pocketbase/pocketbase/core"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func appForTest(t *testing.T) *core.BaseApp {
	t.Helper()
	root := t.TempDir()
	t.Setenv("OPSNOTE_MASTER_KEY_FILE", filepath.Join(root, "keys", "master.key"))
	t.Setenv("CERTIMATE_ADMIN_USERNAME", "admin")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD_FILE", "")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD", "Fixture-Password-Safe-42")
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: filepath.Join(root, "data")})
	t.Cleanup(func() { _ = pb.ResetBootstrapState() })
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	return pb
}
func create(t *testing.T, pb core.App, name string, fields map[string]any) *core.Record {
	t.Helper()
	c, err := pb.FindCollectionByNameOrId(name)
	if err != nil {
		t.Fatal(err)
	}
	r := core.NewRecord(c)
	for k, v := range fields {
		r.Set(k, v)
	}
	if err := pb.Save(r); err != nil {
		t.Fatal(err)
	}
	return r
}
func TestLegacyMigrationEncryptionAndNoopRestart(t *testing.T) {
	pb := appForTest(t)
	cert := create(t, pb, "certificate", map[string]any{"source": "upload", "certificate": "fixture-certificate", "privateKey": "fixture-private-key", "subjectName": "example.com"})
	access := create(t, pb, "access", map[string]any{"name": "test", "provider": "ssh", "config": map[string]any{"host": "example.com", "password": "fixture-password"}})
	workflow := create(t, pb, "workflow", map[string]any{"name": "test", "graphDraft": map[string]any{"nodes": []any{map[string]any{"keyContent": "fixture-graph-key"}}}})
	setting := create(t, pb, "settings", map[string]any{"name": "testSecrets", "content": map[string]any{"apiKey": "fixture-api-key"}})
	security.Bind(pb)
	if err := security.Initialize(pb); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"data.db", "data.db-wal"} {
		b, err := os.ReadFile(filepath.Join(pb.DataDir(), file))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, plain := range []string{"fixture-private-key", "fixture-password", "fixture-graph-key", "fixture-api-key"} {
			if strings.Contains(string(b), plain) {
				t.Fatalf("plaintext remained in %s after migration", file)
			}
		}
	}
	r, err := pb.FindRecordById("certificate", cert.Id)
	if err != nil {
		t.Fatal(err)
	}
	if !security.IsSealed(r.GetString("privateKey")) {
		t.Fatal("private key remained plaintext")
	}
	key, err := security.PrivateKey(pb, r)
	if err != nil || key != "fixture-private-key" {
		t.Fatal("private key decryption failed")
	}
	updated := r.GetString("updated")
	a, _ := pb.FindRecordById("access", access.Id)
	cfg, err := security.Config(pb, a)
	if err != nil || cfg["password"] != "fixture-password" {
		t.Fatal("credential decryption failed")
	}
	b, _ := json.Marshal(a.Get("config"))
	if strings.Contains(string(b), "fixture-password") {
		t.Fatal("credential remained plaintext")
	}
	for _, pair := range []struct{ name, id, field, secret string }{{"workflow", workflow.Id, "graphDraft", "fixture-graph-key"}, {"settings", setting.Id, "content", "fixture-api-key"}} {
		record, _ := pb.FindRecordById(pair.name, pair.id)
		var decoded any
		if err := security.DecodeJSON(pb, record, pair.field, &decoded); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(record.Get(pair.field))
		plain, _ := json.Marshal(decoded)
		if strings.Contains(string(raw), pair.secret) || !strings.Contains(string(plain), pair.secret) {
			t.Fatal("JSON encryption round trip failed")
		}
	}
	if err := security.Initialize(pb); err != nil {
		t.Fatal(err)
	}
	r, _ = pb.FindRecordById("certificate", cert.Id)
	if r.GetString("updated") != updated {
		t.Fatal("restart unnecessarily changed certificate timestamp")
	}
	event := &core.RecordEnrichEvent{App: pb}
	event.Record = r
	if err := pb.OnRecordEnrich().Trigger(event); err != nil {
		t.Fatal(err)
	}
	if r.GetString("privateKey") != security.Mask {
		t.Fatal("record API did not mask private key")
	}
	event.Record = a
	if err := pb.OnRecordEnrich().Trigger(event); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(a.Get("config"))
	if strings.Contains(string(raw), "fixture-password") {
		t.Fatal("record API exposed password")
	}
	if err := pb.CreateBackup(context.Background(), "encrypted.zip"); err != nil {
		t.Fatal(err)
	}
	restoreDir := filepath.Join(t.TempDir(), "restored")
	archive, err := zip.OpenReader(filepath.Join(pb.DataDir(), "backups", "encrypted.zip"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range archive.File {
		dest := filepath.Join(restoreDir, entry.Name)
		rel, err := filepath.Rel(restoreDir, dest)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			t.Fatal("invalid archive path")
		}
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0700); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			t.Fatal(err)
		}
		in, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		out, err := os.Create(dest)
		if err != nil {
			t.Fatal(err)
		}
		_, copyErr := io.Copy(out, in)
		in.Close()
		out.Close()
		if copyErr != nil {
			t.Fatal(copyErr)
		}
	}
	archive.Close()
	restored := core.NewBaseApp(core.BaseAppConfig{DataDir: restoreDir})
	t.Cleanup(func() { _ = restored.ResetBootstrapState() })
	if err := restored.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	saved, err := restored.FindRecordById("certificate", cert.Id)
	if err != nil {
		t.Fatal(err)
	}
	restoredKey, err := security.PrivateKey(restored, saved)
	if err != nil || restoredKey != "fixture-private-key" {
		t.Fatal("backup restore with independent master key failed")
	}
}
func TestVaultTamperRecordBindingAndMissingKey(t *testing.T) {
	pb := appForTest(t)
	security.Bind(pb)
	r := create(t, pb, "certificate", map[string]any{"source": "upload", "certificate": "fixture-certificate", "privateKey": "test-secret"})
	value := r.GetString("privateKey")
	if _, err := security.Open(pb, value, "certificate/other/privateKey"); err == nil {
		t.Fatal("ciphertext accepted for another record")
	}
	if _, err := security.Open(pb, value+"broken", "certificate/"+r.Id+"/privateKey"); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	if err := os.Remove(security.KeyPath(pb)); err != nil {
		t.Fatal(err)
	}
	if _, err := security.Seal(pb, "new-secret", "test"); err == nil {
		t.Fatal("missing key replaced despite existing encrypted data")
	}
	if _, err := os.Stat(security.KeyPath(pb)); !os.IsNotExist(err) {
		t.Fatal("a replacement master key was created")
	}
}

func TestCertificatePublicBundleStripsPrivateKey(t *testing.T) {
	pb := appForTest(t)
	security.Bind(pb)
	public := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("public")}))
	private := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("fixture-secret")}))
	r := create(t, pb, "certificate", map[string]any{"source": "upload", "certificate": public + private, "privateKey": private})
	if strings.Contains(r.GetString("certificate"), "PRIVATE KEY") {
		t.Fatal("public certificate field contains private key")
	}
	if r.GetString("certificate") != public {
		t.Fatal("public certificate not preserved")
	}
}
func TestPasswordPolicyAndOneTimeSessionRevocation(t *testing.T) {
	pb := appForTest(t)
	security.Bind(pb)
	admin, err := pb.FindFirstRecordByData(core.CollectionNameSuperusers, "email", "admin@opsnote.local")
	if err != nil {
		t.Fatal(err)
	}
	admin.SetPassword("1234567890") // 模拟升级前已有的弱密码账号。
	if err = pb.Save(admin); err != nil {
		t.Fatal(err)
	}
	if !security.MustChangePassword(admin) {
		t.Fatal("default password not detected")
	}
	for _, p := range []string{"1234567890", "aaaaaaaaaaaa", "Short1!", "Admin12"} {
		if security.StrongPassword(p) {
			t.Fatalf("weak password accepted: %s", p)
		}
	}
	if !security.StrongPassword("Abcd123!") || !security.StrongPassword("Fixture-Strong-Password-42") {
		t.Fatal("strong password rejected")
	}
	before := admin.TokenKey()
	if err := security.ConfigureAuthentication(pb); err != nil {
		t.Fatal(err)
	}
	admin, _ = pb.FindRecordById(core.CollectionNameSuperusers, admin.Id)
	if admin.TokenKey() == before {
		t.Fatal("old sessions not revoked")
	}
	after := admin.TokenKey()
	if err := security.ConfigureAuthentication(pb); err != nil {
		t.Fatal(err)
	}
	admin, _ = pb.FindRecordById(core.CollectionNameSuperusers, admin.Id)
	if admin.TokenKey() != after {
		t.Fatal("sessions revoked again on ordinary restart")
	}
	if !pb.Settings().RateLimits.Enabled {
		t.Fatal("login rate limit disabled")
	}
}
