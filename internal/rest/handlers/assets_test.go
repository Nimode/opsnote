package handlers

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"

	"github.com/certimate-go/certimate/internal/assets"
	_ "github.com/certimate-go/certimate/migrations"
)

func TestAssetResponses(t *testing.T) {
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	t.Cleanup(func() { app.ResetBootstrapState() })
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	collection, err := app.FindCollectionByNameOrId("websites")
	if err != nil {
		t.Fatal(err)
	}
	key, err := assets.GetCryptor(app)
	if err != nil {
		t.Fatal(err)
	}
	password, err := assets.EncryptString(key, "test password")
	if err != nil {
		t.Fatal(err)
	}
	site := core.NewRecord(collection)
	site.Set("name", "site")
	site.Set("url", "https://example.com")
	site.Set("loginPassword", password)
	if err := app.Save(site); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest("GET", "/", nil)
	request.SetPathValue("websiteId", site.Id)
	event := &core.RequestEvent{App: app, Event: router.Event{Request: request, Response: response}}
	handler := &AssetsHandler{}
	if err := handler.revealWebsitePassword(event); err != nil {
		t.Fatal(err)
	}
	if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Pragma") != "no-cache" {
		t.Fatal("password response is cacheable")
	}
	if response.Code != 200 {
		t.Fatalf("status = %d", response.Code)
	}
	response = httptest.NewRecorder()
	event.Response = response
	if err := handler.serverGroups(event); err != nil {
		t.Fatal(err)
	}
	if response.Body.String() != "{\"code\":0,\"msg\":\"success\",\"data\":{\"groups\":[]}}\n" {
		t.Fatalf("groups response = %s", response.Body)
	}
}

func TestResolveCertificateReference(t *testing.T) {
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	t.Cleanup(func() { app.ResetBootstrapState() })
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	workflows, err := app.FindCollectionByNameOrId("workflow")
	if err != nil {
		t.Fatal(err)
	}
	workflow := core.NewRecord(workflows)
	workflow.Set("name", "certificate source")
	if err := app.Save(workflow); err != nil {
		t.Fatal(err)
	}
	certificates, err := app.FindCollectionByNameOrId("certificate")
	if err != nil {
		t.Fatal(err)
	}
	first, renewed := core.NewRecord(certificates), core.NewRecord(certificates)
	for _, certificate := range []*core.Record{first, renewed} {
		certificate.Set("workflowRef", workflow.Id)
		certificate.Set("workflowNodeId", "apply")
		certificate.Set("subjectName", "renewal.example.test")
		certificate.Set("subjectAltNames", "renewal.example.test, www.renewal.example.test")
		certificate.Set("validityNotAfter", "2027-02-02 12:00:00.000Z")
		certificate.Set("certificate", "certificate contents")
		certificate.Set("privateKey", "private key contents")
		if err := app.SaveNoValidate(certificate); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.Delete(first); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	request := httptest.NewRequest("GET", "/", nil)
	request.SetPathValue("certificateId", first.Id)
	event := &core.RequestEvent{App: app, Event: router.Event{Request: request, Response: response}}
	handler := &AssetsHandler{}
	if err := handler.resolveCertificateReference(event); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Code int
		Data map[string]string
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Code != 200 || result.Code != 0 || len(result.Data) != 4 ||
		result.Data["id"] != renewed.Id || result.Data["subjectName"] != "renewal.example.test" ||
		result.Data["subjectAltNames"] != "renewal.example.test, www.renewal.example.test" ||
		result.Data["validityNotAfter"] != "2027-02-02 12:00:00.000Z" {
		t.Fatalf("unexpected certificate summary: %s", response.Body)
	}

	request.SetPathValue("certificateId", "missing")
	var apiError *router.ApiError
	if err := handler.resolveCertificateReference(event); !errors.As(err, &apiError) || apiError.Status != 404 {
		t.Fatalf("missing certificate error: %v", err)
	}
}
