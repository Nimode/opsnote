package domainlookup

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRegistrationLookupLive(t *testing.T) {
	if os.Getenv("OPSNOTE_DOMAIN_LOOKUP_LIVE") != "1" {
		t.Skip("set OPSNOTE_DOMAIN_LOOKUP_LIVE=1 for public registry checks")
	}
	client := NewClient()
	transport := client.http.Transport
	client.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		response, err := transport.RoundTrip(r)
		if err != nil {
			t.Log("HTTP", r.URL.String(), err)
		}
		return response, err
	})
	query := client.whois
	client.whois = func(ctx context.Context, host, domain string) (string, error) {
		body, err := query(ctx, host, domain)
		if err != nil {
			t.Log("WHOIS", host, err)
		}
		return body, err
	}
	hosts := []string{"cloudflare.com", "aliyun.com", "baidu.cn"}
	if input := os.Getenv("OPSNOTE_DOMAIN_LOOKUP_LIVE_DOMAINS"); input != "" {
		hosts = strings.Split(input, ",")
	}
	for _, host := range hosts {
		result := client.Lookup(context.Background(), host)
		encoded, _ := json.Marshal(result)
		t.Log(string(encoded))
	}
}

func TestRegisteredDomain(t *testing.T) {
	for raw, expected := range map[string]string{"https://WWW.Example.com/a": "example.com", "a.b.example.co.uk": "example.co.uk", "www.example.com.cn": "example.com.cn", "a.github.io": "github.io", "www.例子.中国": "xn--fsqu00a.xn--fiqs8s"} {
		got, err := RegisteredDomain(raw)
		if err != nil || got != expected {
			t.Errorf("%s = %s, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"co.uk", "foo.internal", "192.0.2.1"} {
		if _, err := RegisteredDomain(raw); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestRDAPDates(t *testing.T) {
	body := `{"objectClassName":"domain","ldhName":"EXAMPLE.COM","events":[{"eventAction":"registration","eventDate":"2001-02-03T12:00:00+08:00"},{"eventAction":"last changed","eventDate":"2026-01-01T00:00:00Z"},{"eventAction":"expiration","eventDate":"2028-02-03T00:00:00Z"},{"eventAction":"registrar expiration","eventDate":"2027-02-03T00:00:00Z"}],"entities":[{"roles":["registrar"],"vcardArray":["vcard",[["fn",{},"text","Different Registrar"]]]}]}`
	result, _, err := parseRDAP([]byte(body), "example.com", "https://registry.example/domain/example.com")
	if err != nil || result.RegisteredAt != "2001-02-03T04:00:00Z" || result.ExpiresAt != "2027-02-03T00:00:00Z" || result.ExpiryKind != "registrar" || result.Registrar != "Different Registrar" {
		t.Fatalf("%+v %v", result, err)
	}
	if _, _, err := parseRDAP([]byte(body), "other.com", "source"); err == nil {
		t.Fatal("accepted wrong domain")
	}
	result, _, _ = parseRDAP([]byte(`{"objectClassName":"domain","ldhName":"example.com","events":[{"eventAction":"last changed","eventDate":"2026-01-01T00:00:00Z"}]}`), "example.com", "source")
	if result.RegisteredAt != "" || result.ExpiresAt != "" {
		t.Fatal("update date used as registration")
	}
}

func TestWHOISDates(t *testing.T) {
	for _, tc := range []struct{ body, registered, expires, kind string }{
		{"Domain Name: example.cn\nSponsoring Registrar: Vendor CN\nRegistration Time: 2003-03-17 12:20:01\nExpiration Time: 2027-03-17 12:20:01", "2003-03-17T12:20:01Z", "2027-03-17T12:20:01Z", "whois"},
		{"Creation Date: 2001-01-01T00:00:00Z\nRegistry Expiry Date: 2028-01-01T00:00:00Z\nRegistrar Registration Expiration Date: 2027-01-01T00:00:00Z", "2001-01-01T00:00:00Z", "2027-01-01T00:00:00Z", "registrar"},
		{"created: 2005.01.02\npaid-till: 2027-01-02\nUpdated Date: 2026-01-02", "2005-01-02T00:00:00Z", "2027-01-02T00:00:00Z", "whois"},
		{"Updated Date: 2026-01-02", "", "", ""},
		{"Domain Name: WRONG.CN\nCreation Date: 2001-01-01\nExpiration Date: 2027-01-01", "", "", ""},
	} {
		result, _ := parseWHOIS(tc.body, "example.cn", "whois://registry.example")
		if result.RegisteredAt != tc.registered || result.ExpiresAt != tc.expires || result.ExpiryKind != tc.kind {
			t.Errorf("%+v", result)
		}
	}
	if host := whoisServerFromHTML([]byte(`<div>WHOIS Server</div><div>whois.cnnic.cn</div>`)); host != "whois.cnnic.cn" {
		t.Fatal(host)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func fakeClient(t *testing.T, routes map[string]string, whois map[string]string) (*Client, map[string]int) {
	t.Helper()
	calls := map[string]int{}
	client := NewClient()
	client.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		key := r.URL.String()
		calls[key]++
		body, ok := routes[key]
		if !ok {
			return nil, fmt.Errorf("unavailable")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
	})}
	client.whois = func(ctx context.Context, host, domain string) (string, error) {
		calls[host]++
		if body, ok := whois[host]; ok {
			return body, nil
		}
		return "", fmt.Errorf("unavailable")
	}
	return client, calls
}

func TestLookupReferralsCacheAndFallback(t *testing.T) {
	bootstrap := `{"services":[[["com"],["https://registry.example/"]]]}`
	registry := `{"objectClassName":"domain","ldhName":"example.com","events":[{"eventAction":"registration","eventDate":"2001-01-01T00:00:00Z"},{"eventAction":"expiration","eventDate":"2028-01-01T00:00:00Z"}],"links":[{"rel":"related","type":"application/rdap+json","href":"https://registrar.example/domain/example.com"}]}`
	registrar := `{"objectClassName":"domain","ldhName":"example.com","events":[{"eventAction":"registrar expiration","eventDate":"2027-01-01T00:00:00Z"}]}`
	client, calls := fakeClient(t, map[string]string{"https://data.iana.org/rdap/dns.json": bootstrap, "https://registry.example/domain/example.com": registry, "https://registrar.example/domain/example.com": registrar}, nil)
	result := client.Lookup(context.Background(), "www.example.com")
	if result.Status != "success" || result.ExpiresAt != "2027-01-01T00:00:00Z" || result.ExpiresSource != "https://registrar.example/domain/example.com" {
		t.Fatal(result)
	}
	client.Lookup(context.Background(), "another.example.com")
	client.RequestRefresh("example.com")
	client.Lookup(context.Background(), "example.com")
	if calls["https://registry.example/domain/example.com"] != 1 {
		t.Fatal("cache or one-minute cooldown failed")
	}
	entry := client.cache["example.com"]
	entry.result.QueriedAt = time.Now().Add(-2 * time.Minute)
	client.cache["example.com"] = entry
	client.RequestRefresh("example.com")
	client.Lookup(context.Background(), "example.com")
	if calls["https://registry.example/domain/example.com"] != 2 {
		t.Fatal("manual refresh did not fetch")
	}
	client, calls = fakeClient(t, map[string]string{"https://data.iana.org/rdap/dns.json": bootstrap, "https://www.iana.org/domains/root/db/cn.html": "<div>WHOIS Server</div><div>whois.cnnic.cn</div>"}, map[string]string{"whois.cnnic.cn": "Domain Name: example.cn\nRegistration Time: 2003-01-01 00:00:00\nExpiration Time: 2027-01-01 00:00:00"})
	result = client.Lookup(context.Background(), "www.example.cn")
	if result.Status != "success" || result.Source != "WHOIS" || calls["whois.cnnic.cn"] != 1 {
		t.Fatal(result)
	}
}

func TestLookupFailureAndNetworkBoundaries(t *testing.T) {
	client, calls := fakeClient(t, nil, nil)
	for i := 0; i < 2; i++ {
		if result := client.Lookup(context.Background(), "example.com"); result.Status != "failed" || result.RegisteredAt != "" || result.ExpiresAt != "" {
			t.Fatal(result)
		}
	}
	if calls["https://data.iana.org/rdap/dns.json"] != 1 {
		t.Fatal("failure not cached")
	}
	for _, address := range []string{"https://127.0.0.1/x", "https://10.0.0.1/x", "http://[::1]/x", "file:///etc/passwd", "https://user:pass@example.com/x", "https://example.com:8090/x"} {
		if validateURL(address) == nil {
			t.Errorf("accepted %s", address)
		}
	}
	for _, address := range []string{"127.0.0.1", "10.1.1.1", "169.254.169.254", "::1", "fc00::1", "0.0.0.0"} {
		if publicIP(net.ParseIP(address)) {
			t.Error(address)
		}
	}
}
