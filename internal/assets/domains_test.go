package assets

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
)

func TestDomainValidation(t *testing.T) {
	app := assetTestApp(t)
	app.OnRecordCreate(CollectionNameDomains).BindFunc(validateDomainHook)
	app.OnRecordUpdate(CollectionNameDomains).BindFunc(validateDomainHook)
	collection, _ := app.FindCollectionByNameOrId(CollectionNameDomains)
	record := core.NewRecord(collection)
	record.Set("domain", "https://EXAMPLE.com:443/test")
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	if record.GetString("domain") != "example.com" {
		t.Fatal("domain was not normalized")
	}
	duplicate := core.NewRecord(collection)
	duplicate.Set("domain", "EXAMPLE.COM.")
	if err := app.Save(duplicate); err == nil {
		t.Fatal("duplicate domain accepted")
	}
	record.Set("registeredAt", "2026-11-12 00:00:00Z")
	record.Set("expiresAt", "2026-11-11 00:00:00Z")
	if err := app.Save(record); err == nil {
		t.Fatal("reversed dates accepted")
	}
	record.Set("registeredAt", "")
	record.Set("expiresAt", "")
	record.Set("serverRef", "unknownserver00")
	if err := app.Save(record); err == nil {
		t.Fatal("nonexistent server accepted")
	}
	for _, field := range []string{"name", "url", "loginUsername", "loginPassword"} {
		if collection.Fields.GetByName(field) != nil {
			t.Fatalf("domain collection contains %s", field)
		}
	}
}

func TestDomainCertificates(t *testing.T) {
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
	cert := func(sans string, days int, revoked bool) *core.Record {
		return create("certificate", map[string]any{"subjectName": "example.com", "subjectAltNames": sans, "validityNotBefore": now.AddDate(0, 0, -30), "validityNotAfter": now.AddDate(0, 0, days), "isRevoked": revoked, "privateKey": "private-secret", "certificate": "PEM-secret"})
	}
	old := cert("example.com;*.example.com", -1, false)
	current := cert("example.com;*.example.com", 60, false)
	cert("example.com;*.example.com", 90, true)
	deleted := cert("example.com;*.example.com", 120, false)
	deleted.Set("deleted", now)
	if err := app.Save(deleted); err != nil {
		t.Fatal(err)
	}
	cert("expired.com", -1, false)
	cert("revoked.com", 60, true)
	pending := cert("pending.com", 60, false)
	pending.Set("validityNotBefore", now.AddDate(0, 0, 1))
	if err := app.Save(pending); err != nil {
		t.Fatal(err)
	}
	server := create("servers", map[string]any{"name": "domain server", "host": "192.0.2.1"})
	records := []*core.Record{}
	for _, host := range []string{"example.com", "www.example.com", "nested.www.example.com", "other.com", "expired.com", "revoked.com", "pending.com"} {
		records = append(records, create("domains", map[string]any{"domain": host, "serverRef": server.Id}))
	}
	summaries, err := DomainCertificates(app, records, now)
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []string{"valid", "valid", "", "", "expired", "revoked", "pending"} {
		got := summaries[records[index].Id]
		if want == "" {
			if got != nil {
				t.Fatalf("unexpected match: %+v", got)
			}
			continue
		}
		if got == nil || got.Status != want {
			t.Fatalf("%s: %+v", records[index].GetString("domain"), got)
		}
	}
	if summaries[records[0].Id].ID != current.Id {
		t.Fatal("did not prefer valid renewal")
	}
	encoded, _ := json.Marshal(summaries)
	if strings.Contains(string(encoded), "private") || strings.Contains(string(encoded), "PEM-secret") {
		t.Fatal("summary leaked certificate secrets")
	}
	if err := app.Delete(current); err != nil {
		t.Fatal(err)
	}
	summaries, err = DomainCertificates(app, records, now)
	if err != nil || summaries[records[0].Id].ID != old.Id || summaries[records[0].Id].Status != "expired" {
		t.Fatal("certificate changes did not update summary", err)
	}
}

func TestCertificateHostnameMatching(t *testing.T) {
	for _, tc := range []struct {
		host, names string
		want        bool
	}{
		{"example.com", "EXAMPLE.COM", true}, {"a.example.com", "*.example.com", true},
		{"example.com", "*.example.com", false}, {"a.b.example.com", "*.example.com", false},
		{"fakeexample.com", "example.com", false}, {"example.com", "other.com", false},
	} {
		if got := matchesCertificate(tc.host, DomainCertificate{SubjectName: "example.com", SubjectAltNames: tc.names}); got != tc.want {
			t.Errorf("match %s / %s = %t", tc.host, tc.names, got)
		}
	}
}
