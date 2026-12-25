package security

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/certimate-go/certimate/migrations"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

func fixedChallenge(t *testing.T, s *captchaStore, scope captchaScope, now time.Time) *loginCaptcha {
	t.Helper()
	c, err := s.issue(scope, now)
	if err != nil {
		t.Fatal(err)
	}
	s.Lock()
	e := s.items[c.ID]
	e.digest = sha256.Sum256([]byte("ABC234"))
	s.items[c.ID] = e
	s.Unlock()
	return c
}
func TestCaptchaExpiryBindingRefreshAndSingleUse(t *testing.T) {
	s := &captchaStore{}
	now := time.Now()
	scope := loginScope("admin@example.com", "192.0.2.1")
	c := fixedChallenge(t, s, scope, now)
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(c.Image, "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil || img.Bounds().Dx() != 208 {
		t.Fatal("invalid captcha image")
	}
	raw, _ := json.Marshal(c)
	if bytes.Contains(raw, []byte("ABC234")) {
		t.Fatal("answer exposed")
	}
	if s.consume(scope, c.ID, "wrong", now) || s.consume(scope, c.ID, "ABC234", now) {
		t.Fatal("incorrect answer or replay accepted")
	}
	c = fixedChallenge(t, s, scope, now)
	if s.consume(loginScope(scope.identity, "192.0.2.2"), c.ID, "ABC234", now) {
		t.Fatal("IP binding bypassed")
	}
	c = fixedChallenge(t, s, scope, now)
	if s.consume(loginScope("other@example.com", scope.ip), c.ID, "ABC234", now) {
		t.Fatal("account binding bypassed")
	}
	c = fixedChallenge(t, s, scope, now)
	if s.consume(scope, c.ID, "ABC234", now.Add(captchaTTL)) {
		t.Fatal("expired captcha accepted")
	}
	c = fixedChallenge(t, s, scope, now)
	next := fixedChallenge(t, s, scope, now)
	if s.consume(scope, c.ID, "ABC234", now) || !s.consume(scope, next.ID, " abc234 ", now) {
		t.Fatal("refresh or case handling failed")
	}
	c = fixedChallenge(t, s, scope, now)
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.consume(scope, c.ID, "ABC234", now) {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatal("concurrent reuse accepted")
	}
	s.Lock()
	for i := 0; i < captchaCapacity; i++ {
		s.items[time.Unix(int64(i), 0).String()] = captchaEntry{scope: captchaScope{identity: "other"}, expires: now.Add(captchaTTL)}
	}
	s.Unlock()
	if _, err := s.issue(scope, now); err == nil {
		t.Fatal("capacity not enforced")
	}
	if _, err := s.issue(scope, now.Add(captchaTTL)); err != nil {
		t.Fatal("expired entries not reclaimed")
	}
}

