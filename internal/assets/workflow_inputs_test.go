package assets

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
)

func workflowCertificateFixture(t *testing.T, serial int64) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "*.example.com", Organization: []string{"Test CA"}}, DNSNames: []string{"*.example.com", "www.example.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
}

func assetCount(t *testing.T, pb core.App, collection string) int64 {
	t.Helper()
	n, err := pb.CountRecords(collection)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestWorkflowManualInputsRegisterAndReadLatest(t *testing.T) {
	pb := assetTestApp(t)
	ctx := context.Background()
	input := map[string]any{"host": "192.0.2.1", "port": 8443, "domain": "WWW.Example.com"}
	prepared, err := PrepareWorkflowInputs(ctx, pb, "bizMonitor", input)
	if err != nil {
		t.Fatal(err)
	}
	refs, _ := decodeAssetRefs(prepared)
	if refs.DomainID == "" || refs.ServerID == "" {
		t.Fatalf("missing references: %v", prepared)
	}
	domain, _ := pb.FindRecordById("domains", refs.DomainID)
	if domain.GetString("serverRef") != refs.ServerID || domain.GetString("domain") != "www.example.com" {
		t.Fatal("domain/server association missing")
	}
	if _, err := PrepareWorkflowInputs(ctx, pb, "bizMonitor", input); err != nil {
		t.Fatal(err)
	}
	if assetCount(t, pb, "domains") != 1 || assetCount(t, pb, "servers") != 1 {
		t.Fatal("manual inputs duplicated assets")
	}
	server, _ := pb.FindRecordById("servers", refs.ServerID)
	server.Set("host", "192.0.2.2")
	server.Set("sshPort", 2222)
	if err := pb.Save(server); err != nil {
		t.Fatal(err)
	}
	domain.Set("domain", "changed.example.com")
	if err := pb.Save(domain); err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveWorkflowInputs(ctx, pb, "bizMonitor", prepared)
	if err != nil {
		t.Fatal(err)
	}
	if resolved["host"] != "192.0.2.2" || resolved["domain"] != "changed.example.com" || resolved["port"] != float64(8443) {
		t.Fatalf("not resolved latest: %v", resolved)
	}
	if prepared["host"] != "192.0.2.1" || input["domain"] != "WWW.Example.com" {
		t.Fatal("resolver mutated saved configuration")
	}
	auth, err := ResolveSSHServer(pb, map[string]any{"serverRef": server.Id, "host": "old.example.com", "port": 22, "password": "secret"})
	if err != nil || auth["host"] != "192.0.2.2" || auth["port"] != 2222 || auth["password"] != "secret" {
		t.Fatalf("SSH resolution failed: %v %v", auth, err)
	}
	if err := pb.Delete(server); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveWorkflowInputs(ctx, pb, "bizMonitor", prepared); err == nil {
		t.Fatal("deleted server silently used stale host")
	}
}

func TestWorkflowDomainBindingsAndRollback(t *testing.T) {
	pb := assetTestApp(t)
	ctx := context.Background()
	config, err := PrepareWorkflowInputs(ctx, pb, "bizApply", map[string]any{"domains": "*.Example.com;example.com;*.example.com", "challengeType": "dns-01"})
	if err != nil {
		t.Fatal(err)
	}
	if assetCount(t, pb, "domains") != 1 || config["domains"] != "*.example.com;example.com" {
		t.Fatalf("wildcard registration/deduplication: %v", config)
	}
	refs, _ := decodeAssetRefs(config)
	record, _ := pb.FindRecordById("domains", refs.Domains[0].ID)
	record.Set("domain", "new.example.com")
	if err := pb.Save(record); err != nil {
		t.Fatal(err)
	}
	config["challengeType"] = "http-01"
	if _, err := ResolveWorkflowInputs(ctx, pb, "bizApply", config); err == nil {
		t.Fatal("HTTP-01 accepted wildcard")
	}
	config["challengeType"] = "dns-01"
	resolved, err := ResolveWorkflowInputs(ctx, pb, "bizApply", config)
	if err != nil || resolved["domains"] != "*.new.example.com;new.example.com" {
		t.Fatalf("latest domain: %v %v", resolved, err)
	}
	if _, err := PrepareWorkflowInputs(ctx, pb, "bizMonitor", map[string]any{"host": "192.0.2.44", "domain": "not a domain"}); err == nil {
		t.Fatal("invalid domain accepted")
	}
	if assetCount(t, pb, "servers") != 0 {
		t.Fatal("failed preparation left partial server")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := PrepareWorkflowInputs(canceled, pb, "bizApply", map[string]any{"domains": "canceled.example.com"}); err == nil {
		t.Fatal("canceled preparation accepted")
	}
	if assetCount(t, pb, "domains") != 1 {
		t.Fatal("canceled preparation persisted domain")
	}
	resolved, err = ResolveWorkflowInputs(ctx, pb, "bizDeploy", map[string]any{"_resolvedCertificateId": "forged", "_assetSnapshot": map[string]any{"certificateId": "forged"}})
	if err != nil || resolved["_resolvedCertificateId"] != nil || resolved["_assetSnapshot"] != nil {
		t.Fatal("trusted client supplied runtime fields")
	}
}

func TestWorkflowManualDomainsAlongsideNewRecord(t *testing.T) {
	pb := assetTestApp(t)
	added, err := ensureDomain(pb, "added.example.test", "")
	if err != nil {
		t.Fatal(err)
	}
	const domains = "*.typed.example.test;added.example.test"
	prepared, err := PrepareWorkflowInputs(context.Background(), pb, "bizApply", map[string]any{"domains": domains, "challengeType": "dns-01"})
	if err != nil {
		t.Fatal(err)
	}
	refs, err := decodeAssetRefs(prepared)
	if err != nil || len(refs.Domains) != 2 || !refs.Domains[0].Wildcard || refs.Domains[1].ID != added.Id ||
		prepared["domains"] != domains || assetCount(t, pb, "domains") != 2 {
		t.Fatalf("expected both domains and reuse of the registered domain: %v, %v", prepared, err)
	}
}

func TestWorkflowMonitoringFollowsDomainServer(t *testing.T) {
	pb := assetTestApp(t)
	ctx := context.Background()
	first, err := EnsureServer(pb, "First", "192.0.2.1", 22)
	if err != nil {
		t.Fatal(err)
	}
	second, err := EnsureServer(pb, "Second", "192.0.2.2", 2222)
	if err != nil {
		t.Fatal(err)
	}
	domain, err := ensureDomain(pb, "monitor.example.test", first.Id)
	if err != nil {
		t.Fatal(err)
	}
	for _, follow := range []bool{true, false} {
		domain.Set("serverRef", first.Id)
		if err := pb.Save(domain); err != nil {
			t.Fatal(err)
		}
		refs := WorkflowAssetRefs{DomainID: domain.Id, FollowDomainServer: follow}
		if !follow {
			refs.ServerID = first.Id
		}
		cfg, err := PrepareWorkflowInputs(ctx, pb, "bizMonitor", map[string]any{"_assetRefs": refs, "host": "192.0.2.1", "port": 8443})
		if err != nil {
			t.Fatal(err)
		}
		domain.Set("serverRef", second.Id)
		if err := pb.Save(domain); err != nil {
			t.Fatal(err)
		}
		expected := first.GetString("host")
		if follow {
			expected = second.GetString("host")
		}
		resolved, err := ResolveWorkflowInputs(ctx, pb, "bizMonitor", cfg)
		if err != nil || resolved["host"] != expected || resolved["port"] != float64(8443) {
			t.Fatalf("monitor target (follow=%v): %v, %v", follow, resolved, err)
		}
		domain.Set("serverRef", "")
		if err := pb.Save(domain); err != nil {
			t.Fatal(err)
		}
		if _, err := ResolveWorkflowInputs(ctx, pb, "bizMonitor", cfg); (err != nil) != follow {
			t.Fatalf("monitor after removing domain binding (follow=%v): %v", follow, err)
		}
	}
}

func TestWorkflowCertificateImportUpdatesChain(t *testing.T) {
	pb := assetTestApp(t)
	now := time.Now()
	issuerKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	issuer := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test issuer"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(1, 0, 0),
		BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCertSign,
	}
	issuerDER, err := x509.CreateCertificate(rand.Reader, issuer, issuer, &issuerKey.PublicKey, issuerKey)
	if err != nil {
		t.Fatal(err)
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2), DNSNames: []string{"chain.example.test"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(0, 1, 0),
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, issuer, &leafKey.PublicKey, issuerKey)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(leafKey)
	if err != nil {
		t.Fatal(err)
	}
	leafPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}))
	issuerPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: issuerDER}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	original, err := ImportCertificate(pb, leafPEM, keyPEM, "")
	if err != nil {
		t.Fatal(err)
	}
	bundle := leafPEM + issuerPEM
	updated, err := ImportCertificate(pb, bundle, keyPEM, "")
	if err != nil || updated.Id != original.Id || updated.GetString("certificate") != bundle || updated.GetString("issuerCertificate") != issuerPEM {
		t.Fatalf("chain update did not reuse the original record: %v", err)
	}
	repeated, err := ImportCertificate(pb, leafPEM, keyPEM, "")
	if err != nil || repeated.Id != original.Id || repeated.GetString("certificate") != bundle || assetCount(t, pb, "certificate") != 1 {
		t.Fatalf("leaf-only repeat lost the saved chain: %v", err)
	}
	repeated.Set("workflowNodeId", "upload-node")
	repeated.Set("issuerCertificate", "")
	repeated.Set("certificate", leafPEM)
	if err := pb.Save(repeated); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportCertificate(pb, bundle, keyPEM, ""); err == nil {
		t.Fatal("import overwrote a workflow-generated record")
	}
}

