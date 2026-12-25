package repository

import (
	"context"
	"testing"

	"github.com/pocketbase/pocketbase/core"

	_ "github.com/certimate-go/certimate/migrations"
)

func TestResetInterruptedWorkflowRuns(t *testing.T) {
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	t.Cleanup(func() { pb.ResetBootstrapState() })
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	workflows, _ := pb.FindCollectionByNameOrId("workflow")
	runs, _ := pb.FindCollectionByNameOrId("workflow_run")
	type pair struct {
		workflow, run *core.Record
		status        string
	}
	records := []pair{}
	for _, status := range []string{"pending", "processing", "succeeded", "failed", "canceled"} {
		workflow := core.NewRecord(workflows)
		workflow.Set("name", status)
		workflow.Set("lastRunStatus", status)
		if err := pb.Save(workflow); err != nil {
			t.Fatal(err)
		}
		run := core.NewRecord(runs)
		run.Set("workflowRef", workflow.Id)
		run.Set("status", status)
		run.Set("startedAt", "2026-01-01T00:00:00Z")
		if status != "pending" && status != "processing" {
			run.Set("endedAt", "2026-01-02T00:00:00Z")
			run.Set("error", "original")
		}
		if err := pb.Save(run); err != nil {
			t.Fatal(err)
		}
		records = append(records, pair{workflow, run, status})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := resetStatusIfHanging(ctx, pb); err == nil {
		t.Fatal("cancellation ignored")
	}
	if err := resetStatusIfHanging(context.Background(), pb); err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		workflow, _ := pb.FindRecordById(workflows, record.workflow.Id)
		run, _ := pb.FindRecordById(runs, record.run.Id)
		if record.status == "pending" || record.status == "processing" {
			if workflow.GetString("lastRunStatus") != "canceled" || run.GetString("status") != "canceled" || run.GetDateTime("endedAt").IsZero() || run.GetString("error") != "Interrupted by application restart" {
				t.Fatal("interrupted run not finalized", run.Id)
			}
		} else if workflow.GetString("lastRunStatus") != record.status || run.GetString("status") != record.status || run.GetString("error") != "original" || run.GetDateTime("endedAt").Time().Year() != 2026 {
			t.Fatal("finished history changed", run.Id)
		}
	}
}
