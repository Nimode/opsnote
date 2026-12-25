package workflow

import (
	"time"

	"github.com/certimate-go/certimate/internal/domain"
	"github.com/certimate-go/certimate/internal/workflow/dispatcher"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
)

func registerRunLifecycle(pb core.App) {
	registerRunLifecycleWithGuard(pb, func(runID string) bool {
		return dispatcher.GetSingletonDispatcher().IsRunBusy(runID)
	})
}

func registerRunLifecycleWithGuard(pb core.App, isRunBusy func(string) bool) {
	normalize := func(e *core.RecordEvent) error {
		original := e.Record.Original()
		if !e.Record.IsNew() {
			current, err := e.App.FindRecordById("workflow_run", e.Record.Id)
			if err != nil {
				return err
			}
			original = current
		}
		// 取消后不再接受执行线程迟到的成功或失败状态。
		if original.GetString("status") == "canceled" {
			e.Record.Set("status", "canceled")
			e.Record.Set("error", original.GetString("error"))
			if !original.GetDateTime("endedAt").IsZero() {
				e.Record.Set("endedAt", original.Get("endedAt"))
			}
		}
		switch e.Record.GetString("status") {
		case "succeeded", "failed", "canceled":
			if e.Record.GetDateTime("endedAt").IsZero() {
				e.Record.Set("endedAt", time.Now())
			}
		}
		return e.Next()
	}
	pb.OnRecordCreate("workflow_run").BindFunc(normalize)
	pb.OnRecordUpdate("workflow_run").BindFunc(normalize)
	pb.OnRecordDelete(domain.CollectionNameWorkflowRun).BindFunc(func(e *core.RecordEvent) error {
		record, err := e.App.FindRecordById(domain.CollectionNameWorkflowRun, e.Record.Id)
		if err != nil {
			return err
		}
		switch domain.WorkflowRunStatusType(record.GetString("status")) {
		case domain.WorkflowRunStatusTypePending, domain.WorkflowRunStatusTypeProcessing:
			return router.NewBadRequestError("待执行或运行中的记录不能删除，请先取消运行。", nil)
		}
		if isRunBusy != nil && isRunBusy(record.Id) {
			return router.NewBadRequestError("运行任务正在回滚或保存日志，请稍后再删除。", nil)
		}
		return e.Next()
	})
}
