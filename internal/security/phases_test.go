package security

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/certimate-go/certimate/internal/adminsetup"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pquerna/otp/totp"
)

func TestSetupLifecycle(t *testing.T) {
	root := t.TempDir()
	key := filepath.Join(root, "keys", "master.key")
	t.Setenv("OPSNOTE_MASTER_KEY_FILE", key)
	t.Setenv("CERTIMATE_ADMIN_PASSWORD", "")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD_FILE", "")
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: filepath.Join(root, "data")})
	defer pb.ResetBootstrapState()
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	BindAuth(pb)
	Bind(pb)
	if err := Initialize(pb); err != nil {
		t.Fatal(err)
	}
	if err := ConfigureAuthentication(pb); err != nil {
		t.Fatal(err)
	}
	r, err := apis.NewRouter(pb)
	if err != nil {
		t.Fatal(err)
	}
	if err = pb.OnServe().Trigger(&core.ServeEvent{App: pb, Router: r}); err != nil {
		t.Fatal(err)
	}
	if a, ok := pb.Store().Get(auditStoreKey).(*auditStore); ok {
		defer a.close()
	}
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(adminsetup.Path(key)); !os.IsNotExist(statErr) {
		t.Fatal("unexpected setup token file created")
	}
	a, err := pb.FindAuthRecordByEmail(core.CollectionNameSuperusers, "admin@opsnote.local")
	if err != nil || !a.ValidatePassword(adminsetup.DefaultPassword) {
		t.Fatal("default admin account missing")
	}
	if !MustChangePassword(a) {
		t.Fatal("default admin should require password change")
	}
	statusReq := httptest.NewRequest(http.MethodGet, "/api/security/setup", nil)
	statusRec := httptest.NewRecorder()
	mux.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("setup status %d", statusRec.Code)
	}
	var setupResp struct {
		Data struct {
			Pending        bool `json:"pending"`
			Active         bool `json:"active"`
			DefaultAccount bool `json:"defaultAccount"`
		} `json:"data"`
	}
	if err = json.Unmarshal(statusRec.Body.Bytes(), &setupResp); err != nil {
		t.Fatal(err)
	}
	if setupResp.Data.Pending || !setupResp.Data.DefaultAccount {
		t.Fatalf("unexpected setup state: %+v", setupResp.Data)
	}
	pass := "Fixture-First-Admin-2026!"
	a.SetPassword(pass)
	if err = pb.Save(a); err != nil {
		t.Fatal(err)
	}
	if MustChangePassword(a) {
		t.Fatal("strong password still flagged as must change")
	}
	statusReq2 := httptest.NewRequest(http.MethodGet, "/api/security/setup", nil)
	statusRec2 := httptest.NewRecorder()
	mux.ServeHTTP(statusRec2, statusReq2)
	if err = json.Unmarshal(statusRec2.Body.Bytes(), &setupResp); err != nil {
		t.Fatal(err)
	}
	if setupResp.Data.DefaultAccount {
		t.Fatalf("defaultAccount remained true after password update")
	}
	if err = adminsetup.EnsureTable(pb); err != nil {
		t.Fatal(err)
	}
	if _, err = pb.NonconcurrentDB().NewQuery("DELETE FROM _superusers WHERE id={:id}").Bind(map[string]any{"id": a.Id}).Execute(); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(adminsetup.Path(key), []byte("stale-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = pb.NonconcurrentDB().NewQuery("INSERT OR REPLACE INTO _opsnote_setup (id, digest, expires, failures) VALUES (1, 'old', 1, 5)").Execute(); err != nil {
		t.Fatal(err)
	}
	if err = ConfigureAuthentication(pb); err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(adminsetup.Path(key)); !os.IsNotExist(statErr) {
		t.Fatal("stale setup token file not removed")
	}
	recovered, err := pb.FindAuthRecordByEmail(core.CollectionNameSuperusers, "admin@opsnote.local")
	if err != nil || !recovered.ValidatePassword(adminsetup.DefaultPassword) {
		t.Fatal("stuck setup DB was not recovered to default admin")
	}
}

