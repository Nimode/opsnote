package assets

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	secretstore "github.com/certimate-go/certimate/internal/security"
	"net"
	"strings"

	"github.com/certimate-go/certimate/internal/domain"
	xcert "github.com/certimate-go/certimate/pkg/utils/cert"
	"github.com/certimate-go/certimate/pkg/utils/domainname"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

type DomainBinding struct {
	ID       string `json:"id"`
	Wildcard bool   `json:"wildcard,omitempty"`
}

type WorkflowAssetRefs struct {
	Domains            []DomainBinding `json:"domains,omitempty"`
	DomainID           string          `json:"domainId,omitempty"`
	ServerID           string          `json:"serverId,omitempty"`
	FollowDomainServer bool            `json:"followDomainServer,omitempty"`
	CertificateID      string          `json:"certificateId,omitempty"`
}

func decodeAssetRefs(config map[string]any) (WorkflowAssetRefs, error) {
	var refs WorkflowAssetRefs
	body, err := json.Marshal(config["_assetRefs"])
	if err == nil {
		err = json.Unmarshal(body, &refs)
	}
	if len(refs.Domains) > 100 {
		return refs, fmt.Errorf("每个节点最多选择 100 个域名")
	}
	return refs, err
}

func cloneInput(config map[string]any) (map[string]any, error) {
	body, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	if len(body) > 2*1024*1024 {
		return nil, fmt.Errorf("节点配置内容过大")
	}
	var result map[string]any
	err = json.Unmarshal(body, &result)
	if result == nil {
		result = map[string]any{}
	}
	return result, err
}

func inputString(config map[string]any, key string) string {
	value, _ := config[key].(string)
	return strings.TrimSpace(value)
}

func ensureDomain(pb core.App, raw, serverID string) (*core.Record, error) {
	host, err := domainname.Normalize(strings.TrimPrefix(strings.TrimSpace(raw), "*."))
	if err != nil {
		return nil, err
	}
	records, err := pb.FindRecordsByFilter(CollectionNameDomains, "domain = {:host}", "id", 1, 0, dbx.Params{"host": host})
	if err != nil {
		return nil, err
	}
	if len(records) > 0 {
		return records[0], nil
	}
	collection, err := pb.FindCollectionByNameOrId(CollectionNameDomains)
	if err != nil {
		return nil, err
	}
	record := core.NewRecord(collection)
	record.Set("domain", host)
	record.Set("serverRef", serverID)
	record.Set("autoLookup", true)
	if err := pb.Save(record); err != nil {
		return nil, err
	}
	return record, nil
}

func EnsureServer(pb core.App, name, host string, port int) (*core.Record, error) {
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if host == "" || len(host) > 255 || strings.ContainsAny(host, "/\\\r\n\t ") {
		return nil, fmt.Errorf("服务器主机地址不正确")
	}
	if net.ParseIP(host) == nil {
		if strings.Contains(host, ":") {
			return nil, fmt.Errorf("服务器地址和端口需要分别填写")
		}
		host = strings.ToLower(strings.TrimSuffix(host, "."))
	}
	if port == 0 {
		port = 22
	}
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("服务器 SSH 端口不正确")
	}
	records, err := pb.FindRecordsByFilter(CollectionNameServers, "host = {:host} && (sshPort = {:port} || (sshPort = 0 && {:port} = 22))", "created,id", 1, 0, dbx.Params{"host": host, "port": port})
	if err != nil {
		return nil, err
	}
	if len(records) > 0 {
		return records[0], nil
	}
	collection, err := pb.FindCollectionByNameOrId(CollectionNameServers)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = host
	}
	letters := []rune(name)
	if len(letters) > 64 {
		name = string(letters[:64])
	}
	record := core.NewRecord(collection)
	record.Set("name", name)
	record.Set("host", host)
	record.Set("sshPort", port)
	if err := pb.Save(record); err != nil {
		return nil, err
	}
	return record, nil
}

