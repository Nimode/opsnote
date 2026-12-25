package engine

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/certimate-go/certimate/internal/app"
	"github.com/certimate-go/certimate/internal/assets"
	"github.com/certimate-go/certimate/internal/certacme"
	"github.com/certimate-go/certimate/internal/domain"
	"github.com/certimate-go/certimate/internal/repository"
	secretstore "github.com/certimate-go/certimate/internal/security"
	_ "github.com/certimate-go/certimate/migrations"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
)

// CA 边界用本机生成的测试证书替代，数据库、资产解析、执行器、部署和通知走实际实现。
func TestCertificateApplicationRenewalPipeline(t *testing.T) {
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer pb.ResetBootstrapState()
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	launcher := app.GetApp().(*pocketbase.PocketBase)
	previous := launcher.App
	launcher.App = pb
	defer func() { launcher.App = previous }()
	t.Setenv("OPSNOTE_MASTER_KEY_FILE", filepath.Join(t.TempDir(), "master.key"))
	secretstore.Bind(pb)
	save := func(table string, fields map[string]any) *core.Record {
		t.Helper()
		c, err := pb.FindCollectionByNameOrId(table)
		if err != nil {
			t.Fatal(err)
		}
		r := core.NewRecord(c)
		for k, v := range fields {
			r.Set(k, v)
		}
		if err := pb.Save(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	var messages []string
	var messagesMu sync.Mutex
	notifications := func() []string {
		messagesMu.Lock()
		defer messagesMu.Unlock()
		return append([]string(nil), messages...)
	}
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Message string `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		messagesMu.Lock()
		messages = append(messages, body.Message)
		messagesMu.Unlock()
		w.Write([]byte(`{}`))
	}))
	defer webhook.Close()
	channel := save("access", map[string]any{"name": "Pipeline webhook", "provider": "webhook", "reserve": "notif", "config": map[string]any{"url": webhook.URL}})
	domainRecord := save("domains", map[string]any{"domain": "pipeline.example.test", "autoLookup": false})
	dir := t.TempDir()
	crtPath, keyPath := filepath.Join(dir, "certificate.pem"), filepath.Join(dir, "private.key")
	node := func(id string, typ NodeType, config domain.WorkflowNodeConfig) *Node {
		return &Node{Id: id, Type: typ, Data: domain.WorkflowNodeData{Name: id, Config: config}}
	}
	apply := node("apply", NodeTypeBizApply, domain.WorkflowNodeConfig{"domains": "pipeline.example.test", "contactEmail": "fixture@example.test", "challengeType": "dns-01", "provider": "cloudflare", "keySource": "auto", "keyAlgorithm": "EC256", "skipBeforeExpiryDays": 30, "_assetRefs": map[string]any{"domains": []any{map[string]any{"id": domainRecord.Id}}}})
	deploy := node("deploy", NodeTypeBizDeploy, domain.WorkflowNodeConfig{"provider": "local", "certificateOutputNodeId": "apply", "skipOnLastSucceeded": true, "providerConfig": map[string]any{"fileFormat": "PEM", "filePathForCrt": crtPath, "filePathForKey": keyPath}})
	notice := node("notice", NodeTypeBizNotify, domain.WorkflowNodeConfig{"provider": "webhook", "providerAccessId": channel.Id, "skipOnAllPrevSkipped": true, "subject": "Pipeline", "message": "{{$apply.certificate.commonName}}|{{$apply.certificate.daysLeft}}"})
	graph := &Graph{Nodes: []*Node{node("start", NodeTypeStart, domain.WorkflowNodeConfig{"trigger": "manual"}), apply, deploy, notice, node("end", NodeTypeEnd, nil)}}
	prepared, err := assets.PrepareWorkflowInputs(context.Background(), pb, "bizApply", map[string]any(apply.Data.Config))
	if err != nil {
		t.Fatal(err)
	}
	apply.Data.Config = domain.WorkflowNodeConfig(prepared)
	workflow := save("workflow", map[string]any{"name": "Manual certificate pipeline", "trigger": "manual", "enabled": false, "hasContent": true, "graphContent": graph})
	calls := 0
	failCA := false
	failOutput := false
	pb.OnRecordCreate("workflow_output").BindFunc(func(e *core.RecordEvent) error {
		if failOutput && e.Record.GetString("nodeId") == "apply" {
			return errors.New("fixture output write failed")
		}
		return e.Next()
	})
	var lastCertificate *domain.Certificate
	run := func(t *testing.T, wantFailure bool) {
		t.Helper()
		r := save("workflow_run", map[string]any{"workflowRef": workflow.Id, "trigger": "manual", "status": "processing", "startedAt": time.Now(), "graph": graph})
		engine := NewWorkflowEngine().(*workflowEngine)
		finish := func(status string, runErr error) error {
			r.Set("status", status)
			r.Set("endedAt", time.Now())
			if runErr != nil {
				r.Set("error", runErr.Error())
			}
			return pb.Save(r)
		}
		engine.OnEnd(func(context.Context) error { return finish("succeeded", nil) })
		engine.OnError(func(_ context.Context, err error) error { return finish("failed", err) })
		applyEnded := false
		engine.OnNodeEnd(func(_ context.Context, n *Node, _ *NodeExecutionResult) error {
			if n.Id == "apply" {
				applyEnded = true
			}
			return nil
		})
		executor := engine.executors[NodeTypeBizApply].(*bizApplyNodeExecutor)
		executor.obtainCertificate = func(ctx *NodeExecutionContext, cfg *domain.WorkflowNodeConfigForBizApply, last *domain.Certificate) (*certacme.ObtainCertificateResponse, error) {
			calls++
			lastCertificate = last
			if failCA {
				return nil, errors.New("fixture CA unavailable")
			}
			if len(cfg.Domains) != 1 || cfg.Domains[0] != domainRecord.GetString("domain") {
				t.Fatal("latest domain reference not resolved")
			}
			return pipelineCertificate(t, int64(calls), cfg.Domains[0]), nil
		}
		err := engine.Invoke(context.Background(), WorkflowExecution{WorkflowId: workflow.Id, RunId: r.Id, Graph: graph})
		if (err != nil) != wantFailure {
			t.Fatalf("want failure=%v got %v", wantFailure, err)
		}
		stored, readErr := pb.FindRecordById("workflow_run", r.Id)
		if readErr != nil {
			t.Fatal(readErr)
		}
		wanted := "succeeded"
		if wantFailure {
			wanted = "failed"
		}
		if stored.GetString("status") != wanted || stored.GetDateTime("endedAt").IsZero() {
			t.Fatal("run result not persisted")
		}
		if failOutput && applyEnded {
			t.Fatal("node reported completion before its output was persisted")
		}
	}
	certs := repository.NewCertificateRepository()
	outputs := repository.NewWorkflowOutputRepository()
	count := func() int {
		t.Helper()
		records, err := pb.FindAllRecords("certificate")
		if err != nil {
			t.Fatal(err)
		}
		return len(records)
	}
	var firstID string
	t.Run("initial application saves deploys and notifies", func(t *testing.T) {
		run(t, false)
		if calls != 1 || count() != 1 || len(notifications()) != 1 {
			t.Fatalf("calls=%d certificates=%d notifications=%d", calls, count(), len(notifications()))
		}
		out, err := outputs.GetByWorkflowIdAndNodeId(context.Background(), workflow.Id, "apply")
		if err != nil {
			t.Fatal(err)
		}
		cert, err := certs.GetByWorkflowRunIdAndNodeId(context.Background(), out.RunId, "apply")
		if err != nil {
			t.Fatal(err)
		}
		firstID = cert.Id
		if cert.Source != domain.CertificateSourceTypeRequest || cert.WorkflowId != workflow.Id {
			t.Fatal("issued certificate not associated with workflow")
		}
		raw, _ := pb.FindRecordById("certificate", cert.Id)
		if !strings.HasPrefix(raw.GetString("privateKey"), secretstore.Prefix) {
			t.Fatal("private key not encrypted")
		}
		disk, err := os.ReadFile(crtPath)
		if err != nil || string(disk) != cert.Certificate {
			t.Fatal("deployment did not use issued certificate", err)
		}
		key, err := os.ReadFile(keyPath)
		if err != nil || string(key) != cert.PrivateKey {
			t.Fatal("deployment key mismatch", err)
		}
		if !strings.Contains(notifications()[0], "pipeline.example.test|") {
			t.Fatal("notification variable not populated")
		}
		matched, err := assets.DomainCertificates(pb, []*core.Record{domainRecord}, time.Now())
		if err != nil || matched[domainRecord.Id] == nil || matched[domainRecord.Id].ID != cert.Id {
			t.Fatal("domain SSL association missing", err)
		}
	})
	t.Run("healthy certificate skips repeated issuance deployment notification", func(t *testing.T) {
		before, err := os.Stat(crtPath)
		if err != nil {
			t.Fatal(err)
		}
		run(t, false)
		after, _ := os.Stat(crtPath)
		if calls != 1 || count() != 1 || len(notifications()) != 1 || !after.ModTime().Equal(before.ModTime()) {
			t.Fatal("healthy pipeline repeated an external action")
		}
	})
	t.Run("renewal window generates latest certificate and redeploys", func(t *testing.T) {
		old, _ := pb.FindRecordById("certificate", firstID)
		old.Set("validityNotAfter", time.Now().Add(10*24*time.Hour))
		if err := pb.Save(old); err != nil {
			t.Fatal(err)
		}
		run(t, false)
		if calls != 2 || count() != 2 || len(notifications()) != 2 || lastCertificate == nil || lastCertificate.Id != firstID {
			t.Fatal("renewal did not reuse previous certificate history")
		}
		latest, err := assets.CertificateReference(pb, firstID)
		if err != nil || latest.Id == firstID {
			t.Fatal("original certificate reference did not follow renewal", err)
		}
		disk, _ := os.ReadFile(crtPath)
		if string(disk) != latest.GetString("certificate") {
			t.Fatal("renewed certificate not deployed")
		}
		matched, err := assets.DomainCertificates(pb, []*core.Record{domainRecord}, time.Now())
		if err != nil || matched[domainRecord.Id] == nil || matched[domainRecord.Id].ID != latest.Id {
			t.Fatal("domain SSL did not follow renewed record", err)
		}
	})
	t.Run("renewed certificate skips the following check", func(t *testing.T) {
		before, _ := os.Stat(crtPath)
		run(t, false)
		after, _ := os.Stat(crtPath)
		if calls != 2 || count() != 2 || len(notifications()) != 2 || !before.ModTime().Equal(after.ModTime()) {
			t.Fatal("renewed certificate was immediately reissued")
		}
	})
	t.Run("failure prevents downstream and preserves existing certificate", func(t *testing.T) {
		domainRecord.Set("domain", "changed.example.test")
		if err := pb.Save(domainRecord); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(crtPath)
		failCA = true
		run(t, true)
		after, _ := os.ReadFile(crtPath)
		if count() != 2 || len(notifications()) != 2 || string(before) != string(after) {
			t.Fatal("CA failure changed downstream state")
		}
		failCA = false
	})
	t.Run("output history persistence failure stops downstream", func(t *testing.T) {
		before, _ := os.ReadFile(crtPath)
		failOutput = true
		run(t, true)
		after, _ := os.ReadFile(crtPath)
		if len(notifications()) != 2 || string(before) != string(after) {
			t.Fatal("output persistence failure reached downstream")
		}
		failOutput = false
	})
	t.Run("retry after failure restores the complete pipeline", func(t *testing.T) {
		run(t, false)
		if calls != 5 || count() != 4 || len(notifications()) != 3 {
			t.Fatalf("retry calls=%d certificates=%d notifications=%d", calls, count(), len(notifications()))
		}
		latest, err := assets.CertificateReference(pb, firstID)
		if err != nil {
			t.Fatal(err)
		}
		if latest.GetString("subjectName") != "changed.example.test" {
			t.Fatal("retry used stale domain configuration")
		}
		disk, _ := os.ReadFile(crtPath)
		if string(disk) != latest.GetString("certificate") {
			t.Fatal("retry did not deploy latest certificate")
		}
	})
	t.Run("deleting issuing history preserves renewal state", func(t *testing.T) {
		ctx := context.Background()
		previous, err := outputs.GetLastIssuance(ctx, workflow.Id, "apply")
		if err != nil {
			t.Fatal(err)
		}
		latest, err := assets.CertificateReference(pb, firstID)
		if err != nil {
			t.Fatal(err)
		}
		// Remove the latest issuing run while older output records still exist.
		if deleted, err := repository.NewWorkflowRunRepository().DeleteWithExprs(ctx, dbx.HashExp{"id": previous.RunId}); err != nil || deleted != 1 {
			t.Fatalf("deleted %d issuing runs: %v", deleted, err)
		}
		if _, err := pb.FindRecordById("workflow_output", previous.Id); err == nil {
			t.Fatal("the issuing run's history still exists")
		}
		var retainedConfig string
		if err := pb.DB().NewQuery("SELECT sealed_config FROM _opsnote_workflow_issuance WHERE workflow_id = {:workflow} AND node_id = 'apply'").
			Bind(dbx.Params{"workflow": workflow.Id}).Row(&retainedConfig); err != nil || !secretstore.IsSealed(retainedConfig) {
			t.Fatalf("retained configuration was not encrypted: %v", err)
		}
		retained, err := outputs.GetLastIssuance(ctx, workflow.Id, "apply")
		if err != nil || retained.Id != previous.Id {
			t.Fatalf("latest issuance not retained: %v", err)
		}
		callsBefore := calls
		run(t, false)
		if calls != callsBefore {
			t.Fatal("history cleanup caused a new certificate request")
		}
		disk, err := os.ReadFile(crtPath)
		if err != nil || string(disk) != latest.GetString("certificate") {
			t.Fatalf("workflow lost the retained certificate: %v", err)
		}
		if err := pb.Delete(workflow); err != nil {
			t.Fatal(err)
		}
		var remaining int
		if err := pb.DB().NewQuery("SELECT count(*) FROM _opsnote_workflow_issuance WHERE workflow_id = {:workflow}").
			Bind(dbx.Params{"workflow": workflow.Id}).Row(&remaining); err != nil || remaining != 0 {
			t.Fatalf("deleted workflow left %d issuance records: %v", remaining, err)
		}
	})
	if workflow.GetBool("enabled") {
		t.Fatal("test enabled automatic renewal")
	}
}

type deploymentCertificateRepo struct {
	certificateRepository
	certificate *domain.Certificate
}

func (r *deploymentCertificateRepo) GetById(context.Context, string) (*domain.Certificate, error) {
	return r.certificate, nil
}

type deploymentOutputRepo struct {
	workflowOutputRepository
	output *domain.WorkflowOutput
}

func (r *deploymentOutputRepo) GetByWorkflowIdAndNodeId(context.Context, string, string) (*domain.WorkflowOutput, error) {
	return r.output, nil
}

func TestDeployCertificateChangeIgnoresRecordAge(t *testing.T) {
	dir := t.TempDir()
	crtPath, keyPath := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	older := pipelineCertificate(t, 101, "older.example.test")
	newer := pipelineCertificate(t, 102, "newer.example.test")
	config := func() domain.WorkflowNodeConfig {
		return domain.WorkflowNodeConfig{
			"certificateOutputNodeId": "source", "provider": "local", "skipOnLastSucceeded": true,
			"providerConfig": map[string]any{"fileFormat": "PEM", "filePathForCrt": crtPath, "filePathForKey": keyPath},
		}
	}
	certs, outputs := &deploymentCertificateRepo{}, &deploymentOutputRepo{}
	deploy := newBizDeployNodeExecutor().(*bizDeployNodeExecutor)
	deploy.certificateRepo, deploy.wfoutputRepo = certs, outputs
	run := func(cert *domain.Certificate, deployed bool) {
		t.Helper()
		certs.certificate = cert
		node := &Node{Id: "deploy", Type: NodeTypeBizDeploy, Data: domain.WorkflowNodeData{Config: config()}}
		inputs := newInOutManager()
		inputs.Set("source", stateIOTypeRef, "certificate", "certificate#"+cert.Id, stateValTypeString, false)
		execCtx := newNodeExecutionContext((&WorkflowContext{}).SetContext(context.Background()).SetInputsManager(inputs), node)
		result, err := deploy.Execute(execCtx)
		if err != nil || result.outputForced != deployed {
			t.Fatalf("expected certificate %s deployed=%v: %v", cert.Id, deployed, err)
		}
		if deployed {
			outputs.output = &domain.WorkflowOutput{Meta: domain.Meta{UpdatedAt: time.Now()}, NodeConfig: node.Data.Config, Succeeded: true}
		}
		got, err := os.ReadFile(crtPath)
		if err != nil || string(got) != cert.Certificate {
			t.Fatalf("wrong certificate deployed: %v", err)
		}
	}
	run(&domain.Certificate{Meta: domain.Meta{Id: "newer", UpdatedAt: time.Now()}, Certificate: newer.FullChainCertificate, PrivateKey: newer.PrivateKey}, true)
	olderRecord := &domain.Certificate{Meta: domain.Meta{Id: "older", UpdatedAt: time.Now().Add(-time.Hour)}, Certificate: older.FullChainCertificate, PrivateKey: older.PrivateKey}
	run(olderRecord, true)
	run(olderRecord, false)
	olderRecord.Certificate, olderRecord.PrivateKey = newer.FullChainCertificate, newer.PrivateKey
	run(olderRecord, true)
	delete(outputs.output.NodeConfig, "_deployedCertificate")
	run(olderRecord, true)
}

func TestDeployUsesCertificateAndKeyReadBySourceNode(t *testing.T) {
	before := pipelineCertificate(t, 103, "before.example.test")
	after := pipelineCertificate(t, 104, "after.example.test")
	record := &domain.Certificate{Meta: domain.Meta{Id: "selected-record"}}
	record.PopulateFromPEM(before.FullChainCertificate, before.PrivateKey)
	repo := &deploymentCertificateRepo{certificate: record}
	source := newBizUploadNodeExecutor().(*bizUploadNodeExecutor)
	source.certificateRepo = repo
	deploy := newBizDeployNodeExecutor().(*bizDeployNodeExecutor)
	deploy.wfoutputRepo, deploy.certificateRepo = &deploymentOutputRepo{}, repo
	dir := t.TempDir()
	crtPath, keyPath := filepath.Join(dir, "certificate.pem"), filepath.Join(dir, "private.key")
	run := (&WorkflowContext{}).SetContext(t.Context()).SetInputsManager(newInOutManager())
	sourceNode := &Node{Id: "source", Type: NodeTypeBizUpload, Data: domain.WorkflowNodeData{Config: domain.WorkflowNodeConfig{
		"source": "record", "_resolvedCertificateId": record.Id,
	}}}
	deployNode := &Node{Id: "deploy", Type: NodeTypeBizDeploy, Data: domain.WorkflowNodeData{Config: domain.WorkflowNodeConfig{
		"certificateOutputNodeId": "source", "provider": "local",
		"providerConfig": map[string]any{"fileFormat": "PEM", "filePathForCrt": crtPath, "filePathForKey": keyPath},
	}}}

	result, err := source.Execute(newNodeExecutionContext(run, sourceNode))
	if err != nil {
		t.Fatal(err)
	}
	run.inputs.Add(result.Outputs[0])
	record.PopulateFromPEM(after.FullChainCertificate, after.PrivateKey)
	if _, err := deploy.Execute(newNodeExecutionContext(run, deployNode)); err != nil {
		t.Fatal(err)
	}
	for path, expected := range map[string]string{crtPath: before.FullChainCertificate, keyPath: before.PrivateKey} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != expected {
			t.Fatalf("deployment did not use the source node's version for %q: %v", path, err)
		}
	}

	record.IsRevoked = true
	if _, err := deploy.Execute(newNodeExecutionContext(run, deployNode)); err == nil {
		t.Fatal("deployment accepted a revoked source record")
	}
	run.inputs.Set("source", stateIOTypeRef, "certificate", "certificate#"+record.Id, stateValTypeString, false)
	if _, err := deploy.Execute(newNodeExecutionContext(run, deployNode)); err == nil {
		t.Fatal("deployment accepted a revoked certificate from a workflow output")
	}
	deployNode.Data.Config["_resolvedCertificateId"] = record.Id
	if _, err := deploy.Execute(newNodeExecutionContext(run, deployNode)); err == nil {
		t.Fatal("deployment accepted a directly selected revoked certificate")
	}
}

func pipelineCertificate(t *testing.T, serial int64, host string) *certacme.ObtainCertificateResponse {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(90 * 24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return &certacme.ObtainCertificateResponse{CAProvider: domain.CAProviderTypeLetsEncrypt, FullChainCertificate: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})), ACMEAccountUrl: "https://ca.example.test/account/1", ACMECertificateUrl: "https://ca.example.test/certificate/1"}
}
