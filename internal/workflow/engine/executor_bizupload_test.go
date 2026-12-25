package engine

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/certimate-go/certimate/internal/domain"
)

type uploadMemoryCertRepo struct {
	certs map[string]*domain.Certificate
	seq   int
}

func (r *uploadMemoryCertRepo) GetById(_ context.Context, id string) (*domain.Certificate, error) {
	if c, ok := r.certs[id]; ok {
		return c, nil
	}
	return nil, domain.ErrRecordNotFound
}

func (r *uploadMemoryCertRepo) GetByWorkflowRunIdAndNodeId(_ context.Context, runId, nodeId string) (*domain.Certificate, error) {
	for _, c := range r.certs {
		if c.WorkflowRunId == runId && c.WorkflowNodeId == nodeId {
			return c, nil
		}
	}
	return nil, domain.ErrRecordNotFound
}

func (r *uploadMemoryCertRepo) Save(_ context.Context, cert *domain.Certificate) (*domain.Certificate, error) {
	r.seq++
	if cert.Id == "" {
		cert.Id = "cert-" + string(rune('0'+r.seq))
	}
	r.certs[cert.Id] = cert
	return cert, nil
}

type uploadMemoryOutputRepo struct {
	output *domain.WorkflowOutput
}

func (r *uploadMemoryOutputRepo) GetByWorkflowIdAndNodeId(context.Context, string, string) (*domain.WorkflowOutput, error) {
	if r.output == nil {
		return nil, domain.ErrRecordNotFound
	}
	return r.output, nil
}

func (r *uploadMemoryOutputRepo) Save(_ context.Context, output *domain.WorkflowOutput) (*domain.WorkflowOutput, error) {
	r.output = output
	return output, nil
}

func TestBizUploadRejectsMismatchedKeyAndPersistsSkippedOutputs(t *testing.T) {
	first := pipelineCertificate(t, 201, "upload.example.test")
	other := pipelineCertificate(t, 202, "wrongkey.example.test")

	dir := t.TempDir()
	crtPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "priv.key")
	if err := os.WriteFile(crtPath, []byte(first.FullChainCertificate), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte(first.PrivateKey), 0600); err != nil {
		t.Fatal(err)
	}

	certRepo := &uploadMemoryCertRepo{certs: map[string]*domain.Certificate{}}
	outputRepo := &uploadMemoryOutputRepo{}
	executor := newBizUploadNodeExecutor().(*bizUploadNodeExecutor)
	executor.certificateRepo = certRepo
	executor.wfoutputRepo = outputRepo

	makeCtx := func(runID string) *NodeExecutionContext {
		wfCtx := (&WorkflowContext{}).SetExecutingWorkflow("wf-1", runID, &Graph{}).SetContext(t.Context())
		node := &Node{
			Id:   "upload-node",
			Type: NodeTypeBizUpload,
			Data: domain.WorkflowNodeData{Config: domain.WorkflowNodeConfig{
				"source":      BizUploadSourceLocal,
				"certificate": crtPath,
				"privateKey":  keyPath,
			}},
		}
		return newNodeExecutionContext(wfCtx, node)
	}

	// 1. 首次上传应保存证书并生成持久化输出
	res1, err := executor.Execute(makeCtx("run-1"))
	if err != nil {
		t.Fatalf("first upload failed: %v", err)
	}
	if len(res1.Outputs) != 1 || !res1.Outputs[0].Persistent || res1.Outputs[0].CertificateSnapshot == nil {
		t.Fatalf("expected persistent snapshot output on first upload: %+v", res1.Outputs)
	}
	outputRepo.output = &domain.WorkflowOutput{
		WorkflowId: "wf-1",
		RunId:      "run-1",
		NodeId:     "upload-node",
		Succeeded:  true,
		Outputs: []*domain.WorkflowOutputEntry{{
			Name:  res1.Outputs[0].Name,
			Type:  res1.Outputs[0].Type,
			Value: res1.Outputs[0].ValueString(),
		}},
	}

	// 2. 第二次证书和私钥都未变：应跳过，但仍保留持久化输出产物（R11）
	res2, err := executor.Execute(makeCtx("run-2"))
	if err != nil {
		t.Fatalf("second upload failed: %v", err)
	}
	if len(res2.Outputs) != 1 || !res2.Outputs[0].Persistent || res2.Outputs[0].CertificateSnapshot == nil {
		t.Fatalf("expected persistent snapshot output when skipped (R11): %+v", res2.Outputs)
	}
	outputRepo.output = &domain.WorkflowOutput{
		WorkflowId: "wf-1",
		RunId:      "run-2",
		NodeId:     "upload-node",
		Succeeded:  true,
		Outputs: []*domain.WorkflowOutputEntry{{
			Name:  res2.Outputs[0].Name,
			Type:  res2.Outputs[0].Type,
			Value: res2.Outputs[0].ValueString(),
		}},
	}

	// 3. 第三次仅把私钥换成不匹配的另一张私钥，证书文件不变：必须报错，不能跳过（R07）
	if err := os.WriteFile(keyPath, []byte(other.PrivateKey), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := executor.Execute(makeCtx("run-3")); err == nil {
		t.Fatal("expected error when private key does not match unchanged certificate (R07)")
	}
}

func TestBizUploadRejectsUnrelatedIntermediateChain(t *testing.T) {
	first := pipelineCertificate(t, 203, "chain.example.test")
	unrelatedKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	unrelated := &x509.Certificate{
		SerialNumber:          big.NewInt(999),
		Subject:               pkix.Name{CommonName: "Unrelated Intermediate"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(1, 0, 0),
		BasicConstraintsValid: true,
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	unrelatedDER, err := x509.CreateCertificate(rand.Reader, unrelated, unrelated, &unrelatedKey.PublicKey, unrelatedKey)
	if err != nil {
		t.Fatal(err)
	}
	unrelatedPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: unrelatedDER}))

	dir := t.TempDir()
	crtPath := filepath.Join(dir, "bundle.pem")
	keyPath := filepath.Join(dir, "priv.key")
	if err := os.WriteFile(crtPath, []byte(first.FullChainCertificate+unrelatedPEM), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte(first.PrivateKey), 0600); err != nil {
		t.Fatal(err)
	}

	executor := newBizUploadNodeExecutor().(*bizUploadNodeExecutor)
	executor.certificateRepo = &uploadMemoryCertRepo{certs: map[string]*domain.Certificate{}}
	executor.wfoutputRepo = &uploadMemoryOutputRepo{}

	wfCtx := (&WorkflowContext{}).SetExecutingWorkflow("wf-2", "run-1", &Graph{}).SetContext(t.Context())
	node := &Node{
		Id:   "upload-node",
		Type: NodeTypeBizUpload,
		Data: domain.WorkflowNodeData{Config: domain.WorkflowNodeConfig{
			"source":      BizUploadSourceLocal,
			"certificate": crtPath,
			"privateKey":  keyPath,
		}},
	}
	if _, err := executor.Execute(newNodeExecutionContext(wfCtx, node)); err == nil {
		t.Fatal("expected error for unrelated intermediate certificate")
	}
}
