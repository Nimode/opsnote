package bunny

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/go-acme/lego/v5/challenge/dns01"
	"github.com/nrdcg/bunny-go"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestCleanupRestrictedZone(t *testing.T) {
	t.Setenv("LEGO_DISABLE_CNAME_SUPPORT", "true")
	info := dns01.GetChallengeInfo(t.Context(), "example.org", "fixture")
	var removed []string
	client := bunny.NewClient("test", bunny.WithHTTPClient(&http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		status, body := 200, "{}"
		switch {
		case req.Method == "DELETE":
			removed = append(removed, req.URL.Path)
		case req.URL.Path == "/dnszone/resolve":
			switch req.URL.Query().Get("domain") {
			case "_acme-challenge.example.org":
				status = 403
			case "example.org":
				body = `{"Id":42}`
			default:
				t.Fatalf("unexpected lookup %s", req.URL)
			}
		case req.URL.Path == "/dnszone/42":
			body = fmt.Sprintf(`{"Records":[{"Id":1,"Type":3,"Name":"_acme-challenge","Value":"other"},{"Id":2,"Type":3,"Name":"other","Value":"%s"},{"Id":3,"Type":3,"Name":"_acme-challenge","Value":"%s"}]}`, info.Value, info.Value)
		default:
			t.Fatalf("unexpected request %v", req.URL)
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}))
	c := &challenger{zones: client.DNSZone}
	if err := c.CleanUp(t.Context(), "example.org", "", "fixture"); err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != "/dnszone/42/records/3" {
		t.Fatalf("unexpected deletions %v", removed)
	}
}

func TestBunnyConfig(t *testing.T) {
	if _, err := NewChallenger(&ChallengerConfig{ApiKey: "fixture", DnsTTL: 59}); err == nil {
		t.Error("accepted TTL below minimum")
	}
	if _, err := NewChallenger(&ChallengerConfig{ApiKey: "fixture"}); err != nil {
		t.Fatal(err)
	}
}
