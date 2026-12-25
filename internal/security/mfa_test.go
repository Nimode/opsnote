package security

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/hook"
	"github.com/pocketbase/pocketbase/tools/mailer"
)

const mfaFixturePassword = "Fixture-MFA-Password-2026!"

type mfaFixture struct {
	pb             *core.BaseApp
	adminID, token string
	protection     *loginProtection
	mail           chan *mailer.Message
	otp            chan string
	request        func(method, path, token string, body any, status int) map[string]any
}

func newMFAFixture(t *testing.T) *mfaFixture {
	t.Helper()
	t.Setenv("OPSNOTE_MASTER_KEY_FILE", filepath.Join(t.TempDir(), "master.key"))
	pb, id := attemptTestApp(t)
	admin, _ := pb.FindRecordById(core.CollectionNameSuperusers, id)
	admin.SetPassword(mfaFixturePassword)
	if err := pb.Save(admin); err != nil {
		t.Fatal(err)
	}
	bindMFA(pb)
	bindAudit(pb)
	bindNetwork(pb)
	Bind(pb)
	p := &loginProtection{}
	p.bind(pb)
	if err := ConfigureAuthentication(pb); err != nil {
		t.Fatal(err)
	}
	admin, _ = pb.FindRecordById(core.CollectionNameSuperusers, id)
	token, _ := admin.NewAuthToken()
	f := &mfaFixture{pb: pb, adminID: id, token: token, protection: p, mail: make(chan *mailer.Message, 16), otp: make(chan string, 16)}
	pb.OnMailerSend().Bind(&hook.Handler[*core.MailerEvent]{Priority: -1000, Func: func(e *core.MailerEvent) error { f.mail <- e.Message; return nil }})
	pb.OnMailerRecordOTPSend().BindFunc(func(e *core.MailerRecordEvent) error { f.otp <- e.Meta["password"].(string); return e.Next() })
	r, err := apis.NewRouter(pb)
	if err != nil {
		t.Fatal(err)
	}
	group := r.Group("/api/security")
	group.Bind(apis.RequireSuperuserAuth())
	bindMFARoutes(group)
	bindFactorRoutes(group)
	bindRecoveryRoutes(group)
	if err := pb.OnServe().Trigger(&core.ServeEvent{App: pb, Router: r}); err != nil {
		t.Fatal(err)
	}
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	f.request = func(method, path, token string, body any, status int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.RemoteAddr = "192.0.2.5:1234"
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		var result map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &result)
		return result
	}
	return f
}
func (f *mfaFixture) smtpBody() map[string]any {
	return map[string]any{"enabled": true, "host": "smtp.example.test", "port": 465, "tls": true, "authMethod": "PLAIN", "username": "sender@example.test", "password": "fixture-smtp-secret", "senderAddress": "sender@example.test", "senderName": "Fixture", "currentPassword": mfaFixturePassword}
}
func (f *mfaFixture) testMail(t *testing.T, purpose string) (string, string) {
	t.Helper()
	out := f.request("POST", "/api/security/mfa/test", f.token, map[string]any{"email": "admin@example.test", "purpose": purpose, "currentPassword": mfaFixturePassword}, 200)
	select {
	case message := <-f.mail:
		code := regexp.MustCompile(`验证码：(\d{6})`).FindStringSubmatch(message.Text)
		if len(code) != 2 || message.To[0].Address != "admin@example.test" {
			t.Fatal("test email missing code or wrong recipient")
		}
		return out["data"].(map[string]any)["challengeId"].(string), code[1]
	case <-time.After(2 * time.Second):
		t.Fatal("test mail not sent")
		return "", ""
	}
}
func (f *mfaFixture) renewToken(t *testing.T) {
	t.Helper()
	admin, err := f.pb.FindRecordById(core.CollectionNameSuperusers, f.adminID)
	if err != nil {
		t.Fatal(err)
	}
	f.token, err = admin.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
}
func TestMFAConfigurationAndFullLogin(t *testing.T) {
	f := newMFAFixture(t)
	for _, path := range []string{"/api/security/mfa", "/api/security/smtp", "/api/security/mfa/test", "/api/security/mfa/confirm"} {
		method := "POST"
		if path == "/api/security/mfa" {
			method = "GET"
		}
		f.request(method, path, "", nil, 401)
	}
	body := f.smtpBody()
	body["currentPassword"] = "wrong-password"
	f.request("POST", "/api/security/smtp", f.token, body, 400)
	body["currentPassword"] = mfaFixturePassword
	f.request("POST", "/api/security/smtp", f.token, body, 200)
	if !strings.HasPrefix(f.pb.Settings().SMTP.Password, Prefix) {
		t.Fatal("SMTP secret stored unencrypted")
	}
	opened, err := Open(f.pb, f.pb.Settings().SMTP.Password, smtpSecretScope)
	if err != nil || opened != "fixture-smtp-secret" {
		t.Fatal("SMTP secret failed round trip")
	}
	var raw string
	if err := f.pb.DB().NewQuery("SELECT value FROM _params WHERE id='settings'").Row(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "fixture-smtp-secret") {
		t.Fatal("SMTP secret leaked into native settings")
	}
	status := f.request("GET", "/api/security/mfa", f.token, nil, 200)
	encoded, _ := json.Marshal(status)
	if strings.Contains(string(encoded), "fixture-smtp-secret") || strings.Contains(string(encoded), Prefix) {
		t.Fatal("SMTP credential exposed by read API")
	}
	sealed := f.pb.Settings().SMTP.Password
	body["password"] = ""
	f.request("POST", "/api/security/smtp", f.token, body, 200)
	if f.pb.Settings().SMTP.Password != sealed {
		t.Fatal("blank password replaced existing credential")
	}
	id, code := f.testMail(t, "enable")
	f.request("POST", "/api/security/mfa/test", f.token, map[string]any{"email": "admin@example.test", "purpose": "enable", "currentPassword": mfaFixturePassword}, 429)
	confirm := map[string]any{"challengeId": id, "code": "invalid", "currentPassword": mfaFixturePassword}
	f.request("POST", "/api/security/mfa/confirm", f.token, confirm, 400)
	admin, _ := f.pb.FindRecordById(core.CollectionNameSuperusers, f.adminID)
	if admin.Email() != "admin@opsnote.local" {
		t.Fatal("unverified email activated")
	}
	confirm["code"] = code
	f.request("POST", "/api/security/mfa/confirm", f.token, confirm, 200)
	f.request("GET", "/api/security/mfa", f.token, nil, 401)
	f.renewToken(t)
	c, _ := f.pb.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if !c.MFA.Enabled || !c.OTP.Enabled {
		t.Fatal("MFA or OTP not enabled")
	}
	admin, _ = f.pb.FindRecordById(core.CollectionNameSuperusers, f.adminID)
	if admin.Email() != "admin@example.test" || !admin.Verified() {
		t.Fatal("verified mailbox not saved")
	}
	f.request("POST", "/api/security/smtp", f.token, body, 400)
	f.request("PATCH", "/api/settings", f.token, map[string]any{"smtp": map[string]any{"enabled": false}}, 403)
	f.request("PATCH", "/api/settings", f.token, map[string]any{"SMTP": map[string]any{"enabled": false}}, 403)
	f.request("PATCH", "/api/collections/_superusers", f.token, map[string]any{"mfa": map[string]any{"enabled": false}}, 403)
	f.request("PATCH", "/api/collections/_superusers", f.token, map[string]any{"MFA": map[string]any{"enabled": false}}, 403)
	f.request("PATCH", "/api/collections/_superusers/records/"+f.adminID, f.token, map[string]any{"email": "other@example.test"}, 400)
	challenge := fixedChallenge(t, &f.protection.captchas, loginScope(admin.Email(), "192.0.2.5"), time.Now())
	result := f.request("POST", "/api/collections/_superusers/auth-with-password", "", map[string]any{"identity": admin.Email(), "password": mfaFixturePassword, "captchaId": challenge.ID, "captchaCode": "ABC234"}, 401)
	mfaID := result["mfaId"].(string)
	otpResult := f.request("POST", "/api/collections/_superusers/request-otp", "", map[string]any{"email": admin.Email()}, 200)
	var otpCode string
	select {
	case otpCode = <-f.otp:
	case <-time.After(2 * time.Second):
		t.Fatal("native OTP not generated")
	}
	logged := f.request("POST", "/api/collections/_superusers/auth-with-otp", "", map[string]any{"otpId": otpResult["otpId"], "password": otpCode, "mfaId": mfaID}, 200)
	if logged["token"] == nil {
		t.Fatal("MFA login did not issue token")
	}
	// 仅邮件验证码不能绕过第二因素。
	otpResult = f.request("POST", "/api/collections/_superusers/request-otp", "", map[string]any{"email": admin.Email()}, 200)
	select {
	case otpCode = <-f.otp:
	case <-time.After(2 * time.Second):
		t.Fatal("OTP not generated")
	}
	f.request("POST", "/api/collections/_superusers/auth-with-otp", "", map[string]any{"otpId": otpResult["otpId"], "password": otpCode}, 401)
	// 清空模拟邮件队列，后续仅检查关闭验证邮件。
	for len(f.mail) > 0 {
		<-f.mail
	}
	m := f.pb.Store().Get(mfaManagerKey).(*mfaManager)
	m.Lock()
	m.lastSent[f.adminID] = time.Now().Add(-time.Minute)
	m.Unlock()
	id, code = f.testMail(t, "export")
	data := sensitiveInput{CurrentPassword: mfaFixturePassword, Code: code, ChallengeID: id}
	f.request("POST", "/api/security/mfa/confirm", f.token, data, 400)
	ch := m.challenges[f.adminID]
	if ch.Purpose != "export" || ch.ID != id {
		t.Fatal("export challenge changed MFA")
	}
	m.Lock()
	m.lastSent[f.adminID] = time.Now().Add(-time.Minute)
	m.Unlock()
	id, code = f.testMail(t, "disable")
	confirm["challengeId"] = id
	confirm["code"] = code
	f.request("POST", "/api/security/mfa/confirm", f.token, confirm, 200)
	f.request("GET", "/api/security/mfa", f.token, nil, 401)
	c, _ = f.pb.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if c.MFA.Enabled || c.OTP.Enabled {
		t.Fatal("MFA or OTP remained enabled")
	}
}