func TestWorkflowCertificateReferenceFollowsRenewal(t *testing.T) {
	pb := assetTestApp(t)
	collection, _ := pb.FindCollectionByNameOrId("workflow")
	workflow := core.NewRecord(collection)
	workflow.Set("name", "renewal source")
	if err := pb.Save(workflow); err != nil {
		t.Fatal(err)
	}
	var firstID, latestID string
	for i := int64(1); i <= 3; i++ {
		cert, key := workflowCertificateFixture(t, i)
		record, err := ImportCertificate(pb, cert, key, "")
		if err != nil {
			t.Fatal(err)
		}
		record.Set("workflowRef", workflow.Id)
		record.Set("workflowNodeId", "apply-node")
		record.Set("created", time.Date(2026, 1, int(i), 0, 0, 0, 0, time.UTC))
		if i == 1 {
			firstID = record.Id
		}
		if i == 2 {
			latestID = record.Id
		}
		if i == 3 {
			record.Set("workflowNodeId", "other-node")
		}
		if err := pb.Save(record); err != nil {
			t.Fatal(err)
		}
	}
	latest, err := CertificateReference(pb, firstID)
	if err != nil || latest.Id != latestID {
		t.Fatalf("did not follow source-node renewal: %v %v", latest, err)
	}

	original, err := pb.FindRecordById("certificate", firstID)
	if err != nil {
		t.Fatal(err)
	}
	original.Set("deleted", time.Now())
	if err := pb.Save(original); err != nil {
		t.Fatal(err)
	}
	if latest, err := CertificateReference(pb, firstID); err != nil || latest.Id != latestID {
		t.Fatalf("renewal should resolve after soft deletion: %v", err)
	}
	if err := pb.Delete(original); err != nil {
		t.Fatal(err)
	}
	config := map[string]any{"source": "record", "_assetRefs": map[string]any{"certificateId": firstID}}
	for _, nodeType := range []string{"bizUpload", "bizDeploy"} {
		resolved, err := ResolveWorkflowInputs(context.Background(), pb, nodeType, config)
		if err != nil || resolved["_resolvedCertificateId"] != latestID {
			t.Fatalf("%s did not follow renewal after old certificate was removed: %v", nodeType, err)
		}
	}
}