func TestNativePasswordLoginRequiresCaptchaAndRecovers(t *testing.T) {
	t.Setenv("CERTIMATE_ADMIN_USERNAME", "admin")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD_FILE", "")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD", "Fixture-Password-Safe-42")
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	t.Cleanup(func() { _ = pb.ResetBootstrapState() })
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	p := &loginProtection{}
	p.bind(pb)
	r, err := apis.NewRouter(pb)
	if err != nil {
		t.Fatal(err)
	}
	if err := pb.OnServe().Trigger(&core.ServeEvent{App: pb, Router: r}); err != nil {
		t.Fatal(err)
	}
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	post := func(path string, body map[string]any, status int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		request.Header.Set("Content-Type", "application/json")
		request.RemoteAddr = "192.0.2.1:1234"
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s: status %d: %s", path, response.Code, response.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	identity := "admin@opsnote.local"
	path := "/api/collections/_superusers/auth-with-password"
	scope := loginScope(identity, "192.0.2.1")
	status := post("/api/security/login-captcha", map[string]any{"identity": identity}, 200)
	if status["data"].(map[string]any)["required"] != true {
		t.Fatal("captcha not required on first login")
	}
	out := post(path, map[string]any{"identity": identity, "password": "Fixture-Password-Safe-42"}, 400)
	if out["data"].(map[string]any)["captchaRequired"] != true {
		t.Fatal("first password login bypassed captcha")
	}
	collection, _ := pb.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	byID := "/api/collections/" + collection.Id + "/auth-with-password"
	post(byID, map[string]any{"identity": identity, "password": "Fixture-Password-Safe-42"}, 400)
	post(path, map[string]any{"identity": "ADMIN@OPSNOTE.LOCAL", "password": "Fixture-Password-Safe-42"}, 400)
	other := post("/api/security/login-captcha", map[string]any{"identity": "another@example.com"}, 200)
	if other["data"].(map[string]any)["required"] != true {
		t.Fatal("another account did not require captcha")
	}
	challenge := post("/api/security/login-captcha", map[string]any{"identity": identity}, 200)["data"].(map[string]any)
	if challenge["id"] == nil || !strings.HasPrefix(challenge["image"].(string), "data:image/png;base64,") {
		t.Fatal("challenge not issued")
	}
	c := fixedChallenge(t, &p.captchas, scope, time.Now())
	post(path, map[string]any{"identity": identity, "password": "Fixture-Password-Safe-42", "captchaId": c.ID, "captchaCode": "wrong"}, 400)
	post(path, map[string]any{"identity": identity, "password": "Fixture-Password-Safe-42", "captchaId": c.ID, "captchaCode": "ABC234"}, 400)
	for i := 0; i < 5; i++ {
		c = fixedChallenge(t, &p.captchas, scope, time.Now())
		post(path, map[string]any{"identity": identity, "password": "wrong-password", "captchaId": c.ID, "captchaCode": "ABC234"}, 400)
	}
	c = fixedChallenge(t, &p.captchas, scope, time.Now())
	post(path, map[string]any{"identity": identity, "password": "Fixture-Password-Safe-42", "captchaId": c.ID, "captchaCode": "ABC234"}, 429)
	admin, _ := pb.FindFirstRecordByData(core.CollectionNameSuperusers, "email", identity)
	if _, err := pb.NonconcurrentDB().NewQuery("UPDATE _opsnote_login_attempts SET blocked_until=0").Execute(); err != nil {
		t.Fatal(err)
	}
	c = fixedChallenge(t, &p.captchas, scope, time.Now())
	out = post(byID, map[string]any{"identity": identity, "password": "Fixture-Password-Safe-42", "captchaId": c.ID, "captchaCode": "abc234"}, 200)
	if out["token"] == nil {
		t.Fatal("correct captcha did not authenticate")
	}
	row, _ := readAttempt(pb, admin.Id)
	if row.Failures != 0 {
		t.Fatal("successful login did not reset failures")
	}
	post(path, map[string]any{"identity": identity, "password": "Fixture-Password-Safe-42"}, 400)
	// 二次认证挑战继续由 PocketBase 处理，不当作密码错误累计。
	collection.MFA.Enabled = true
	collection.OTP.Enabled = true
	if err := pb.Save(collection); err != nil {
		t.Fatal(err)
	}
	c = fixedChallenge(t, &p.captchas, scope, time.Now())
	out = post(path, map[string]any{"identity": identity, "password": "Fixture-Password-Safe-42", "captchaId": c.ID, "captchaCode": "ABC234"}, 401)
	row, _ = readAttempt(pb, admin.Id)
	if out["mfaId"] == nil || row.Failures != 0 {
		t.Fatal("MFA challenge disrupted")
	}
}

func TestLoopbackSkipsCaptchaUntilRepeatedFailures(t *testing.T) {
	t.Setenv("CERTIMATE_ADMIN_USERNAME", "admin")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD_FILE", "")
	t.Setenv("CERTIMATE_ADMIN_PASSWORD", "Fixture-Password-Safe-42")
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	t.Cleanup(func() { _ = pb.ResetBootstrapState() })
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	p := &loginProtection{}
	p.bind(pb)
	r, err := apis.NewRouter(pb)
	if err != nil {
		t.Fatal(err)
	}
	if err := pb.OnServe().Trigger(&core.ServeEvent{App: pb, Router: r}); err != nil {
		t.Fatal(err)
	}
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	postLocal := func(path string, body map[string]any, status int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		request.Header.Set("Content-Type", "application/json")
		request.RemoteAddr = "127.0.0.1:43210"
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s: status %d: %s", path, response.Code, response.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	identity := "admin@opsnote.local"
	loginPath := "/api/collections/_superusers/auth-with-password"
	status := postLocal("/api/security/login-captcha", map[string]any{"identity": identity}, 200)
	if status["data"].(map[string]any)["required"] != false {
		t.Fatal("loopback unexpectedly required captcha before failures")
	}
	okRes := postLocal(loginPath, map[string]any{"identity": identity, "password": "Fixture-Password-Safe-42"}, 200)
	if okRes["token"] == nil {
		t.Fatal("loopback login without captcha failed")
	}
	for i := 0; i < 6; i++ {
		badRes := postLocal(loginPath, map[string]any{"identity": identity, "password": "wrong-password"}, 400)
		if badRes["data"] != nil {
			if m, ok := badRes["data"].(map[string]any); ok && m["captchaRequired"] == true {
				t.Fatal("loopback unexpectedly required captcha after password failures")
			}
		}
	}
	statusAfter := postLocal("/api/security/login-captcha", map[string]any{"identity": identity}, 200)
	if statusAfter["data"].(map[string]any)["required"] != false {
		t.Fatal("loopback unexpectedly enabled captcha")
	}
	okAfterRes := postLocal(loginPath, map[string]any{"identity": identity, "password": "Fixture-Password-Safe-42"}, 200)
	if okAfterRes["token"] == nil {
		t.Fatal("loopback login was blocked after repeated failures")
	}
}
