package certifiers

import (
	"strings"
	"testing"

	"github.com/certimate-go/certimate/internal/domain"
)

func TestUnknownProviderDoesNotInterruptLookup(t *testing.T) {
	_, dnsErr := ACMEDns01Registries.Get("not-registered")
	_, httpErr := ACMEHttp01Registries.Get("not-registered")
	for _, err := range []error{dnsErr, httpErr} {
		if err == nil || !strings.Contains(err.Error(), "not-registered") {
			t.Fatalf("missing provider error: %v", err)
		}
	}
	if _, err := ACMEDns01Registries.Get(domain.ACMEDns01ProviderTypeCloudflare); err != nil {
		t.Fatal(err)
	}
	if _, err := ACMEHttp01Registries.Get(domain.ACMEHttp01ProviderTypeSSH); err != nil {
		t.Fatal(err)
	}
}
