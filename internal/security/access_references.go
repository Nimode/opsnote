package security

import (
	"fmt"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"sort"
	"strings"
)

type AccessReference struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

func accessIDs(value any, depth int, ids map[string]bool) error {
	if depth > 64 {
		return fmt.Errorf("配置嵌套层级过深")
	}
	switch value := value.(type) {
	case map[string]any:
		for key, child := range value {
			if strings.HasSuffix(strings.ToLower(key), "accessid") || strings.EqualFold(key, "accessRef") {
				if id, ok := child.(string); ok && id != "" {
					ids[id] = true
				}
			}
			if err := accessIDs(child, depth+1, ids); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range value {
			if err := accessIDs(child, depth+1, ids); err != nil {
				return err
			}
		}
	}
	return nil
}
func recordAccessIDs(pb core.App, record *core.Record, field string) (map[string]bool, error) {
	var config any
	if err := DecodeJSON(pb, record, field, &config); err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	err := accessIDs(config, 0, ids)
	return ids, err
}
func FindAccessReferences(pb core.App, id string) ([]AccessReference, error) {
	references := []AccessReference{}
	for _, source := range []struct{ collection, kind, field, name, filter string }{
		{"workflow", "工作流", "graphDraft", "name", ""}, {"workflow", "工作流", "graphContent", "name", ""},
		{"workflow_run", "运行任务", "graph", "id", "status='pending' || status='processing'"},
		{"settings", "设置", "content", "name", ""},
	} {
		records, err := pb.FindRecordsByFilter(source.collection, source.filter, "id", 0, 0)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			ids, err := recordAccessIDs(pb, record, source.field)
			if err != nil {
				return nil, err
			}
			if ids[id] {
				location := map[string]string{"graphDraft": "草稿", "graphContent": "已发布", "graph": "正在执行", "content": "配置"}[source.field]
				references = append(references, AccessReference{Kind: source.kind, ID: record.Id, Name: record.GetString(source.name), Location: location})
			}
		}
	}
	return references, nil
}
func bindAccessProtection(pb core.App) {
	guard := func(e *core.RecordEvent) error {
		references, err := FindAccessReferences(e.App, e.Record.Id)
		if err != nil {
			return err
		}
		if len(references) > 0 {
			names := []string{}
			for i, ref := range references {
				if i == 5 {
					break
				}
				names = append(names, ref.Kind+"「"+ref.Name+"」"+ref.Location)
			}
			return router.NewBadRequestError(fmt.Sprintf("授权仍被 %d 处引用：%s。请先解除关联后再删除。", len(references), strings.Join(names, "、")), nil)
		}
		return e.Next()
	}
	pb.OnRecordUpdate("access").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.Original().GetDateTime("deleted").IsZero() && !e.Record.GetDateTime("deleted").IsZero() {
			return guard(e)
		}
		return e.Next()
	})
	pb.OnRecordDelete("access").BindFunc(guard)
	validateWorkflow := func(e *core.RecordEvent) error {
		for _, field := range []string{"graphDraft", "graphContent"} {
			if !e.Record.IsNew() && e.Record.GetString(field) == e.Record.Original().GetString(field) {
				continue
			}
			ids, err := recordAccessIDs(e.App, e.Record, field)
			if err != nil {
				return err
			}
			ordered := []string{}
			for id := range ids {
				ordered = append(ordered, id)
			}
			sort.Strings(ordered)
			for _, id := range ordered {
				access, err := e.App.FindRecordById("access", id)
				if err != nil || !access.GetDateTime("deleted").IsZero() {
					return router.NewBadRequestError("工作流引用的授权不存在或已删除，请重新选择授权", nil)
				}
			}
		}
		return e.Next()
	}
	pb.OnRecordCreate("workflow").BindFunc(validateWorkflow)
	pb.OnRecordUpdate("workflow").BindFunc(validateWorkflow)
}
