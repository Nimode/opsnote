package security

import (
	"github.com/certimate-go/certimate/internal/domain"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
)

func bindWorkflowValidation(pb core.App) {
	validate := func(e *core.RecordEvent) error {
		if !e.Record.GetBool("hasContent") {
			return e.Next()
		}
		old := e.Record.Original()
		if !e.Record.IsNew() && old.GetBool("hasContent") && old.GetString("graphContent") == e.Record.GetString("graphContent") {
			return e.Next()
		}
		var graph *domain.WorkflowGraph
		if err := DecodeJSON(e.App, e.Record, "graphContent", &graph); err != nil {
			return router.NewBadRequestError("已发布工作流配置无法解析", nil)
		}
		if err := graph.Verify(); err != nil {
			return router.NewBadRequestError("工作流发布失败："+err.Error(), nil)
		}
		return e.Next()
	}
	pb.OnRecordCreate("workflow").BindFunc(validate)
	pb.OnRecordUpdate("workflow").BindFunc(validate)
}