// ImportCertificate 验证证书、匹配私钥及中间证书签发链后入库，重复的同一张证书复用已有记录。
func ImportCertificate(pb core.App, certificatePEM, privateKeyPEM, replaceID string) (*core.Record, error) {
	if len(certificatePEM)+len(privateKeyPEM) > 2*1024*1024 {
		return nil, fmt.Errorf("证书内容过大")
	}
	parsed, _, err := xcert.ValidateCertificateKeyPairFromPEM(certificatePEM, privateKeyPEM)
	if err != nil {
		return nil, err
	}
	model := (&domain.Certificate{Source: domain.CertificateSourceTypeUpload}).PopulateFromPEM(certificatePEM, privateKeyPEM)
	records, err := pb.FindRecordsByFilter("certificate", "serialNumber = {:serial} && issuerName = {:issuer} && deleted = null", "id", 0, 0, dbx.Params{"serial": model.SerialNumber, "issuer": model.IssuerName})
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		existing, _ := pem.Decode([]byte(record.GetString("certificate")))
		if existing != nil && bytes.Equal(existing.Bytes, parsed.Raw) {
			if replaceID != "" && replaceID != record.Id {
				return nil, fmt.Errorf("相同证书已存在，请直接选择该证书")
			}
			if model.IssuerCertificate != "" && model.IssuerCertificate != record.GetString("issuerCertificate") {
				if record.GetString("source") != domain.CertificateSourceTypeUpload.String() || record.GetString("workflowRef") != "" || record.GetString("workflowNodeId") != "" {
					return nil, fmt.Errorf("该证书由工作流生成，请在原工作流中更新证书链")
				}
				record.Set("certificate", model.Certificate)
				record.Set("issuerCertificate", model.IssuerCertificate)
				if err := pb.Save(record); err != nil {
					return nil, err
				}
			}
			return record, nil
		}
	}
	collection, err := pb.FindCollectionByNameOrId("certificate")
	if err != nil {
		return nil, err
	}
	record := core.NewRecord(collection)
	if replaceID != "" {
		record, err = pb.FindRecordById(collection, replaceID)
		if err != nil {
			return nil, fmt.Errorf("待更新的证书不存在")
		}
		if record.GetString("workflowRef") != "" || !record.GetDateTime("deleted").IsZero() {
			return nil, fmt.Errorf("工作流签发的证书由原工作流更新，请单独导入新证书")
		}
	}
	for key, value := range map[string]any{"source": "upload", "certificate": model.Certificate, "privateKey": model.PrivateKey, "issuerCertificate": model.IssuerCertificate, "serialNumber": model.SerialNumber, "subjectName": model.SubjectName, "subjectAltNames": model.SubjectAltNames, "issuerName": model.IssuerName, "issuerOrg": model.IssuerOrg, "keyAlgorithm": model.KeyAlgorithm.String(), "validationPolicy": model.ValidationPolicy.String(), "validityNotBefore": model.ValidityNotBefore, "validityNotAfter": model.ValidityNotAfter, "validityInterval": model.ValidityInterval, "isRevoked": false, "isRenewed": false} {
		record.Set(key, value)
	}
	if err := pb.Save(record); err != nil {
		return nil, err
	}
	for _, name := range append(parsed.DNSNames, parsed.Subject.CommonName) {
		if _, err := domainname.Normalize(strings.TrimPrefix(name, "*.")); err == nil {
			if _, err := ensureDomain(pb, name, ""); err != nil {
				return nil, err
			}
		}
	}
	return record, nil
}

func findAsset(pb core.App, collection, id string) (*core.Record, error) {
	record, err := pb.FindRecordById(collection, id)
	if err != nil || collection == "certificate" && !record.GetDateTime("deleted").IsZero() {
		return nil, fmt.Errorf("引用的%s记录不存在或已删除，请重新选择", collection)
	}
	return record, nil
}

var ErrCertificateReferenceMissing = errors.New("引用的证书记录不存在或已删除，请重新选择")

// CertificateReference 对工作流生成的证书跟随其节点的最新证书；手动证书读取当前记录。
func CertificateReference(pb core.App, id string) (*core.Record, error) {
	record, err := pb.FindRecordById("certificate", id)
	var workflow, node string
	switch {
	case err == nil:
		workflow, node = record.GetString("workflowRef"), record.GetString("workflowNodeId")
	case errors.Is(err, sql.ErrNoRows):
		var origin struct {
			Workflow string `db:"workflow_id"`
			Node     string `db:"node_id"`
		}
		err = pb.DB().NewQuery("SELECT workflow_id, node_id FROM _opsnote_certificate_origins WHERE certificate_id = {:id}").
			Bind(dbx.Params{"id": id}).One(&origin)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		workflow, node = origin.Workflow, origin.Node
	default:
		return nil, err
	}
	if workflow != "" && node != "" {
		records, err := pb.FindRecordsByFilter("certificate", "workflowRef = {:workflow} && workflowNodeId = {:node} && deleted = null", "-created,-id", 1, 0, dbx.Params{"workflow": workflow, "node": node})
		if err != nil {
			return nil, err
		}
		if len(records) > 0 {
			return records[0], nil
		}
	}
	if record == nil || !record.GetDateTime("deleted").IsZero() {
		return nil, ErrCertificateReferenceMissing
	}
	return record, nil
}

