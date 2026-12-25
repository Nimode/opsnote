package engine

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/certimate-go/certimate/internal/domain"
	"github.com/certimate-go/certimate/internal/repository"
	xcert "github.com/certimate-go/certimate/pkg/utils/cert"
)

/**
 * Outputs:
 *   - ref: "certificate": string
 *
 * Variables:
 *   - "node.skipped": boolean
 *   - "certificate.commanName": string
 *   - "certificate.subjectAltNames": string
 *   - "certificate.notBefore": datetime
 *   - "certificate.notAfter": datetime
 *   - "certificate.secondsLeft": number
 *   - "certificate.hoursLeft": number
 *   - "certificate.daysLeft": number
 *   - "certificate.validity": boolean
 */
type bizUploadNodeExecutor struct {
	nodeExecutor

	certificateRepo certificateRepository
	wfoutputRepo    workflowOutputRepository
}

const (
	BizUploadSourceForm  = "form"
	BizUploadSourceLocal = "local"
	BizUploadSourceURL   = "url"
)

func (ne *bizUploadNodeExecutor) Execute(execCtx *NodeExecutionContext) (*NodeExecutionResult, error) {
	execRes := newNodeExecutionResult(execCtx.Node)

	nodeCfg := execCtx.Node.Data.Config.AsBizUpload()
	if nodeCfg.Source == "record" {
		id, _ := execCtx.Node.Data.Config["_resolvedCertificateId"].(string)
		if id == "" {
			return execRes, fmt.Errorf("请选择证书记录")
		}
		certificate, err := ne.certificateRepo.GetById(execCtx.Context(), id)
		if err != nil {
			return execRes, err
		}
		if certificate.IsRevoked {
			return execRes, fmt.Errorf("所选证书已吊销，请重新选择")
		}
		if certificate.PrivateKey == "" {
			return execRes, fmt.Errorf("所选证书缺少私钥，无法用于部署")
		}
		execRes.addOutputState(InOutState{
			NodeId: execCtx.Node.Id, Type: stateIOTypeRef, Name: "certificate",
			Value: domain.CollectionNameCertificate + "#" + certificate.Id, ValueType: stateValTypeString,
			Persistent: true, CertificateSnapshot: snapshotCertificate(certificate),
			deploymentMaterial: &deploymentCertificate{
				certificatePEM: certificate.Certificate,
				privateKeyPEM:  certificate.PrivateKey,
			},
		})
		ne.setVariablesOfResult(execCtx, execRes, certificate)
		return execRes, nil
	}
	ne.logger.Info("ready to upload certificate ...", slog.String("source", nodeCfg.Source))

	// 查询上次执行结果
	lastOutput, lastCertificate, err := ne.getLastOutputArtifacts(execCtx)
	if err != nil {
		return execRes, err
	} else {
		if lastOutput != nil {
			ne.logger.Info(fmt.Sprintf("found last node output #%s record", lastOutput.RunId))
		}

		if lastCertificate != nil {
			ne.setVariablesOfResult(execCtx, execRes, lastCertificate)
			ne.logger.Info(fmt.Sprintf("found last certificate #%s record", lastCertificate.Id))
		}
	}

	// 检测是否可以跳过本次执行
	if skippable, reason := ne.checkCanSkip(execCtx, lastOutput, lastCertificate); skippable {
		ne.logger.Info(fmt.Sprintf("skip this uploading, because %s", reason))

		if lastCertificate != nil {
			ne.setOuputsOfResult(execCtx, execRes, lastCertificate, true)
		}
		execRes.AddVariableWithScope(execCtx.Node.Id, stateVarKeyNodeSkipped, true, stateValTypeBoolean)
		return execRes, nil
	} else if reason != "" {
		ne.logger.Info(fmt.Sprintf("re-upload, because %s", reason))
	} else if lastCertificate != nil {
		ne.logger.Info("no found last uploaded certificate, begin to upload")
	} else {
		ne.logger.Info("try to upload")
	}

	// 获取证书及私钥
	var certPEM, privkeyPEM string
	switch nodeCfg.Source {
	case BizUploadSourceForm:
		{
			certPEM = nodeCfg.Certificate
			privkeyPEM = nodeCfg.PrivateKey
		}

	case BizUploadSourceLocal:
		{
			certData, err := os.ReadFile(nodeCfg.Certificate)
			if err != nil {
				return execRes, fmt.Errorf("failed to read certificate file from local path: %w", err)
			} else {
				certPEM = string(certData)
			}

			privkeyData, err := os.ReadFile(nodeCfg.PrivateKey)
			if err != nil {
				return execRes, fmt.Errorf("failed to read private key file from local path: %w", err)
			} else {
				privkeyPEM = string(privkeyData)
			}
		}

	case BizUploadSourceURL:
		{
			certPEM, err = downloadCertificatePart(execCtx.Context(), nodeCfg.Certificate)
			if err != nil {
				return execRes, err
			}
			privkeyPEM, err = downloadCertificatePart(execCtx.Context(), nodeCfg.PrivateKey)
			if err != nil {
				return execRes, err
			}
		}

	default:
		return execRes, fmt.Errorf("unsupported upload source: '%s'", nodeCfg.Source)
	}

	// 先校验新输入的证书链、私钥及匹配关系，避免证书未变而私钥已损坏或不匹配时误跳过
	certX509, _, err := xcert.ValidateCertificateKeyPairFromPEM(certPEM, privkeyPEM)
	if err != nil {
		return execRes, err
	}
	if certX509.NotAfter.Before(time.Now()) {
		ne.logger.Warn(fmt.Sprintf("the uploaded certificate has expired at %s", certX509.NotAfter.UTC().Format(time.RFC3339)))
	}

	// 二次检测是否可以跳过执行
	if lastCertificate != nil && lastCertificate.PrivateKey != "" {
		if xcert.EqualCertificatesBundleFromPEM(certPEM, lastCertificate.Certificate) {
			ne.logger.Info("skip this uploading, because the last uploaded certificate already exists")
			ne.setOuputsOfResult(execCtx, execRes, lastCertificate, true)
			execRes.AddVariableWithScope(execCtx.Node.Id, stateVarKeyNodeSkipped, true, stateValTypeBoolean)
			return execRes, nil
		}
	}

	// 保存证书实体
	certificate := &domain.Certificate{
		Source:         domain.CertificateSourceTypeUpload,
		WorkflowId:     execCtx.WorkflowId,
		WorkflowRunId:  execCtx.RunId,
		WorkflowNodeId: execCtx.Node.Id,
	}
	certificate.PopulateFromPEM(certPEM, privkeyPEM)
	if certificate, err := ne.certificateRepo.Save(execCtx.Context(), certificate); err != nil {
		ne.logger.Warn("could not save certificate")
		return execRes, err
	} else {
		ne.logger.Info("certificate saved", slog.String("recordId", certificate.Id))
	}

	// 节点输出
	ne.setOuputsOfResult(execCtx, execRes, certificate, true)
	ne.setVariablesOfResult(execCtx, execRes, certificate)

	ne.logger.Info("uploading completed")
	return execRes, nil
}

