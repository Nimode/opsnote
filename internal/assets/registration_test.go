package assets

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"

	"github.com/certimate-go/certimate/internal/domainlookup"
)

func TestRegistrationRequestModes(t *testing.T) {
	app := assetTestApp(t)
	collection, _ := app.FindCollectionByNameOrId("domains")
	lookup := &mockRegistration{result: domainlookup.Result{Domain: "example.com", Status: "success", RegisteredAt: "2001-01-01T00:00:00Z", ExpiresAt: "2027-01-01T00:00:00Z", QueriedAt: time.Now()}}
	invoke := func(record *core.Record, body map[string]any) {
		t.Helper()
		encoded, _ := json.Marshal(body)
		request := httptest.NewRequest("POST", "/", strings.NewReader(string(encoded)))
		request.Header.Set("Content-Type", "application/json")
		event := &core.RecordRequestEvent{RequestEvent: &core.RequestEvent{App: app, Event: router.Event{Request: request, Response: httptest.NewRecorder()}}, Record: record}
		if err := registrationRequestHook(lookup)(event); err != nil {
			t.Fatal(err)
		}
	}
	record := core.NewRecord(collection)
	record.Set("domain", "https://www.example.com/path")
	invoke(record, map[string]any{"domain": "https://www.example.com/path"})
	if !record.GetBool("autoLookup") || lookup.calls != 1 || record.GetDateTime("expiresAt").Time().Year() != 2027 {
		t.Fatal("create did not auto lookup")
	}
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	record, _ = app.FindRecordById("domains", record.Id)
	record.Set("expiresAt", "2030-01-01T00:00:00Z")
	invoke(record, map[string]any{"remark": "edited", "expiresAt": "2030-01-01T00:00:00Z"})
	if lookup.calls != 1 || record.GetDateTime("expiresAt").Time().Year() != 2027 {
		t.Fatal("edit overwrote automatic date")
	}
	record.Set("autoLookup", false)
	record.Set("expiresAt", "2030-01-01T00:00:00Z")
	invoke(record, map[string]any{"autoLookup": false, "expiresAt": "2030-01-01T00:00:00Z"})
	if lookup.calls != 1 || record.GetDateTime("expiresAt").Time().Year() != 2030 {
		t.Fatal("manual maintenance rejected")
	}
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	record, _ = app.FindRecordById("domains", record.Id)
	record.Set("autoLookup", true)
	invoke(record, map[string]any{"autoLookup": true})
	if lookup.calls != 2 || record.GetDateTime("expiresAt").Time().Year() != 2027 {
		t.Fatal("re-enable did not synchronize")
	}
	record.Set("domain", "other.com")
	lookup.result = domainlookup.Result{Domain: "other.com", Status: "failed", QueriedAt: time.Now()}
	invoke(record, map[string]any{"domain": "other.com"})
	if !record.GetDateTime("expiresAt").IsZero() || !record.GetDateTime("registeredAt").IsZero() {
		t.Fatal("domain change retained unrelated dates")
	}
}

type mockRegistration struct {
	result domainlookup.Result
	calls  int
	during func()
}

func (m *mockRegistration) Lookup(context.Context, string) domainlookup.Result {
	m.calls++
	if m.during != nil {
		m.during()
	}
	return m.result
}

func TestRegistrationSyncPreservesDatesAndManualEdits(t *testing.T) {
	app := assetTestApp(t)
	collection, _ := app.FindCollectionByNameOrId("domains")
	record := core.NewRecord(collection)
	record.Set("domain", "example.com")
	record.Set("autoLookup", true)
	record.Set("registeredAt", "2000-01-01T00:00:00Z")
	record.Set("expiresAt", "2027-01-01T00:00:00Z")
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	lookup := &mockRegistration{result: domainlookup.Result{Domain: "example.com", Status: "failed", QueriedAt: now, Message: "unavailable"}}
	updated, err := RefreshDomainRegistration(context.Background(), app, record.Id, lookup)
	if err != nil || updated.GetDateTime("expiresAt").Time().Year() != 2027 || updated.GetDateTime("registeredAt").Time().Year() != 2000 {
		t.Fatal("failure overwrote dates", err)
	}
	lookup.result = domainlookup.Result{Domain: "example.com", ExpiresAt: "2028-01-01T00:00:00Z", Status: "partial", QueriedAt: now.Add(time.Second)}
	updated, err = RefreshDomainRegistration(context.Background(), app, record.Id, lookup)
	if err != nil || updated.GetDateTime("expiresAt").Time().Year() != 2028 || updated.GetDateTime("registeredAt").Time().Year() != 2000 {
		t.Fatal("partial update failed", err)
	}
	lookup.during = func() {
		latest, _ := app.FindRecordById("domains", record.Id)
		latest.Set("autoLookup", false)
		latest.Set("expiresAt", "2029-01-01T00:00:00Z")
		if err := app.Save(latest); err != nil {
			t.Fatal(err)
		}
	}
	updated, err = RefreshDomainRegistration(context.Background(), app, record.Id, lookup)
	if err != nil || updated.GetDateTime("expiresAt").Time().Year() != 2029 {
		t.Fatal("in-flight query overwrote manual edit", err)
	}
	if _, err := RefreshDomainRegistration(context.Background(), app, record.Id, lookup); err == nil {
		t.Fatal("manual mode allowed synchronization")
	}
	lookup.during = nil
	lookup.calls = 0
	if err := SyncDomainRegistrations(context.Background(), app, lookup, now.Add(48*time.Hour)); err != nil || lookup.calls != 0 {
		t.Fatal("scheduler queried manual domain", err)
	}
	updated.Set("autoLookup", true)
	updated.Set("registrationInfo", domainlookup.Result{Status: "success", QueriedAt: now})
	if err := app.Save(updated); err != nil {
		t.Fatal(err)
	}
	if err := SyncDomainRegistrations(context.Background(), app, lookup, now.Add(time.Hour)); err != nil || lookup.calls != 0 {
		t.Fatal("scheduler ignored freshness", err)
	}
	if err := SyncDomainRegistrations(context.Background(), app, lookup, now.Add(24*time.Hour)); err != nil || lookup.calls != 1 {
		t.Fatal("scheduler did not update due domain", err)
	}
}
