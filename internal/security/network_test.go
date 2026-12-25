package security

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

func TestTrustedProxyResolution(t *testing.T) {
	c, err := compileNetwork(NetworkPolicy{TrustedProxies: []string{"127.0.0.1", "10.0.0.0/8"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		peer, header, want string
		bad                bool
	}{
		{"192.0.2.1", "127.0.0.1", "192.0.2.1", false},
		{"127.0.0.1", "198.51.100.5", "198.51.100.5", false},
		{"127.0.0.1", "203.0.113.99, 198.51.100.5, 10.0.0.2", "198.51.100.5", false},
		{"127.0.0.1", "::ffff:198.51.100.5", "198.51.100.5", false},
		{"127.0.0.1", "", "", true},
		{"127.0.0.1", "bad, 198.51.100.5", "", true},
		{"192.0.2.1", "malformed", "192.0.2.1", false},
	} {
		ip, err := resolveClientIP(tc.peer, tc.header, c)
		if (err != nil) != tc.bad || err == nil && ip.String() != tc.want {
			t.Fatalf("%+v got %v %v", tc, ip, err)
		}
	}
	for _, items := range [][]string{{"0.0.0.0/0"}, {"::/0"}, {"not-an-IP"}, {"fe80::1%eth0"}} {
		if _, _, err := parseNetworkList(items); err == nil {
			t.Fatalf("invalid network accepted: %v", items)
		}
	}
}

func TestNetworkPolicyAPIAndSpoofResistance(t *testing.T) {
	pb, _ := attemptTestApp(t)
	BindAuth(pb)
	admin, _ := pb.FindFirstRecordByData(core.CollectionNameSuperusers, "email", "admin@opsnote.local")
	admin.SetPassword("Fixture-Network-Admin-2026!")
	if err := pb.Save(admin); err != nil {
		t.Fatal(err)
	}
	if err := ConfigureAuthentication(pb); err != nil {
		t.Fatal(err)
	}
	admin, _ = pb.FindRecordById(core.CollectionNameSuperusers, admin.Id)
	token, err := admin.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	r, err := apis.NewRouter(pb)
	if err != nil {
		t.Fatal(err)
	}
	r.GET("/client", func(e *core.RequestEvent) error {
		return e.JSON(200, map[string]string{"client": verifiedClientIP(e), "native": e.RealIP()})
	})
	if err := pb.OnServe().Trigger(&core.ServeEvent{App: pb, Router: r}); err != nil {
		t.Fatal(err)
	}
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, peer, xff string, body any, auth bool, status int) map[string]any {
		t.Helper()
		var b bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&b).Encode(body)
		}
		req := httptest.NewRequest(method, path, &b)
		req.RemoteAddr = peer
		req.Header.Set("Content-Type", "application/json")
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
			req.Header.Set("X-Real-IP", xff)
		}
		if auth {
			req.Header.Set("Authorization", token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s (%s): %d %s", method, path, peer, w.Code, w.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	request("GET", "/api/security/network", "192.0.2.1:1234", "", nil, false, 401)
	info := request("GET", "/api/security/network", "192.0.2.1:1234", "203.0.113.9", nil, true, 200)["data"].(map[string]any)
	if info["currentIP"] != "192.0.2.1" || info["policy"].(map[string]any)["enabled"] != false {
		t.Fatal("default restriction or client address wrong")
	}
	policy := NetworkPolicy{Enabled: true, AllowedIPs: []string{"192.0.2.1", "2001:db8::/32"}}
	request("POST", "/api/security/network", "192.0.2.1:1234", "", policy, true, 200)
	request("GET", "/client", "192.0.2.2:1234", "192.0.2.1", nil, false, 403)
	info = request("GET", "/client", "[::ffff:192.0.2.1]:1234", "203.0.113.5", nil, false, 200)
	if info["native"] != "192.0.2.1" || info["client"] != "192.0.2.1" {
		t.Fatal("forged proxy headers survived")
	}
	request("GET", "/client", "[2001:db8::5]:1234", "", nil, false, 200)
	request("GET", "/client", "[2001:db9::5]:1234", "", nil, false, 403)
	request("GET", "/api/health", "127.0.0.1:1234", "", nil, false, 200)
	request("GET", "/api/security/network", "127.0.0.1:1234", "", nil, true, 403)
	request("POST", "/api/security/network", "192.0.2.1:1234", "", NetworkPolicy{Enabled: true, AllowedIPs: []string{"192.0.2.2"}}, true, 400)
	request("POST", "/api/security/network", "192.0.2.1:1234", "", NetworkPolicy{Enabled: true, AllowedIPs: []string{"0.0.0.0/0"}}, true, 400)
	policy.TrustedProxies = []string{"127.0.0.1"}
	request("POST", "/api/security/network", "192.0.2.1:1234", "", policy, true, 200)
	request("GET", "/client", "127.0.0.1:1234", "192.0.2.2, 192.0.2.1", nil, false, 200)
	request("GET", "/client", "127.0.0.1:1234", "192.0.2.1, 192.0.2.2", nil, false, 403)
	request("GET", "/client", "127.0.0.1:1234", "", nil, false, 403)
	stored, err := pb.FindFirstRecordByData("settings", "name", networkSettingsName)
	if err != nil {
		t.Fatal(err)
	}
	var saved NetworkPolicy
	if err := DecodeJSON(pb, stored, "content", &saved); err != nil || !saved.Enabled || len(saved.TrustedProxies) != 1 {
		t.Fatal("policy did not persist")
	}
	users, _ := pb.FindCollectionByNameOrId("users")
	if users.CreateRule != nil || users.PasswordAuth.Enabled {
		t.Fatal("unused ordinary user authentication remained open")
	}
	request("POST", "/api/security/network", "192.0.2.1:1234", "", NetworkPolicy{}, true, 200)
	request("GET", "/client", "192.0.2.2:1234", "", nil, false, 200)
}
