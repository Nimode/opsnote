package storage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func testRoots(t *testing.T) (string, string) {
	t.Helper()
	Close()
	base := t.TempDir()
	t.Cleanup(Close)
	source := filepath.Join(base, "old")
	target := filepath.Join(base, "new")
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	return source, target
}
func put(t *testing.T, path, value string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestMigrateReadsLatestPreservesOriginalAndFollowsAnchor(t *testing.T) {
	source, target := testRoots(t)
	ctx := context.Background()
	put(t, filepath.Join(source, "data.db"), "old database")
	put(t, filepath.Join(source, ".secret"), "encryption key")
	put(t, filepath.Join(source, "backups", "one.zip"), "backup")
	put(t, filepath.Join(source, "storage", "nested", "file.pem"), "certificate")
	if _, err := Open(source, false); err != nil {
		t.Fatal(err)
	}
	if _, err := SetLocation(ctx, source, target); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(source, "data.db"), "latest after configuration")
	Close()
	actual, err := Open(source, false)
	if err != nil || actual != target {
		t.Fatalf("switch failed: %s %v", actual, err)
	}
	for _, rel := range []string{"data.db", ".secret", "backups/one.zip", "storage/nested/file.pem"} {
		a, err := os.ReadFile(filepath.Join(source, rel))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(target, rel))
		if err != nil || string(a) != string(b) {
			t.Fatalf("file not preserved: %s %v", rel, err)
		}
	}
	p, err := GetPlan(target)
	if err != nil || p.Pending != "" || p.Current != target {
		t.Fatal("active plan not persisted")
	}
	Close()
	actual, err = Open(source, false)
	if err != nil || actual != target {
		t.Fatalf("old startup path not redirected: %v", err)
	}
	third := filepath.Join(filepath.Dir(target), "third")
	if _, err := SetLocation(ctx, target, third); err != nil {
		t.Fatal(err)
	}
	Close()
	actual, err = Open(source, false)
	if err != nil || actual != third {
		t.Fatalf("second migration failed: %v", err)
	}
}
func TestTargetValidationAndCancellation(t *testing.T) {
	source, target := testRoots(t)
	if _, err := Open(source, false); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"relative", source, filepath.Join(source, "nested"), filepath.Dir(source)} {
		if _, err := SetLocation(context.Background(), source, bad); err == nil {
			t.Fatalf("accepted unsafe target: %s", bad)
		}
	}
	put(t, filepath.Join(target, "existing"), "keep")
	if _, err := SetLocation(context.Background(), source, target); err == nil {
		t.Fatal("accepted nonempty target")
	}
	next := target + "-empty"
	if _, err := SetLocation(context.Background(), source, next); err != nil {
		t.Fatal(err)
	}
	if _, err := SetLocation(context.Background(), source, ""); err != nil {
		t.Fatal(err)
	}
	Close()
	actual, err := Open(source, false)
	if err != nil || actual != source {
		t.Fatal("canceled migration applied")
	}
	b, _ := os.ReadFile(filepath.Join(target, "existing"))
	if string(b) != "keep" {
		t.Fatal("existing target changed")
	}
}
func TestMigrationFailureKeepsServingOriginal(t *testing.T) {
	source, target := testRoots(t)
	put(t, filepath.Join(source, "data.db"), "original")
	if _, err := Open(source, false); err != nil {
		t.Fatal(err)
	}
	if _, err := SetLocation(context.Background(), source, target); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(target, "new-user-file"), "keep")
	Close()
	actual, err := Open(source, false)
	if err != nil || actual != source {
		t.Fatalf("failed migration prevented recovery: %v", err)
	}
	p, err := GetPlan(source)
	if err != nil || p.LastError == "" || p.Pending != target {
		t.Fatal("migration failure was not reported")
	}
	b, _ := os.ReadFile(filepath.Join(target, "new-user-file"))
	if string(b) != "keep" {
		t.Fatal("target data overwritten")
	}
	if _, err := SetLocation(context.Background(), source, ""); err != nil {
		t.Fatal(err)
	}
}
func TestDirectoryLockAndReadOnlyWorker(t *testing.T) {
	source, _ := testRoots(t)
	if _, err := Open(source, false); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(source, false); err == nil {
		t.Fatal("second writer acquired same directory")
	}
	if _, err := Open(source, true); err != nil {
		t.Fatalf("internal worker could not read active directory: %v", err)
	}
}
func TestUsageBoundedAndMissingPath(t *testing.T) {
	source, _ := testRoots(t)
	put(t, filepath.Join(source, "a"), "abc")
	put(t, filepath.Join(source, "sub", "b"), "defg")
	u, err := Scan(context.Background(), source, 100)
	if err != nil || !u.Complete || u.Bytes != 7 || u.Files != 2 {
		t.Fatalf("invalid usage: %+v %v", u, err)
	}
	u, err = Scan(context.Background(), source, 1)
	if err == nil || u.Complete {
		t.Fatal("scan did not enforce entry limit")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = Scan(ctx, source, 0); err == nil {
		t.Fatal("canceled scan succeeded")
	}
	u, err = Scan(context.Background(), source+"missing", 100)
	if err != nil || u.Bytes != 0 {
		t.Fatal("missing directory not represented as empty")
	}
}
func TestCompletedCopyCanCommitAfterInterruptedStartup(t *testing.T) {
	source, target := testRoots(t)
	put(t, filepath.Join(source, "data.db"), "database")
	if _, err := Open(source, false); err != nil {
		t.Fatal(err)
	}
	p, err := SetLocation(context.Background(), source, target)
	if err != nil {
		t.Fatal(err)
	}
	if err = migrate(source, target, p.Token); err != nil {
		t.Fatal(err)
	}
	Close()
	actual, err := Open(source, false)
	if err != nil || actual != target {
		t.Fatalf("completed copy was not recovered: %v", err)
	}
}

func TestInterruptedTemporaryCopyIsReclaimed(t *testing.T) {
	source, target := testRoots(t)
	put(t, filepath.Join(source, "data.db"), "database")
	if _, err := Open(source, false); err != nil {
		t.Fatal(err)
	}
	p, err := SetLocation(context.Background(), source, target)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := os.MkdirTemp(filepath.Dir(target), ".opsnote-migration-"+p.Token+"-")
	if err != nil {
		t.Fatal(err)
	}
	marker, _ := json.Marshal(struct {
		Source   string
		Token    string
		Complete bool
	}{source, p.Token, false})
	put(t, filepath.Join(stage, readyFile), string(marker))
	put(t, filepath.Join(stage, "partial.db"), "partial copy")
	foreign, err := os.MkdirTemp(filepath.Dir(target), ".opsnote-migration-"+p.Token+"-")
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(foreign, "user-file"), "keep")
	Close()
	actual, err := Open(source, false)
	if err != nil || actual != target {
		t.Fatalf("migration retry failed: %v", err)
	}
	if _, err = os.Stat(stage); !os.IsNotExist(err) {
		t.Fatal("owned incomplete copy was not reclaimed")
	}
	if _, err = os.Stat(filepath.Join(foreign, "user-file")); err != nil {
		t.Fatal("unmarked directory was changed")
	}
}
