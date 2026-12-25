package accesscheck

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCloudflareVerification(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		good       bool
	}{
		{"active", `{"success":true,"result":{"status":"active"}}`, 200, true},
		{"expired", `{"success":true,"result":{"status":"expired"}}`, 200, false},
		{"denied", `{"success":false}`, 403, false},
		{"malformed", `{`, 200, false},
		{"redirect", ``, 302, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			c := &Checker{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != "GET" || r.URL.Host != "api.cloudflare.com" || r.URL.Path != "/client/v4/user/tokens/verify" {
					t.Fatalf("unexpected request: %s %s", r.Method, r.URL)
				}
				if r.Header.Get("Authorization") != "Bearer fixture-token" {
					t.Fatal("token missing")
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": []string{"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			_, err := c.Check(context.Background(), "cloudflare", map[string]any{"apiToken": "fixture-token"})
			if (err == nil) != tc.good || calls != 1 {
				t.Fatalf("good=%v calls=%d error=%v", tc.good, calls, err)
			}
		})
	}
}

func TestTencentReadOnlyRequest(t *testing.T) {
	c := &Checker{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "dnspod.tencentcloudapi.com" || r.Header.Get("X-TC-Action") != "DescribeDomainList" {
			t.Fatalf("unexpected API: %s %s", r.URL, r.Header.Get("X-TC-Action"))
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"Response":{"DomainList":[],"RequestId":"fixture"}}`))}, nil
	})}
	if _, err := c.Check(context.Background(), "tencentcloud", map[string]any{"secretId": "fixture-id", "secretKey": "fixture-secret"}); err != nil {
		t.Fatal(err)
	}
}

func TestRequiredConfiguration(t *testing.T) {
	for _, provider := range []string{"ssh", "cloudflare", "aliyun", "tencentcloud", "unsupported"} {
		if _, err := New().Check(context.Background(), provider, nil); err == nil {
			t.Fatalf("%s accepted empty configuration", provider)
		}
	}
}