// PrepareWorkflowInputs 在用户保存节点时登记手动输入，返回仅含记录引用的配置。
func PrepareWorkflowInputs(ctx context.Context, pb core.App, nodeType string, input map[string]any) (map[string]any, error) {
	config, err := cloneInput(input)
	if err != nil {
		return nil, err
	}
	refs, err := decodeAssetRefs(config)
	if err != nil {
		return nil, err
	}
	err = pb.RunInTransaction(func(tx core.App) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch nodeType {
		case "bizApply":
			if inputString(config, "identifier") == "ip" {
				refs.Domains = nil
				break
			}
			if len(refs.Domains) == 0 {
				names := strings.Split(inputString(config, "domains"), ";")
				if len(names) > 100 {
					return fmt.Errorf("每个节点最多登记 100 个域名")
				}
				for _, name := range names {
					if strings.TrimSpace(name) == "" {
						continue
					}
					record, err := ensureDomain(tx, name, "")
					if err != nil {
						return err
					}
					refs.Domains = append(refs.Domains, DomainBinding{ID: record.Id, Wildcard: strings.HasPrefix(strings.TrimSpace(name), "*.")})
				}
			}
		case "bizMonitor":
			if !refs.FollowDomainServer && refs.ServerID == "" && inputString(config, "host") != "" {
				record, err := EnsureServer(tx, "", inputString(config, "host"), 22)
				if err != nil {
					return err
				}
				refs.ServerID = record.Id
			}
			if refs.DomainID == "" {
				name := inputString(config, "domain")
				if name == "" && net.ParseIP(inputString(config, "host")) == nil {
					name = inputString(config, "host")
				}
				if name != "" {
					record, err := ensureDomain(tx, name, refs.ServerID)
					if err != nil {
						return err
					}
					refs.DomainID = record.Id
				}
			}
		case "bizUpload":
			if inputString(config, "source") == "form" {
				record, err := ImportCertificate(tx, inputString(config, "certificate"), inputString(config, "privateKey"), "")
				if err != nil {
					return err
				}
				refs.CertificateID = record.Id
				config["source"] = "record"
				config["certificate"] = ""
				config["privateKey"] = ""
			}
			if inputString(config, "source") == "record" && refs.CertificateID == "" {
				return fmt.Errorf("请选择证书记录")
			}
		case "bizDeploy":
		default:
			return nil
		}
		config["_assetRefs"] = refs
		resolved, err := ResolveWorkflowInputs(ctx, tx, nodeType, config)
		if err == nil {
			config = resolved
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	delete(config, "_assetSnapshot")
	delete(config, "_resolvedCertificateId")
	return config, nil
}

// ResolveSSHServer 在使用 SSH 授权时读取服务器的当前地址，授权信息仍由原记录提供。
func ResolveSSHServer(pb core.App, input map[string]any) (map[string]any, error) {
	config, err := cloneInput(input)
	if err != nil {
		return nil, err
	}
	if id := inputString(config, "serverRef"); id != "" {
		record, err := findAsset(pb, CollectionNameServers, id)
		if err != nil {
			return nil, err
		}
		port := record.GetInt("sshPort")
		if port == 0 {
			port = 22
		}
		config["host"] = record.GetString("host")
		config["port"] = port
	}
	return config, nil
}

func sshAssetRequestHook(e *core.RecordRequestEvent) error {
	if e.Record.GetString("provider") != "ssh" {
		return e.Next()
	}
	config := map[string]any{}
	if err := secretstore.DecodeJSON(e.App, e.Record, "config", &config); err != nil {
		return err
	}
	if inputString(config, "host") == "" && inputString(config, "serverRef") == "" {
		return e.Next()
	}
	if inputString(config, "serverRef") == "" {
		port := 22
		if number, ok := config["port"].(float64); ok && number != 0 {
			port = int(number)
		}
		var server *core.Record
		if err := e.App.RunInTransaction(func(tx core.App) error {
			var err error
			server, err = EnsureServer(tx, e.Record.GetString("name"), inputString(config, "host"), port)
			return err
		}); err != nil {
			return e.BadRequestError(err.Error(), nil)
		}
		config["serverRef"] = server.Id
	}
	resolved, err := ResolveSSHServer(e.App, config)
	if err != nil {
		return e.BadRequestError(err.Error(), nil)
	}
	e.Record.Set("config", resolved)
	return e.Next()
}

// ResolveWorkflowInputs 每次执行节点时读取最新资产，并保存不含密钥的快照用于跳过判断。
func ResolveWorkflowInputs(ctx context.Context, pb core.App, nodeType string, input map[string]any) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config, err := cloneInput(input)
	if err != nil {
		return nil, err
	}
	delete(config, "_resolvedCertificateId")
	delete(config, "_assetSnapshot")
	refs, err := decodeAssetRefs(config)
	if err != nil {
		return nil, err
	}
	snapshot := map[string]any{}
	if nodeType == "bizApply" && len(refs.Domains) > 0 {
		names := []string{}
		seen := map[string]bool{}
		for _, binding := range refs.Domains {
			record, err := findAsset(pb, CollectionNameDomains, binding.ID)
			if err != nil {
				return nil, err
			}
			name := record.GetString("domain")
			if binding.Wildcard {
				name = "*." + name
			}
			if !seen[name] {
				names = append(names, name)
				seen[name] = true
			}
		}
		if inputString(config, "challengeType") == "http-01" {
			for _, name := range names {
				if strings.HasPrefix(name, "*.") {
					return nil, fmt.Errorf("HTTP-01 不支持通配符域名")
				}
			}
		}
		config["domains"] = strings.Join(names, ";")
		snapshot["domains"] = config["domains"]
	}
	if nodeType == "bizMonitor" {
		serverID := refs.ServerID
		if refs.DomainID != "" {
			record, err := findAsset(pb, CollectionNameDomains, refs.DomainID)
			if err != nil {
				return nil, err
			}
			config["domain"] = record.GetString("domain")
			snapshot["domain"] = config["domain"]
			if refs.FollowDomainServer {
				serverID = record.GetString("serverRef")
			}
		}
		if refs.FollowDomainServer && (refs.DomainID == "" || serverID == "") {
			return nil, fmt.Errorf("监控域名未关联服务器，请为域名绑定服务器或在节点中指定监控地址")
		}
		if serverID != "" {
			record, err := findAsset(pb, CollectionNameServers, serverID)
			if err != nil {
				return nil, err
			}
			config["host"] = record.GetString("host")
			snapshot["host"] = config["host"]
		}
	}
	if (nodeType == "bizUpload" || nodeType == "bizDeploy") && refs.CertificateID != "" {
		record, err := CertificateReference(pb, refs.CertificateID)
		if err != nil {
			return nil, err
		}
		if record.GetBool("isRevoked") {
			return nil, fmt.Errorf("所选证书已吊销，请重新选择")
		}
		if record.GetString("privateKey") == "" {
			return nil, fmt.Errorf("所选证书缺少私钥，无法用于部署")
		}
		config["_resolvedCertificateId"] = record.Id
		snapshot["certificateId"] = record.Id
		snapshot["certificateUpdated"] = record.GetString("updated")
	}
	if accessID := inputString(config, "providerAccessId"); accessID != "" {
		access, err := findAsset(pb, "access", accessID)
		if err != nil {
			return nil, err
		}
		if !access.GetDateTime("deleted").IsZero() {
			return nil, fmt.Errorf("授权记录已删除")
		}
		if nodeType == "bizDeploy" || access.GetString("provider") == "ssh" {
			snapshot["accessUpdated"] = access.GetString("updated")
		}
		if access.GetString("provider") == "ssh" {
			accessConfig := map[string]any{}
			if err := secretstore.DecodeJSON(pb, access, "config", &accessConfig); err != nil {
				return nil, err
			}
			resolved, err := ResolveSSHServer(pb, accessConfig)
			if err != nil {
				return nil, err
			}
			snapshot["sshHost"] = resolved["host"]
			snapshot["sshPort"] = fmt.Sprint(resolved["port"])
		}
	}
	if len(snapshot) > 0 {
		config["_assetSnapshot"] = snapshot
	}
	return config, nil
}
