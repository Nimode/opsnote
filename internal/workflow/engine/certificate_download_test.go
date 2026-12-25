package engine

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCertificateDownloadVerifiesTLSAndLimits(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/large":
			_, _ = w.Write([]byte(strings.Repeat("x", 2*1024*1024+1)))
		case "/redirect":
			http.Redirect(w, r, "http://127.0.0.1/secret", http.StatusFound)
		default:
			_, _ = w.Write([]byte("fixture-certificate"))
		}
	}))
	defer server.Close()
	t.Setenv("OPSNOTE_CERTIFICATE_DOWNLOAD_HOSTS", "127.0.0.1")
	t.Setenv("OPSNOTE_CERTIFICATE_CA_FILE", "")
	if _, err := downloadCertificatePart(context.Background(), "http://example.com/key"); err == nil {
		t.Fatal("HTTP private key download allowed")
	}
	if _, err := downloadCertificatePart(context.Background(), server.URL); err == nil {
		t.Fatal("untrusted TLS certificate accepted")
	}
	ca := filepath.Join(t.TempDir(), "root.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPSNOTE_CERTIFICATE_CA_FILE", ca)
	body, err := downloadCertificatePart(context.Background(), server.URL)
	if err != nil || body != "fixture-certificate" {
		t.Fatalf("trusted CA download failed: %v", err)
	}
	for _, p := range []string{"/large", "/redirect"} {
		if _, err := downloadCertificatePart(context.Background(), server.URL+p); err == nil {
			t.Fatalf("unsafe response allowed: %s", p)
		}
	}
	t.Setenv("OPSNOTE_CERTIFICATE_DOWNLOAD_HOSTS", "")
	if _, err := downloadCertificatePart(context.Background(), server.URL); err == nil {
		t.Fatal("unapproved private address allowed")
	}
}