func TestWorkflowCertificateImportReplaceAndLatest(t *testing.T) {
	pb := assetTestApp(t)
	ctx := context.Background()
	cert, key := workflowCertificateFixture(t, 1)
	config, err := PrepareWorkflowInputs(ctx, pb, "bizUpload", map[string]any{"source": "form", "certificate": cert, "privateKey": key})
	if err != nil {
		t.Fatal(err)
	}
	refs, _ := decodeAssetRefs(config)
	if refs.CertificateID == "" || config["source"] != "record" || config["certificate"] != "" || config["privateKey"] != "" {
		t.Fatal("certificate not replaced with reference")
	}
	body, _ := json.Marshal(config)
	if strings.Contains(string(body), "BEGIN ") || config["_resolvedCertificateId"] != nil || config["_assetSnapshot"] != nil {
		t.Fatal("workflow config contains key material or runtime fields")
	}
	record, err := ImportCertificate(pb, cert, key, "")
	if err != nil || record.Id != refs.CertificateID || assetCount(t, pb, "certificate") != 1 || assetCount(t, pb, "domains") != 2 {
		t.Fatalf("certificate deduplication: %v", err)
	}
	cert2, key2 := workflowCertificateFixture(t, 2)
	if _, err := ImportCertificate(pb, cert, key2, ""); err == nil {
		t.Fatal("mismatched key accepted")
	}
	replaced, err := ImportCertificate(pb, cert2, key2, record.Id)
	if err != nil || replaced.Id != record.Id || assetCount(t, pb, "certificate") != 1 {
		t.Fatalf("replacement changed id: %v", err)
	}
	resolved, err := ResolveWorkflowInputs(ctx, pb, "bizDeploy", config)
	if err != nil || resolved["_resolvedCertificateId"] != record.Id {
		t.Fatalf("certificate reference: %v %v", resolved, err)
	}
	current, _ := CertificateReference(pb, record.Id)
	if current.GetString("certificate") != cert2 {
		t.Fatal("replacement not read at runtime")
	}
	replaced.Set("isRevoked", true)
	if err := pb.Save(replaced); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveWorkflowInputs(ctx, pb, "bizDeploy", config); err == nil {
		t.Fatal("revoked certificate accepted")
	}
	replaced.Set("deleted", time.Now())
	if err := pb.Save(replaced); err != nil {
		t.Fatal(err)
	}
	if _, err := CertificateReference(pb, record.Id); err == nil {
		t.Fatal("deleted certificate accepted")
	}
	if err := pb.Delete(replaced); err != nil {
		t.Fatal(err)
	}
	if _, err := CertificateReference(pb, record.Id); err == nil {
		t.Fatal("deleted manually imported certificate accepted")
	}
}

