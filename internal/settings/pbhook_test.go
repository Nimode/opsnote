package settings

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/certimate-go/certimate/internal/app"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

func TestValidateBackupCronOnSettingsUpdate(t *testing.T) {
	if err := app.ValidateCronExpression("0 0 31 2 *"); err == nil {
		t.Fatal("accepted impossible cron expression")
	}
	if err := app.ValidateCronExpression("0 3 * * *"); err != nil {
		t.Fatalf("rejected valid cron expression: %v", err)
	}

	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer pb.ResetBootstrapState()

	admins, err := pb.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	admin := core.NewRecord(admins)
	admin.SetEmail("backup-test@example.com")
	admin.SetPassword("Fixture-Backup-Password-2026!")
	if err := pb.Save(admin); err != nil {
		t.Fatal(err)
	}
	token, err := admin.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}

	bindSettingsBackupValidation(pb)

	router, err := apis.NewRouter(pb)
	if err != nil {
		t.Fatal(err)
	}
	mux, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPatch, "/api/settings", strings.NewReader(`{"backups":{"cron":"0 0 31 2 *"}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for impossible backup cron, got %d: %s", rec.Code, rec.Body.String())
	}

	reqValid := httptest.NewRequest(http.MethodPatch, "/api/settings", strings.NewReader(`{"backups":{"cron":"0 3 * * *"}}`))
	reqValid.Header.Set("Content-Type", "application/json")
	reqValid.Header.Set("Authorization", token)
	recValid := httptest.NewRecorder()
	mux.ServeHTTP(recValid, reqValid)
	if recValid.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid backup cron, got %d: %s", recValid.Code, recValid.Body.String())
	}
}