func TestMFAChallengeInvalidationAndMailFailure(t *testing.T) {
	f := newMFAFixture(t)
	body := f.smtpBody()
	f.request("POST", "/api/security/smtp", f.token, body, 200)
	m := f.pb.Store().Get(mfaManagerKey).(*mfaManager)
	id, code := f.testMail(t, "enable")
	confirm := map[string]any{"challengeId": id, "code": code, "currentPassword": mfaFixturePassword}
	// 不同会话无法使用原会话的收信凭据。
	admin, _ := f.pb.FindRecordById(core.CollectionNameSuperusers, f.adminID)
	otherSession, err := admin.NewStaticAuthToken(time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	f.request("POST", "/api/security/mfa/confirm", otherSession, confirm, 400)
	f.pb.OnMailerSend().Bind(&hook.Handler[*core.MailerEvent]{Id: "mailFailure", Priority: -2000, Func: func(e *core.MailerEvent) error { return errors.New("fixture send error") }})
	m.Lock()
	m.lastSent[f.adminID] = time.Now().Add(-time.Minute)
	m.Unlock()
	f.request("POST", "/api/security/mfa/test", f.token, map[string]any{"email": "admin@example.test", "purpose": "enable", "currentPassword": mfaFixturePassword}, 400)
	f.request("POST", "/api/security/mfa/confirm", f.token, confirm, 400)
	f.pb.OnMailerSend().Unbind("mailFailure")
	m.Lock()
	m.lastSent[f.adminID] = time.Now().Add(-time.Minute)
	m.Unlock()
	id, code = f.testMail(t, "enable")
	confirm["challengeId"] = id
	confirm["code"] = code
	m.Lock()
	challenge := m.challenges[f.adminID]
	challenge.Expires = time.Now().Add(-time.Second)
	m.challenges[f.adminID] = challenge
	m.Unlock()
	f.request("POST", "/api/security/mfa/confirm", f.token, confirm, 400)
	m.Lock()
	m.lastSent[f.adminID] = time.Now().Add(-time.Minute)
	m.Unlock()
	id, code = f.testMail(t, "enable")
	confirm["challengeId"] = id
	confirm["code"] = code
	f.request("POST", "/api/security/smtp", f.token, body, 200)
	f.request("POST", "/api/security/mfa/confirm", f.token, confirm, 400)
	m.Lock()
	m.lastSent[f.adminID] = time.Now().Add(-time.Minute)
	m.Unlock()
	id, code = f.testMail(t, "enable")
	confirm["challengeId"] = id
	confirm["code"] = "not-code"
	for i := 0; i < 5; i++ {
		f.request("POST", "/api/security/mfa/confirm", f.token, confirm, 400)
	}
	confirm["code"] = code
	f.request("POST", "/api/security/mfa/confirm", f.token, confirm, 400)
	c, _ := f.pb.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if c.MFA.Enabled {
		t.Fatal("invalid challenge enabled MFA")
	}
}
