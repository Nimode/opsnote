package tencentcloudvod

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"slices"
	"testing"
)

func TestMatchingDomains(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"*.example.org", "cdn.example.net"}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	cert := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	got, err := matchingDomains(cert, []string{"example.org", "a.example.org", "x.a.example.org", "other.test", "cdn.example.net"})
	if err != nil || !slices.Equal(got, []string{"a.example.org", "cdn.example.net"}) {
		t.Fatalf("matched %v, err %v", got, err)
	}
	if _, err := matchingDomains(cert, []string{"other.test"}); err == nil {
		t.Fatal("expected no matching domains")
	}
	if _, err := matchingDomains("invalid", []string{"a.example.org"}); err == nil {
		t.Fatal("invalid certificate accepted")
	}
}
