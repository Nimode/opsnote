package assets

import (
	"fmt"
	"strings"

	secretstore "github.com/certimate-go/certimate/internal/security"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
)

type AssetReference struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

type collectedAssetRefs struct {
	domains map[string]bool
	servers map[string]bool
	certs   map[string]bool
}

func newCollectedAssetRefs() *collectedAssetRefs {
	return &collectedAssetRefs{
		domains: map[string]bool{},
		servers: map[string]bool{},
		certs:   map[string]bool{},
	}
}

func collectAssetRefs(value any, depth int, out *collectedAssetRefs) error {
	if depth > 64 {
		return fmt.Errorf("配置嵌套层级过深")
	}
	switch node := value.(type) {
	case map[string]any:
		if raw, ok := node["_assetRefs"]; ok && raw != nil {
			refs, err := decodeAssetRefs(map[string]any{"_assetRefs": raw})
			if err != nil {
				return err
			}
			for _, binding := range refs.Domains {
				if binding.ID != "" {
					out.domains[binding.ID] = true
				}
			}
			if refs.DomainID != "" {
				out.domains[refs.DomainID] = true
			}
			if refs.ServerID != "" {
				out.servers[refs.ServerID] = true
			}
			if refs.CertificateID != "" {
				out.certs[refs.CertificateID] = true
			}
		}
		for _, child := range node {
			if err := collectAssetRefs(child, depth+1, out); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range node {
			if err := collectAssetRefs(child, depth+1, out); err != nil {
				return err
			}
		}
	}
	return nil
}

func scanWorkflowAssetRefs(pb core.App, match func(*collectedAssetRefs) (bool, error)) ([]AssetReference, error) {
	sources := []struct {
		collection string
		kind       string
		field      string
		nameField  string
		filter     string
		location   string
	}{
		{"workflow", "工作流", "graphDraft", "name", "", "草稿"},
		{"workflow", "工作流", "graphContent", "name", "", "已发布"},
		{"workflow_run", "运行任务", "graph", "id", "status='pending' || status='processing'", "正在执行"},
	}

	references := []AssetReference{}
	for _, src := range sources {
		if _, err := pb.FindCollectionByNameOrId(src.collection); err != nil {
			continue
		}
		records, err := pb.FindRecordsByFilter(src.collection, src.filter, "id", 0, 0)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			var graph any
			if err := secretstore.DecodeJSON(pb, record, src.field, &graph); err != nil {
				return nil, err
			}
			collected := newCollectedAssetRefs()
			if err := collectAssetRefs(graph, 0, collected); err != nil {
				return nil, err
			}
			matched, err := match(collected)
			if err != nil {
				return nil, err
			}
			if matched {
				references = append(references, AssetReference{
					Kind:     src.kind,
					ID:       record.Id,
					Name:     record.GetString(src.nameField),
					Location: src.location,
				})
			}
		}
	}
	return references, nil
}

// FindCertificateReferences 返回当前仍解析到目标证书的工作流或活跃运行引用。
// 已被同工作流节点新签发证书取代的历史证书不再视为活跃引用，可安全清理。
func FindCertificateReferences(pb core.App, certID string) ([]AssetReference, error) {
	return scanWorkflowAssetRefs(pb, func(collected *collectedAssetRefs) (bool, error) {
		for refID := range collected.certs {
			resolved, err := CertificateReference(pb, refID)
			if err == nil && resolved.Id == certID {
				return true, nil
			}
		}
		return false, nil
	})
}

// FindDomainReferences 返回引用指定域名记录的工作流或活跃运行。
func FindDomainReferences(pb core.App, domainID string) ([]AssetReference, error) {
	return scanWorkflowAssetRefs(pb, func(collected *collectedAssetRefs) (bool, error) {
		return collected.domains[domainID], nil
	})
}

// FindServerReferences 返回引用指定服务器记录的 SSH 授权、工作流或活跃运行。
func FindServerReferences(pb core.App, serverID string) ([]AssetReference, error) {
	references := []AssetReference{}
	if _, err := pb.FindCollectionByNameOrId("access"); err == nil {
		accesses, err := pb.FindRecordsByFilter("access", "provider='ssh' && (deleted='' || deleted=null)", "id", 0, 0)
		if err != nil {
			return nil, err
		}
		for _, access := range accesses {
			cfg := map[string]any{}
			if err := secretstore.DecodeJSON(pb, access, "config", &cfg); err != nil {
				return nil, err
			}
			if inputString(cfg, "serverRef") == serverID {
				references = append(references, AssetReference{
					Kind:     "SSH 授权",
					ID:       access.Id,
					Name:     access.GetString("name"),
					Location: "服务器关联",
				})
			}
		}
	}

	wfRefs, err := scanWorkflowAssetRefs(pb, func(collected *collectedAssetRefs) (bool, error) {
		return collected.servers[serverID], nil
	})
	if err != nil {
		return nil, err
	}
	return append(references, wfRefs...), nil
}

func formatReferenceBlockError(label string, references []AssetReference) error {
	names := make([]string, 0, min(len(references), 5))
	for i, ref := range references {
		if i == 5 {
			break
		}
		names = append(names, ref.Kind+"「"+ref.Name+"」"+ref.Location)
	}
	return router.NewBadRequestError(
		fmt.Sprintf("%s仍被 %d 处引用：%s。请先解除关联后再删除。", label, len(references), strings.Join(names, "、")),
		nil,
	)
}

func registerAssetReferenceGuards(pb core.App) {
	guardCert := func(e *core.RecordEvent) error {
		references, err := FindCertificateReferences(e.App, e.Record.Id)
		if err != nil {
			return err
		}
		if len(references) > 0 {
			return formatReferenceBlockError("证书", references)
		}
		return e.Next()
	}
	pb.OnRecordUpdate("certificate").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.Original().GetDateTime("deleted").IsZero() && !e.Record.GetDateTime("deleted").IsZero() {
			return guardCert(e)
		}
		return e.Next()
	})
	pb.OnRecordDelete("certificate").BindFunc(guardCert)

	pb.OnRecordDelete(CollectionNameDomains).BindFunc(func(e *core.RecordEvent) error {
		references, err := FindDomainReferences(e.App, e.Record.Id)
		if err != nil {
			return err
		}
		if len(references) > 0 {
			return formatReferenceBlockError("域名", references)
		}
		return e.Next()
	})

	pb.OnRecordDelete(CollectionNameServers).BindFunc(func(e *core.RecordEvent) error {
		references, err := FindServerReferences(e.App, e.Record.Id)
		if err != nil {
			return err
		}
		if len(references) > 0 {
			return formatReferenceBlockError("服务器", references)
		}
		return e.Next()
	})
}