func snapshotCertificate(certificate *domain.Certificate) *domain.CertificateSnapshot {
	var publicChain strings.Builder
	remaining := []byte(certificate.Certificate)
	for len(remaining) > 0 {
		block, rest := pem.Decode(remaining)
		if block == nil {
			break
		}
		remaining = rest
		if block.Type == "CERTIFICATE" {
			if _, err := x509.ParseCertificate(block.Bytes); err == nil {
				publicChain.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: block.Bytes}))
			}
		}
	}
	return &domain.CertificateSnapshot{
		Certificate: publicChain.String(), SerialNumber: certificate.SerialNumber,
		SubjectName: certificate.SubjectName, SubjectAltNames: certificate.SubjectAltNames,
		IssuerName: certificate.IssuerName, IssuerOrg: certificate.IssuerOrg, KeyAlgorithm: certificate.KeyAlgorithm.String(),
		ValidityNotBefore: certificate.ValidityNotBefore, ValidityNotAfter: certificate.ValidityNotAfter, IsRevoked: certificate.IsRevoked,
	}
}

func (ne *bizUploadNodeExecutor) getLastOutputArtifacts(execCtx *NodeExecutionContext) (*domain.WorkflowOutput, *domain.Certificate, error) {
	lastOutput, err := ne.wfoutputRepo.GetByWorkflowIdAndNodeId(execCtx.Context(), execCtx.WorkflowId, execCtx.Node.Id)
	if err != nil && !domain.IsRecordNotFoundError(err) {
		return nil, nil, fmt.Errorf("failed to get last output record of node #%s: %w", execCtx.Node.Id, err)
	}

	if lastOutput != nil {
		var lastCertificate *domain.Certificate
		var certificateId string
		for _, output := range lastOutput.Outputs {
			if output != nil && output.Name == "certificate" && output.Type == stateIOTypeRef {
				if id, ok := strings.CutPrefix(output.Value, domain.CollectionNameCertificate+"#"); ok {
					certificateId = id
					break
				}
			}
		}
		if certificateId != "" {
			lastCertificate, err = ne.certificateRepo.GetById(execCtx.Context(), certificateId)
		} else {
			lastCertificate, err = ne.certificateRepo.GetByWorkflowRunIdAndNodeId(execCtx.Context(), lastOutput.RunId, lastOutput.NodeId)
		}
		if err != nil && !domain.IsRecordNotFoundError(err) {
			return lastOutput, nil, fmt.Errorf("failed to get last certificate record of node #%s: %w", execCtx.Node.Id, err)
		}

		return lastOutput, lastCertificate, nil
	}

	return lastOutput, nil, nil
}

