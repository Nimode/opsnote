package volcenginewaf

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type wafTransport func(*http.Request) (*http.Response, error)

func (f wafTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestWAFUpdateRoundTrip(t *testing.T) {
	client, err := createSDKClient("fixture", "fixture", "cn-beijing")
	if err != nil {
		t.Fatal(err)
	}
	d := &Deployer{config: &DeployerConfig{Region: "cn-beijing", Domain: "cdn.example.org"}, sdkClient: client, logger: slog.Default()}
	var update map[string]any
	client.Config.HTTPClient = &http.Client{Transport: wafTransport(func(req *http.Request) (*http.Response, error) {
		body := `{"ResponseMetadata":{},"Result":{}}`
		switch req.URL.Query().Get("Action") {
		case "ListDomain":
			body = `{"ResponseMetadata":{},"Result":{"Data":[{"Domain":"cdn.example.org","Protocols":"HTTPS","EnableHTTP2":false,"TrafficTagConfig":{"Custom":"keep"},"VolcCertificateID":"old"}]}}`
		case "UpdateDomain":
			if err := json.NewDecoder(req.Body).Decode(&update); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unexpected WAF request %s", req.URL.Path)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}
	if err := d.deployWithCNAME(t.Context(), "new"); err != nil {
		t.Fatal(err)
	}
	if update["VolcCertificateID"] != "new" || update["EnableHTTP2"] != false || !reflect.DeepEqual(update["TrafficTagConfig"], map[string]any{"Custom": "keep"}) {
		t.Fatalf("unexpected WAF update payload %v", update)
	}
	update = nil
	d.config.Domain = "other.example.org"
	if err := d.deployWithCNAME(t.Context(), "new"); err == nil || update != nil {
		t.Fatal("WAF update proceeded despite a different domain")
	}
}

func TestPreserveWAFSettings(t *testing.T) {
	original := map[string]any{
		"Domain": "cdn.example.org", "AccessMode": 20, "EnableHTTP2": false,
		"TrafficTagConfig": map[string]any{"Tags": []any{"blue"}},
		"TLSFieldsConfig":  map[string]any{"HeadersConfig": map[string]any{"CustomField": "logged"}},
		"ProtocolPorts":    map[string]any{"HTTPS": []int{9443}},
		"BackendGroups":    []any{map[string]any{"Name": "edge", "NewSetting": true}},
	}
	input := map[string]any{"Protocols": "HTTP,HTTPS", "VolcCertificateID": "old", "ReadOnlyId": 123}
	for k, v := range original {
		input[k] = v
	}
	got := copyUpdateDomainConfig(input)
	original["Protocols"] = []string{"HTTP", "HTTPS"}
	if !reflect.DeepEqual(original, got) {
		t.Fatalf("unexpected WAF update fields %v", got)
	}
}