func TestSSHAssetSnapshotSurvivesJSONRoundTrip(t *testing.T) {
	pb := assetTestApp(t)
	server, err := EnsureServer(pb, "test", "192.0.2.1", 2222)
	if err != nil {
		t.Fatal(err)
	}
	collection, _ := pb.FindCollectionByNameOrId("access")
	access := core.NewRecord(collection)
	access.Set("name", "SSH test")
	access.Set("provider", "ssh")
	access.Set("config", map[string]any{"serverRef": server.Id, "password": "secret"})
	if err := pb.Save(access); err != nil {
		t.Fatal(err)
	}
	config := map[string]any{"providerAccessId": access.Id}
	resolved, err := ResolveWorkflowInputs(context.Background(), pb, "bizDeploy", config)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(resolved)
	if strings.Contains(string(body), "secret") {
		t.Fatal("password exposed in runtime snapshot")
	}
	var persisted map[string]any
	if err := json.Unmarshal(body, &persisted); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(resolved["_assetSnapshot"], persisted["_assetSnapshot"]) {
		t.Fatal("snapshot changed type after persistence")
	}
	server.Set("host", "192.0.2.2")
	if err := pb.Save(server); err != nil {
		t.Fatal(err)
	}
	latest, err := ResolveWorkflowInputs(context.Background(), pb, "bizDeploy", config)
	if err != nil || reflect.DeepEqual(latest["_assetSnapshot"], resolved["_assetSnapshot"]) {
		t.Fatal("server change not reflected in skip snapshot")
	}
}