func (ne *bizUploadNodeExecutor) checkCanSkip(execCtx *NodeExecutionContext, lastOutput *domain.WorkflowOutput, lastCertificate *domain.Certificate) (_skip bool, _reason string) {
	thisNodeCfg := execCtx.Node.Data.Config.AsBizUpload()

	if lastOutput != nil && lastOutput.Succeeded {
		// 比较和上次上传时的关键配置（即影响证书上传的）参数是否一致
		lastNodeCfg := lastOutput.NodeConfig.AsBizUpload()

		if thisNodeCfg.Source != lastNodeCfg.Source {
			return false, "the configuration item 'Source' changed"
		}

		switch thisNodeCfg.Source {
		case BizUploadSourceForm:
			if strings.TrimSpace(thisNodeCfg.Certificate) != strings.TrimSpace(lastNodeCfg.Certificate) {
				return false, "the configuration item 'Certificate' changed"
			}
			if strings.TrimSpace(thisNodeCfg.PrivateKey) != strings.TrimSpace(lastNodeCfg.PrivateKey) {
				return false, "the configuration item 'PrivateKey' changed"
			}

		default:
			// 本地或远程文件来源，需实际下载后才能比较
			return false, ""
		}
	}

	if lastCertificate != nil && lastCertificate.PrivateKey != "" {
		return true, "the last uploaded certificate already exists"
	}

	return false, ""
}

func (ne *bizUploadNodeExecutor) setOuputsOfResult(execCtx *NodeExecutionContext, execRes *NodeExecutionResult, certificate *domain.Certificate, persistent bool) {
	if certificate != nil {
		key := "certificate"
		value := fmt.Sprintf("%s#%s", domain.CollectionNameCertificate, certificate.Id)
		if persistent {
			state := InOutState{
				NodeId:              execCtx.Node.Id,
				Type:                stateIOTypeRef,
				Name:                key,
				Value:               value,
				ValueType:           stateValTypeString,
				Persistent:          true,
				CertificateSnapshot: snapshotCertificate(certificate),
			}
			if certificate.PrivateKey != "" {
				state.deploymentMaterial = &deploymentCertificate{
					certificatePEM: certificate.Certificate,
					privateKeyPEM:  certificate.PrivateKey,
				}
			}
			execRes.addOutputState(state)
		} else {
			execRes.AddOutput(stateIOTypeRef, key, value, stateValTypeString)
		}
	}
}

func (ne *bizUploadNodeExecutor) setVariablesOfResult(execCtx *NodeExecutionContext, execRes *NodeExecutionResult, certificate *domain.Certificate) {
	var vCommonName string
	var vSubjectAltNames string
	var vNotBefore time.Time
	var vNotAfter time.Time

	if certificate != nil {
		vCommonName = strings.Split(certificate.SubjectAltNames, ";")[0]
		vSubjectAltNames = certificate.SubjectAltNames
		vNotBefore = certificate.ValidityNotBefore
		vNotAfter = certificate.ValidityNotAfter
	}

	execRes.AddVariable(stateVarKeyCertificateDomain, vCommonName, stateValTypeString)
	execRes.AddVariable(stateVarKeyCertificateDomains, vSubjectAltNames, stateValTypeString)
	execRes.AddVariable(stateVarKeyCertificateCommonName, vCommonName, stateValTypeString)
	execRes.AddVariable(stateVarKeyCertificateSubjectAltNames, vSubjectAltNames, stateValTypeString)
	execRes.AddVariableWithScope(execCtx.Node.Id, stateVarKeyCertificateDomain, vCommonName, stateValTypeString)
	execRes.AddVariableWithScope(execCtx.Node.Id, stateVarKeyCertificateDomains, vSubjectAltNames, stateValTypeString)
	execRes.AddVariableWithScope(execCtx.Node.Id, stateVarKeyCertificateCommonName, vCommonName, stateValTypeString)
	execRes.AddVariableWithScope(execCtx.Node.Id, stateVarKeyCertificateSubjectAltNames, vSubjectAltNames, stateValTypeString)
	execRes.addCertificateValidityVariables(execCtx.Node.Id, vNotBefore, vNotAfter, time.Now())
}

func newBizUploadNodeExecutor() NodeExecutor {
	return &bizUploadNodeExecutor{
		nodeExecutor:    nodeExecutor{logger: slog.Default()},
		certificateRepo: repository.NewCertificateRepository(),
		wfoutputRepo:    repository.NewWorkflowOutputRepository(),
	}
}
