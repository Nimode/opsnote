package migrations

import (
	"testing"

	"github.com/pocketbase/pocketbase/core"
)

func TestDomainRegistryMigration(t *testing.T) {
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	t.Cleanup(func() { app.ResetBootstrapState() })
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	domains, _ := app.FindCollectionByNameOrId("domains")
	if err := app.Delete(domains); err != nil {
		t.Fatal(err)
	}
	websites, _ := app.FindCollectionByNameOrId("websites")
	for _, raw := range []string{"https://EXAMPLE.com/a", "http://example.com:8443/b", "https://192.0.2.1"} {
		record := core.NewRecord(websites)
		record.Set("name", "legacy name")
		record.Set("url", raw)
		record.Set("domainExpireAt", "2027-01-01 00:00:00Z")
		record.Set("loginPassword", "archived credential")
		record.Set("tags", []string{"production"})
		if err := app.Save(record); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateDomainRegistry(app); err != nil {
		t.Fatal(err)
	}
	records, err := app.FindAllRecords("domains")
	if err != nil || len(records) != 1 {
		t.Fatalf("records=%v, err=%v", records, err)
	}
	if records[0].GetString("domain") != "example.com" || records[0].GetDateTime("expiresAt").IsZero() || len(records[0].GetStringSlice("tags")) != 1 {
		t.Fatal("migration lost domain fields")
	}
	old, err := app.FindAllRecords("websites")
	if err != nil || len(old) != 3 || old[0].GetString("loginPassword") != "archived credential" {
		t.Fatal("migration altered legacy records")
	}
}
