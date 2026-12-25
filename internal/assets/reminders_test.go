package assets

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/certimate-go/certimate/internal/domain"
	"github.com/certimate-go/certimate/internal/notify"
	"github.com/certimate-go/certimate/internal/security"
	_ "github.com/certimate-go/certimate/migrations"
)

func assetTestApp(t *testing.T) *core.BaseApp {
	t.Helper()
	t.Setenv("CERTIMATE_ADMIN_USERNAME", "admin")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD_FILE", "")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD", "Fixture-Password-Safe-42")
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
	return app
}

func TestExpiryReminders(t *testing.T) {
	app := assetTestApp(t)
	now := time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)
	create := func(collection string, fields map[string]any) *core.Record {
		t.Helper()
		c, err := app.FindCollectionByNameOrId(collection)
		if err != nil {
			t.Fatal(err)
		}
		r := core.NewRecord(c)
		for key, value := range fields {
			r.Set(key, value)
		}
		if err := app.Save(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	channel := create("access", map[string]any{"name": "test channel", "provider": "webhook", "reserve": "notif", "config": map[string]any{"secret": "reminder-fixture"}})
	t.Setenv("OPSNOTE_MASTER_KEY_FILE", filepath.Join(t.TempDir(), "keys", "master.key"))
	security.Bind(app)
	if err := security.Initialize(app); err != nil {
		t.Fatal(err)
	}
	create("servers", map[string]any{"name": "due server", "host": "example.com", "expireAt": now.AddDate(0, 0, 5)})
	website := create("domains", map[string]any{"domain": "expired.example.com", "expiresAt": now.AddDate(0, 0, -1), "remark": "must-not-appear"})
	create("servers", map[string]any{"name": "future server", "host": "example.com", "expireAt": now.AddDate(0, 0, 100)})
	create("servers", map[string]any{"name": "undated server", "host": "example.com"})
	config := domain.SettingsContentForPersistence{AssetsWarningDaysBeforeExpire: 30, AssetsReminderRepeatDays: 7}
	var messages []string
	send := func(_ context.Context, request *notify.SendNotificationRequest) error {
		if request.ProviderAccessConfig["secret"] != "reminder-fixture" {
			t.Fatal("encrypted notification credential was not decrypted")
		}
		messages = append(messages, request.Message)
		return nil
	}
	run := func(at time.Time) {
		t.Helper()
		if err := SendExpiryReminders(context.Background(), app, config, send, at); err != nil {
			t.Fatal(err)
		}
	}
	run(now)
	if len(messages) != 0 {
		t.Fatal("disabled reminders sent a message")
	}
	config.AssetsNotificationAccessId = channel.Id
	run(now)
	if len(messages) != 1 || !strings.Contains(messages[0], "due server") || !strings.Contains(messages[0], "expired.example.com") || strings.Contains(messages[0], "future server") || strings.Contains(messages[0], "must-not-appear") {
		t.Fatalf("unexpected reminder: %v", messages)
	}
	run(now.AddDate(0, 0, 1))
	if len(messages) != 1 {
		t.Fatal("duplicate reminder before repeat interval")
	}
	run(now.AddDate(0, 0, 7))
	if len(messages) != 2 {
		t.Fatal("repeat interval did not trigger reminder")
	}
	website.Set("expiresAt", now.AddDate(0, 0, 12))
	if err := app.Save(website); err != nil {
		t.Fatal(err)
	}
	run(now.AddDate(0, 0, 8))
	if len(messages) != 3 || strings.Contains(messages[2], "due server") {
		t.Fatal("renewal did not reset only the changed asset")
	}
	create("servers", map[string]any{"name": "retry server", "host": "example.com", "expireAt": now.AddDate(0, 0, 20)})
	err := SendExpiryReminders(context.Background(), app, config, func(context.Context, *notify.SendNotificationRequest) error { return errors.New("send failed") }, now.AddDate(0, 0, 8))
	if err == nil {
		t.Fatal("send failure was ignored")
	}
	run(now.AddDate(0, 0, 8))
	if len(messages) != 4 || !strings.Contains(messages[3], "retry server") {
		t.Fatal("failed send was incorrectly marked as delivered")
	}
}

func TestReminderBatchesAcrossPages(t *testing.T) {
	app := assetTestApp(t)
	now := time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)
	channelCollection, err := app.FindCollectionByNameOrId("access")
	if err != nil {
		t.Fatal(err)
	}
	channel := core.NewRecord(channelCollection)
	channel.Set("name", "test")
	channel.Set("provider", "webhook")
	channel.Set("reserve", "notif")
	channel.Set("config", map[string]any{})
	if err := app.Save(channel); err != nil {
		t.Fatal(err)
	}
	collection, err := app.FindCollectionByNameOrId("servers")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.RunInTransaction(func(tx core.App) error {
		for i := 0; i < 505; i++ {
			record := core.NewRecord(collection)
			record.Set("name", fmt.Sprintf("%s%d", strings.Repeat("资产", 20), i))
			record.Set("host", "example.com")
			record.Set("expireAt", now.AddDate(0, 0, 2))
			if err := tx.Save(record); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	items, messages := 0, 0
	config := domain.SettingsContentForPersistence{AssetsNotificationAccessId: channel.Id, AssetsWarningDaysBeforeExpire: 30, AssetsReminderRepeatDays: 7}
	err = SendExpiryReminders(context.Background(), app, config, func(_ context.Context, request *notify.SendNotificationRequest) error {
		if len(request.Message) > 1500 {
			t.Fatalf("message exceeds byte limit: %d", len(request.Message))
		}
		items += strings.Count(request.Message, "[服务器]")
		messages++
		return nil
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if items != 505 || messages < 2 {
		t.Fatalf("delivered %d items in %d messages", items, messages)
	}
	receipts, err := app.FindAllRecords("asset_reminders")
	if err != nil {
		t.Fatal(err)
	}
	if len(receipts) != 505 {
		t.Fatalf("receipt count = %d", len(receipts))
	}
}

func TestBackupRestoresEncryptedPassword(t *testing.T) {
	app := assetTestApp(t)
	cryptor, err := loadOrCreateCryptor(app)
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, err := EncryptString(cryptor, "  backup password  ")
	if err != nil {
		t.Fatal(err)
	}
	collection, err := app.FindCollectionByNameOrId("websites")
	if err != nil {
		t.Fatal(err)
	}
	record := core.NewRecord(collection)
	record.Set("name", "backup site")
	record.Set("url", "https://example.com")
	record.Set("loginPassword", ciphertext)
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	if err := app.CreateBackup(context.Background(), "restore-test.zip"); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.OpenReader(filepath.Join(app.DataDir(), "backups", "restore-test.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	restoredDir := t.TempDir()
	allowed := map[string]bool{"data.db": true, "data.db-wal": true, "data.db-shm": true, "auxiliary.db": true, "auxiliary.db-wal": true, "auxiliary.db-shm": true, ".secret": true}
	foundSecret := false
	for _, file := range archive.File {
		if !allowed[file.Name] {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(reader)
		reader.Close()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(restoredDir, file.Name), data, 0o600); err != nil {
			t.Fatal(err)
		}
		if file.Name == ".secret" {
			foundSecret = true
		}
	}
	if !foundSecret {
		t.Fatal("backup omitted the encryption key")
	}
	restored := core.NewBaseApp(core.BaseAppConfig{DataDir: restoredDir})
	t.Cleanup(func() { restored.ResetBootstrapState() })
	if err := restored.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	loaded, err := restored.FindRecordById("websites", record.Id)
	if err != nil {
		t.Fatal(err)
	}
	key, err := loadOrCreateCryptor(restored)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := DecryptString(key, loaded.GetString("loginPassword"))
	if err != nil {
		t.Fatal(err)
	}
	if plain != "  backup password  " {
		t.Fatalf("restored password = %q", plain)
	}
}
