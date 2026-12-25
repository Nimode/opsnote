package engine

import (
	"crypto/sha256"
	"fmt"
	"log/slog"
	"reflect"
	"strings"

	"github.com/certimate-go/certimate/internal/certmgmt"
	"github.com/certimate-go/certimate/internal/domain"
	"github.com/certimate-go/certimate/internal/repository"
)

/**
 * Inputs:
 *   - ref: "certificate": string
 *
 * Variables:
 *   - "node.skipped": boolean
 */
type bizDeployNodeExecutor struct {
	nodeExecutor

	accessRepo      accessRepository
	certificateRepo certificateRepository
	wfoutputRepo    workflowOutputRepository
}

func (ne *bizDeployNodeExecutor) Execute(execCtx *NodeExecutionContext) (*NodeExecutionResult, error) {
	execRes := newNodeExecutionResult(execCtx.Node)

	nodeCfg := execCtx.Node.Data.Config.AsBizDeploy()
	ne.logger.Info("ready to deploy certificate ...", slog.String("provider", nodeCfg.Provider))

	// 查询上次执行结果
	lastOutput, err := ne.getLastOutputArtifacts(execCtx)
	if err != nil {
		return execRes, err
	} else {
		if lastOutput != nil {
			ne.logger.Info(fmt.Sprintf("found last node output #%s record", lastOutput.RunId))
		}
	}

	certificateID, _ := execCtx.Node.Data.Config["_resolvedCertificateId"].(string)
	var pinned *deploymentCertificate
	if certificateID == "" {
		if input, ok := execCtx.inputs.Get(nodeCfg.CertificateOutputNodeId, "certificate"); ok {
			ref, _ := input.Value.(string)
			if id, valid := strings.CutPrefix(ref, domain.CollectionNameCertificate+"#"); valid {
				certificateID = id
				pinned = input.deploymentMaterial
			}
		}
	}
	if certificateID == "" {
		return execRes, fmt.Errorf("invalid input certificate")
	}
	inputCertificate, err := ne.certificateRepo.GetById(execCtx.Context(), certificateID)
	if err != nil {
		return execRes, err
	}
	if inputCertificate == nil {
		return execRes, fmt.Errorf("invalid input certificate")
	}
	if inputCertificate.IsRevoked {
		return execRes, fmt.Errorf("所选证书已吊销，请重新选择")
	}
	certificatePEM, privateKeyPEM := inputCertificate.Certificate, inputCertificate.PrivateKey
	if pinned != nil {
		certificatePEM, privateKeyPEM = pinned.certificatePEM, pinned.privateKeyPEM
	}

	certificateVersion := fmt.Sprintf("%s:%x", inputCertificate.Id, sha256.Sum256([]byte(certificatePEM)))
	if ne.canSkip(execCtx, nodeCfg, lastOutput, certificateVersion) {
		ne.logger.Info("skip this deployment, because the same certificate was already deployed to this target")
		execRes.AddVariableWithScope(execCtx.Node.Id, stateVarKeyNodeSkipped, true, stateValTypeBoolean)
		return execRes, nil
	}
	execRes.AddVariableWithScope(execCtx.Node.Id, stateVarKeyNodeSkipped, false, stateValTypeBoolean)

	// 读取部署提供商授权
	providerAccessConfig := make(map[string]any)
	if nodeCfg.ProviderAccessId != "" {
		if access, err := ne.accessRepo.GetById(execCtx.Context(), nodeCfg.ProviderAccessId); err != nil {
			return nil, fmt.Errorf("failed to get access #%s record: %w", nodeCfg.ProviderAccessId, err)
		} else {
			providerAccessConfig = access.Config
		}
	}

	// 部署证书
	deployer := certmgmt.NewClient(certmgmt.WithLogger(ne.logger))
	deployReq := &certmgmt.DeployCertificateRequest{
		Provider:               domain.DeploymentProviderType(nodeCfg.Provider),
		ProviderAccessConfig:   providerAccessConfig,
		ProviderExtendedConfig: nodeCfg.ProviderConfig,
		CertificatePEM:         certificatePEM,
		PrivateKeyPEM:          privateKeyPEM,
	}
	if _, err := deployer.DeployCertificate(execCtx.Context(), deployReq); err != nil {
		ne.logger.Warn("could not deploy certificate")
		return execRes, err
	}

	// 节点输出
	execCtx.Node.Data.Config["_deployedCertificate"] = certificateVersion
	execRes.outputForced = true

	ne.logger.Info("deployment completed")
	return execRes, nil
}

func (ne *bizDeployNodeExecutor) getLastOutputArtifacts(execCtx *NodeExecutionContext) (*domain.WorkflowOutput, error) {
	lastOutput, err := ne.wfoutputRepo.GetByWorkflowIdAndNodeId(execCtx.Context(), execCtx.WorkflowId, execCtx.Node.Id)
	if err != nil && !domain.IsRecordNotFoundError(err) {
		return nil, fmt.Errorf("failed to get last output record of node #%s: %w", execCtx.Node.Id, err)
	}

	return lastOutput, nil
}

func (ne *bizDeployNodeExecutor) canSkip(execCtx *NodeExecutionContext, cfg domain.WorkflowNodeConfigForBizDeploy, lastOutput *domain.WorkflowOutput, certificateVersion string) bool {
	if !cfg.SkipOnLastSucceeded || lastOutput == nil || !lastOutput.Succeeded {
		return false
	}
	lastVersion, _ := lastOutput.NodeConfig["_deployedCertificate"].(string)
	lastCfg := lastOutput.NodeConfig.AsBizDeploy()
	return lastVersion == certificateVersion &&
		cfg.CertificateOutputNodeId == lastCfg.CertificateOutputNodeId &&
		cfg.Provider == lastCfg.Provider &&
		cfg.ProviderAccessId == lastCfg.ProviderAccessId &&
		reflect.DeepEqual(cfg.ProviderConfig, lastCfg.ProviderConfig) &&
		reflect.DeepEqual(execCtx.Node.Data.Config["_assetSnapshot"], lastOutput.NodeConfig["_assetSnapshot"])
}

func newBizDeployNodeExecutor() NodeExecutor {
	return &bizDeployNodeExecutor{
		nodeExecutor:    nodeExecutor{logger: slog.Default()},
		accessRepo:      repository.NewAccessRepository(),
		certificateRepo: repository.NewCertificateRepository(),
		wfoutputRepo:    repository.NewWorkflowOutputRepository(),
	}
}
