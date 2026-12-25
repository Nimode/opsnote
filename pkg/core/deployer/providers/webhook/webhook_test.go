package webhook

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWebhookDeployRequires2xxStatus(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "webhook.example.test"},
		DNSNames:     []string{"webhook.example.test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))

	status := http.StatusFound
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
	}))
	defer srv.Close()

	d, err := NewDeployer(&DeployerConfig{WebhookUrl: srv.URL, Method: http.MethodPost})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := d.Deploy(t.Context(), certPEM, keyPEM); err == nil {
		t.Fatal("expected 302 without Location to fail webhook deployment")
	}

	status = http.StatusOK
	if _, err := d.Deploy(t.Context(), certPEM, keyPEM); err != nil {
		t.Fatalf("expected 200 to succeed: %v", err)
	}

	status = http.StatusNoContent
	if _, err := d.Deploy(t.Context(), certPEM, keyPEM); err != nil {
		t.Fatalf("expected 204 to succeed: %v", err)
	}
}
