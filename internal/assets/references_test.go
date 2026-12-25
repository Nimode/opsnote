package assets

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"path/filepath"
	"testing"
	"time"

	secretstore "github.com/certimate-go/certimate/internal/security"
	"github.com/pocketbase/pocketbase/core"
)

func TestImportCertificateRejectsInvalidIntermediateChain(t *testing.T) {
	pb := assetTestApp(t)
	leafPEM, keyPEM := workflowCertificateFixture(t, 10)

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{
		SerialNumber:          big.NewInt(11),
		Subject:               pkix.Name{CommonName: "Wrong Intermediate"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(1, 0, 0),
		BasicConstraintsValid: true,
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	wrongIntermediatePEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}))

	if _, err := ImportCertificate(pb, leafPEM+wrongIntermediatePEM, keyPEM, ""); err == nil {
		t.Fatal("accepted leaf certificate with unrelated intermediate certificate")
	}
}

func TestReferencedAssetsCannotBeDeleted(t *testing.T) {
	pb := assetTestApp(t)
	t.Setenv("OPSNOTE_MASTER_KEY_FILE", filepath.Join(t.TempDir(), "master.key"))
	secretstore.Bind(pb)
	registerAssetReferenceGuards(pb)

	certPEM, keyPEM := workflowCertificateFixture(t, 30)
	cert, err := ImportCertificate(pb, certPEM, keyPEM, "")
	if err != nil {
		t.Fatal(err)
	}
	domainRec, err := ensureDomain(pb, "ref.example.test", "")
	if err != nil {
		t.Fatal(err)
	}
	serverRec, err := EnsureServer(pb, "Ref Server", "192.0.2.50", 22)
	if err != nil {
		t.Fatal(err)
	}

	// SSH 授权引用服务器时禁止删除服务器
	ac, _ := pb.FindCollectionByNameOrId("access")
	sshAccess := core.NewRecord(ac)
	sshAccess.Set("name", "SSH Ref")
	sshAccess.Set("provider", "ssh")
	sshAccess.Set("config", map[string]any{"serverRef": serverRec.Id})
	if err := pb.Save(sshAccess); err != nil {
		t.Fatal(err)
	}
	if err := pb.Delete(serverRec); err == nil {
		t.Fatal("deleted server referenced by SSH access")
	}

	// 工作流草稿/已发布版本引用证书、域名、服务器时均禁止删除
	wc, _ := pb.FindCollectionByNameOrId("workflow")
	wf := core.NewRecord(wc)
	wf.Set("name", "Asset Ref Workflow")
	wf.Set("trigger", "manual")
	wf.Set("graphContent", map[string]any{
		"nodes": []any{
			map[string]any{"data": map[string]any{"config": map[string]any{
				"_assetRefs": map[string]any{
					"certificateId": cert.Id,
					"domains":       []any{map[string]any{"id": domainRec.Id}},
					"serverId":      serverRec.Id,
				},
			}}},
		},
	})
	if err := pb.Save(wf); err != nil {
		t.Fatal(err)
	}

	cert.Set("deleted", time.Now())
	if err := pb.Save(cert); err == nil {
		t.Fatal("soft deleted certificate referenced by workflow")
	}
	cert, _ = pb.FindRecordById("certificate", cert.Id)
	if err := pb.Delete(cert); err == nil {
		t.Fatal("hard deleted certificate referenced by workflow")
	}
	if err := pb.Delete(domainRec); err == nil {
		t.Fatal("deleted domain referenced by workflow")
	}

	// 解除引用后可正常删除
	wf.Set("graphContent", nil)
	if err := pb.Save(wf); err != nil {
		t.Fatal(err)
	}
	sshAccess.Set("deleted", time.Now())
	if err := pb.Save(sshAccess); err != nil {
		t.Fatal(err)
	}
	cert.Set("deleted", time.Now())
	if err := pb.Save(cert); err != nil {
		t.Fatalf("failed to soft delete unreferenced certificate: %v", err)
	}
	if err := pb.Delete(domainRec); err != nil {
		t.Fatalf("failed to delete unreferenced domain: %v", err)
	}
	if err := pb.Delete(serverRec); err != nil {
		t.Fatalf("failed to delete unreferenced server: %v", err)
	}
}