func TestAuthenticatorLifecycle(t *testing.T) {
	f := newMFAFixture(t)
	f.request("POST", "/api/security/totp/start", "", map[string]string{}, 401)
	body := map[string]string{"currentPassword": mfaFixturePassword}
	start := f.request("POST", "/api/security/totp/start", f.token, body, 200)["data"].(map[string]any)
	secret := start["secret"].(string)
	code, err := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	body["code"] = "invalid"
	f.request("POST", "/api/security/totp/enable", f.token, body, 400)
	body["code"] = code
	result := f.request("POST", "/api/security/totp/enable", f.token, body, 200)["data"].(map[string]any)
	codes := result["codes"].([]any)
	if len(codes) != 10 {
		t.Fatal("missing recovery codes")
	}
	f.request("GET", "/api/security/mfa", f.token, nil, 401)
	stored, err := getFactor(f.pb, f.adminID)
	if err != nil || stored == nil || strings.Contains(stored.Secret, secret) || strings.Contains(stored.Codes, codes[0].(string)) {
		t.Fatal("factor secret not protected")
	}
	login := func(value string, want int) {
		t.Helper()
		ch := fixedChallenge(t, &f.protection.captchas, loginScope("admin@opsnote.local", "192.0.2.5"), time.Now())
		res := f.request("POST", "/api/collections/_superusers/auth-with-password", "", map[string]any{"identity": "admin@opsnote.local", "password": mfaFixturePassword, "captchaId": ch.ID, "captchaCode": "ABC234", "factorCode": value}, want)
		if (res["token"] != nil) != (want == 200) {
			t.Fatal("unexpected login token state")
		}
	}
	login("", 403)
	login(code, 403)
	current, _ := totp.GenerateCode(secret, time.Now())
	login(current, 200)
	login(current, 403)
	login(codes[0].(string), 200)
	login(codes[0].(string), 403)
	f.renewToken(t)
	body["code"] = codes[1].(string)
	f.request("POST", "/api/security/totp/disable", f.token, body, 200)
	if factor, err := getFactor(f.pb, f.adminID); err != nil || factor != nil {
		t.Fatal("factor not disabled")
	}
	login("", 200)
}

func TestKeyExportVerifyAndOfflineRestore(t *testing.T) {
	f := newMFAFixture(t)
	if err := Initialize(f.pb); err != nil {
		t.Fatal(err)
	}
	path := KeyPath(f.pb)
	key, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]string{"currentPassword": mfaFixturePassword, "recoveryPassword": mfaFixturePassword}
	f.request("POST", "/api/security/key/export", "", body, 401)
	f.request("POST", "/api/security/key/export", f.token, body, 400)
	body["recoveryPassword"] = "Another-Fixture-Secret-2026!"
	res := f.request("POST", "/api/security/key/export", f.token, body, 200)["data"].(map[string]any)
	body["bundle"] = res["bundle"].(string)
	body["recoveryPassword"] = "Wrong-Recovery-Password!"
	f.request("POST", "/api/security/key/verify", f.token, body, 400)
	body["recoveryPassword"] = "Another-Fixture-Secret-2026!"
	f.request("POST", "/api/security/key/verify", f.token, body, 200)
	status := f.request("GET", "/api/security/key/status", f.token, nil, 200)["data"].(map[string]any)
	if status["healthy"] != true || status["key"].(map[string]any)["verified"].(float64) == 0 {
		t.Fatal("status")
	}
	restore := func() error { return RestoreKey(f.pb, body["bundle"], body["recoveryPassword"]) }
	if restore() == nil {
		t.Fatal("overwrote existing key")
	}
	if err = os.WriteFile(path, make([]byte, 32), 0600); err != nil {
		t.Fatal(err)
	}
	if Initialize(f.pb) == nil {
		t.Fatal("wrong key accepted")
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if Initialize(f.pb) == nil {
		t.Fatal("missing key regenerated")
	}
	if err = restore(); err != nil {
		t.Fatal(err)
	}
	if err = Initialize(f.pb); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !bytes.Equal(b, key) {
		t.Fatal("key changed")
	}
}
