package scheduler

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
)

func TestCatchUpBackupCreatesOneArchive(t *testing.T) {
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer pb.ResetBootstrapState()
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	pb.Settings().Backups.Cron = now.Add(-time.Hour).Format("4 15") + " * * *"
	pb.Settings().Backups.CronMaxKeep = 14
	if err := pb.Save(pb.Settings()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := CatchUpBackup(pb, now); err != nil {
			t.Fatal(err)
		}
	}
	backups, err := filepath.Glob(filepath.Join(pb.DataDir(), core.LocalBackupsDirName, automaticBackupPrefix+"*.zip"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("expected one automatic backup, got %d: %v", len(backups), err)
	}
}

func TestCatchUpBackupIgnoresCorruptedArchive(t *testing.T) {
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer pb.ResetBootstrapState()
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	pb.Settings().Backups.Cron = now.Add(-time.Hour).Format("4 15") + " * * *"
	pb.Settings().Backups.CronMaxKeep = 14
	if err := pb.Save(pb.Settings()); err != nil {
		t.Fatal(err)
	}

	backupDir := filepath.Join(pb.DataDir(), core.LocalBackupsDirName)
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		t.Fatal(err)
	}
	corrupted := filepath.Join(backupDir, automaticBackupPrefix+"corrupted.zip")
	if err := os.WriteFile(corrupted, []byte("not-a-valid-zip"), 0600); err != nil {
		t.Fatal(err)
	}
	fakeZipPath := filepath.Join(backupDir, automaticBackupPrefix+"empty-db.zip")
	fakeZipFile, err := os.OpenFile(fakeZipPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(fakeZipFile)
	w, err := zw.Create("data.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("corrupted-db-payload")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := fakeZipFile.Close(); err != nil {
		t.Fatal(err)
	}

	if err := CatchUpBackup(pb, now); err != nil {
		t.Fatal(err)
	}
	backups, err := filepath.Glob(filepath.Join(backupDir, automaticBackupPrefix+"*.zip"))
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 3 {
		t.Fatalf("expected catch-up backup alongside corrupted files, got %d: %v", len(backups), backups)
	}
}
