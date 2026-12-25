package security

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

func TestIPAuditLoginAccessAndPermissions(t *testing.T) {
	pb, adminID := attemptTestApp(t)
	bindAudit(pb)
	bindNetwork(pb)
	p := &loginProtection{}
	p.bind(pb)
	admin, _ := pb.FindRecordById(core.CollectionNameSuperusers, adminID)
	admin.SetPassword("Audit-Fixture-Password-2026!")
	if err := pb.Save(admin); err != nil {
		t.Fatal(err)
	}
	r, err := apis.NewRouter(pb)
	if err != nil {
		t.Fatal(err)
	}
	r.GET("/fixture/{id}", func(e *core.RequestEvent) error { return e.JSON(200, map[string]bool{"ok": true}) })
	group := r.Group("/api/security")
	group.Bind(apis.RequireSuperuserAuth())
	bindAuditRoutes(group)
	if err := pb.OnServe().Trigger(&core.ServeEvent{App: pb, Router: r}); err != nil {
		t.Fatal(err)
	}
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, peer, token string, body any, status int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		req.RemoteAddr = peer
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", "203.0.113.99")
		if token != "" {
			req.Header.Set("Authorization", token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	request("GET", "/api/health", "192.0.2.1:1234", "", nil, 200)
	request("GET", "/api/security/ip-records?kind=login", "192.0.2.1:1234", "", nil, 401)
	request("GET", "/fixture/secret-in-path?token=secret-query", "192.0.2.1:1234", "", nil, 200)
	request("GET", "/fixture/secret-in-path?token=secret-query", "192.0.2.1:1234", "", nil, 200)
	path := "/api/collections/_superusers/auth-with-password"
	request("POST", path, "192.0.2.1:1234", "", map[string]any{"identity": admin.Email(), "password": "secret-password"}, 400)
	c := fixedChallenge(t, &p.captchas, loginScope(admin.Email(), "192.0.2.1"), time.Now())
	out := request("POST", path, "192.0.2.1:1234", "", map[string]any{"identity": admin.Email(), "password": "Audit-Fixture-Password-2026!", "captchaId": c.ID, "captchaCode": "ABC234"}, 200)
	token := out["token"].(string)
	collection, _ := pb.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	collection.MFA.Enabled = true
	collection.OTP.Enabled = true
	if err := pb.Save(collection); err != nil {
		t.Fatal(err)
	}
	c = fixedChallenge(t, &p.captchas, loginScope(admin.Email(), "192.0.2.1"), time.Now())
	request("POST", path, "192.0.2.1:1234", "", map[string]any{"identity": admin.Email(), "password": "Audit-Fixture-Password-2026!", "captchaId": c.ID, "captchaCode": "ABC234"}, 401)
	g, _ := networkFor(pb)
	g.Lock()
	g.current, _ = compileNetwork(NetworkPolicy{Enabled: true, AllowedIPs: []string{"192.0.2.1"}})
	g.Unlock()
	request("GET", "/fixture/secret-in-path", "192.0.2.2:1234", token, nil, 403)
	request("POST", path, "192.0.2.2:1234", "", map[string]any{"identity": admin.Email(), "password": "secret-password"}, 403)
	s := pb.Store().Get(auditStoreKey).(*auditStore)
	s.close()
	items := []auditEntry{}
	if err := pb.DB().NewQuery("SELECT * FROM _opsnote_security_events ORDER BY id").All(&items); err != nil {
		t.Fatal(err)
	}
	var loginCount int
	seen := map[string]bool{}
	for _, entry := range items {
		if entry.IP == "203.0.113.99" || strings.Contains(entry.Path, "secret") {
			t.Fatalf("unverified IP or raw URL persisted: %+v", entry)
		}
		if entry.Path == "/api/health" {
			t.Fatal("health probe logged")
		}
		if entry.Kind == "login" {
			loginCount++
			seen[entry.Result] = true
			if entry.IP == "192.0.2.1" && entry.Account != admin.Email() {
				t.Fatal("login account missing")
			}
		}
		if entry.Path == "/fixture/{id}" && entry.Status == 200 && entry.Count != 2 {
			t.Fatal("repeated access not aggregated")
		}
		if entry.IP == "192.0.2.2" && entry.Status != 403 {
			t.Fatal("denied IP status incorrect")
		}
	}
	if loginCount != 4 || !seen["success"] || !seen["failed"] || !seen["mfa_required"] || !seen["blocked"] {
		t.Fatalf("login outcomes missing: %d %+v", loginCount, seen)
	}
	out = request("GET", "/api/security/ip-records?kind=login&ip=192.0.2.1&result=success", "192.0.2.1:1234", token, nil, 200)
	data := out["data"].(map[string]any)
	if data["total"] != float64(1) || len(data["items"].([]any)) != 1 {
		t.Fatalf("filtered audit response wrong: %v", data)
	}
	request("GET", "/api/security/ip-records?kind=bad", "192.0.2.1:1234", token, nil, 400)
	request("GET", "/api/security/ip-records?kind=access&ip=bad", "192.0.2.1:1234", token, nil, 400)
	users, _ := pb.FindCollectionByNameOrId("users")
	user := core.NewRecord(users)
	user.SetEmail("audit-user@example.test")
	user.SetPassword("Audit-User-Password-2026!")
	if err := pb.Save(user); err != nil {
		t.Fatal(err)
	}
	userToken, _ := user.NewAuthToken()
	request("GET", "/api/security/ip-records?kind=access", "192.0.2.1:1234", userToken, nil, 403)
	// 独立原始表不提供集合记录 API，管理员鉴权接口是唯一读取入口。
	request("GET", "/api/collections/_opsnote_security_events/records", "192.0.2.1:1234", userToken, nil, 404)
}

func TestIPAuditRetentionCapacityAndQueue(t *testing.T) {
	pb, _ := attemptTestApp(t)
	s, err := initAuditStore(pb)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, kind := range []string{"access", "login"} {
		_, err := pb.NonconcurrentDB().NewQuery(`WITH RECURSIVE seq(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM seq WHERE x<10005)
 INSERT INTO _opsnote_security_events(kind,ip,peer_ip,account,method,path,status,result,first_seen,last_seen,count,bucket)
 SELECT {:kind},'192.0.2.1','192.0.2.1','','GET','/fixture',200,'allowed',{:now},CASE WHEN x=1 THEN {:old} ELSE {:now} END,1,CAST(x AS TEXT) FROM seq`).Bind(dbx.Params{"kind": kind, "now": now.UnixMilli(), "old": now.Add(-8 * 24 * time.Hour).UnixMilli()}).Execute()
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := s.write(nil, now); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"access", "login"} {
		var count int
		if err := pb.DB().NewQuery("SELECT count(*) FROM _opsnote_security_events WHERE kind={:kind}").Bind(dbx.Params{"kind": kind}).Row(&count); err != nil || count != auditMaxPerKind {
			t.Fatalf("capacity: %d %v", count, err)
		}
	}
	var expired int
	_ = pb.DB().NewQuery("SELECT count(*) FROM _opsnote_security_events WHERE last_seen<{:cutoff}").Bind(dbx.Params{"cutoff": now.Add(-7 * 24 * time.Hour).UnixMilli()}).Row(&expired)
	if expired != 0 {
		t.Fatal("expired entries retained")
	}
	entry := auditEntry{Kind: "access", IP: "192.0.2.2", PeerIP: "192.0.2.2", Method: "GET", Path: "/fixture", Status: 200, Result: "allowed", FirstSeen: now.UnixMilli(), LastSeen: now.UnixMilli(), Count: 1, Bucket: "queue"}
	for i := 0; i < 2050; i++ {
		s.enqueue(entry)
	}
	if s.dropped.Load() != 2 {
		t.Fatal("queue overflow not reported")
	}
	go s.run()
	s.close()
	var count int
	if err := pb.DB().NewQuery("SELECT count FROM _opsnote_security_events WHERE bucket='queue'").Row(&count); err != nil || count != 2048 {
		t.Fatalf("shutdown did not flush: %d %v", count, err)
	}
	if err := s.write(nil, now.Add(8*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var remaining int
	_ = pb.DB().NewQuery("SELECT count(*) FROM _opsnote_security_events").Row(&remaining)
	if remaining != 0 {
		t.Fatal("idle expiry cleanup failed")
	}
}
