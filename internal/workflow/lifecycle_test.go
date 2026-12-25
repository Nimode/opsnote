package workflow

import (
	_ "github.com/certimate-go/certimate/migrations"
	"github.com/pocketbase/pocketbase/core"
	"testing"
	"time"
)

func TestCanceledRunPreservesTerminalStateAndRetention(t *testing.T) {
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer pb.ResetBootstrapState()
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	wc, _ := pb.FindCollectionByNameOrId("workflow")
	workflow := core.NewRecord(wc)
	workflow.Set("name", "Lifecycle fixture")
	workflow.Set("trigger", "manual")
	if err := pb.Save(workflow); err != nil {
		t.Fatal(err)
	}
	rc, _ := pb.FindCollectionByNameOrId("workflow_run")
	legacy := core.NewRecord(rc)
	legacy.Set("workflowRef", workflow.Id)
	legacy.Set("status", "canceled")
	legacy.Set("startedAt", time.Now())
	if err := pb.Save(legacy); err != nil {
		t.Fatal(err)
	}
	registerRunLifecycle(pb)
	record := core.NewRecord(rc)
	record.Set("workflowRef", workflow.Id)
	record.Set("status", "processing")
	record.Set("startedAt", time.Now())
	if err := pb.Save(record); err != nil {
		t.Fatal(err)
	}
	late, _ := pb.FindRecordById(rc, record.Id)
	record.Set("status", "canceled")
	if err := pb.Save(record); err != nil {
		t.Fatal(err)
	}
	ended := record.GetString("endedAt")
	if ended == "" {
		t.Fatal("cancellation has no end time")
	}
	late.Set("status", "succeeded")
	late.Set("endedAt", time.Now().Add(time.Minute))
	if err := pb.Save(late); err != nil {
		t.Fatal(err)
	}
	current, _ := pb.FindRecordById(rc, record.Id)
	if current.GetString("status") != "canceled" || current.GetString("endedAt") != ended {
		t.Fatal("late write replaced canceled state or end time")
	}
	var eligible int
	if err := pb.DB().NewQuery("SELECT count(*) FROM workflow_run WHERE datetime(endedAt)<datetime('now','-30 days')").Row(&eligible); err != nil {
		t.Fatal(err)
	}
	if eligible != 0 {
		t.Fatal("new or legacy undated canceled record eligible for cleanup")
	}
}

func TestCannotDeleteCanceledRunWhileBusyCleaningUp(t *testing.T) {
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer pb.ResetBootstrapState()
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	wc, _ := pb.FindCollectionByNameOrId("workflow")
	workflow := core.NewRecord(wc)
	workflow.Set("name", "Busy delete guard")
	workflow.Set("trigger", "manual")
	if err := pb.Save(workflow); err != nil {
		t.Fatal(err)
	}
	rc, _ := pb.FindCollectionByNameOrId("workflow_run")
	record := core.NewRecord(rc)
	record.Set("workflowRef", workflow.Id)
	record.Set("status", "canceled")
	record.Set("startedAt", time.Now())
	record.Set("endedAt", time.Now())
	if err := pb.Save(record); err != nil {
		t.Fatal(err)
	}

	busy := true
	registerRunLifecycleWithGuard(pb, func(id string) bool {
		return busy && id == record.Id
	})

	if err := pb.Delete(record); err == nil {
		t.Fatal("deleted canceled run while rollback/log persistence was still active")
	}
	busy = false
	if err := pb.Delete(record); err != nil {
		t.Fatalf("failed to delete completed canceled run: %v", err)
	}
}
