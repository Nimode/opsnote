package cert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

func testCertPair(t *testing.T, serial int64, cn string, isCA bool, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey, string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(serial),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(1, 0, 0),
		BasicConstraintsValid: true,
		IsCA:                  isCA,
	}
	if isCA {
		tmpl.KeyUsage = x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature
	} else {
		tmpl.DNSNames = []string{cn}
		tmpl.KeyUsage = x509.KeyUsageDigitalSignature
	}
	signerCert := tmpl
	signerKey := key
	if parent != nil {
		signerCert = parent
		signerKey = parentKey
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, signerCert, &key.PublicKey, signerKey)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	return parsed, key, certPEM, keyPEM
}

func TestValidateCertificateKeyPairFromPEM(t *testing.T) {
	rootCert, rootKey, rootPEM, _ := testCertPair(t, 1, "Test Root CA", true, nil, nil)
	interCert, interKey, interPEM, _ := testCertPair(t, 2, "Test Intermediate CA", true, rootCert, rootKey)
	_, _, leafPEM, leafKeyPEM := testCertPair(t, 3, "app.example.test", false, interCert, interKey)
	_, _, otherPEM, otherKeyPEM := testCertPair(t, 4, "other.example.test", true, nil, nil)

	if _, _, err := ValidateCertificateKeyPairFromPEM(leafPEM, leafKeyPEM); err != nil {
		t.Fatalf("leaf only failed: %v", err)
	}
	if _, _, err := ValidateCertificateKeyPairFromPEM(leafPEM+interPEM, leafKeyPEM); err != nil {
		t.Fatalf("leaf + intermediate failed: %v", err)
	}
	if _, _, err := ValidateCertificateKeyPairFromPEM(leafPEM+interPEM+rootPEM, leafKeyPEM); err != nil {
		t.Fatalf("leaf + intermediate + root failed: %v", err)
	}
	if _, _, err := ValidateCertificateKeyPairFromPEM(leafPEM+otherPEM, leafKeyPEM); err == nil {
		t.Fatal("accepted unrelated intermediate certificate")
	}
	if _, _, err := ValidateCertificateKeyPairFromPEM(leafPEM+interPEM+interPEM, leafKeyPEM); err == nil {
		t.Fatal("accepted duplicate intermediate certificate")
	}
	if _, _, err := ValidateCertificateKeyPairFromPEM(leafPEM+interPEM, otherKeyPEM); err == nil {
		t.Fatal("accepted mismatched private key")
	}
}
