package dispatcher

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/certimate-go/certimate/internal/app"
	"github.com/certimate-go/certimate/internal/domain"
	"github.com/certimate-go/certimate/internal/repository"
	_ "github.com/certimate-go/certimate/migrations"
	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
)

type waitingRunRepo struct {
	workflowRunRepository
	entered chan struct{}
	exited  chan struct{}
}

func TestTerminalWriteRetriesWithoutExecutingWorkflowAgain(t *testing.T) {
	ctx := context.Background()
	pb := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer pb.ResetBootstrapState()
	if err := pb.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	launcher := app.GetApp().(*pocketbase.PocketBase)
	previousApp := launcher.App
	launcher.App = pb
	defer func() { launcher.App = previousApp }()

	wd := newWorkflowDispatcher().(*workflowDispatcher)
	if err := wd.Bootup(ctx); err != nil {
		t.Fatal(err)
	}
	defer wd.Shutdown(ctx)
	workflow, err := repository.NewWorkflowRepository().Save(ctx, &domain.Workflow{Name: "retry final state"})
	if err != nil {
		t.Fatal(err)
	}
	runRepo := repository.NewWorkflowRunRepository()
	run, err := runRepo.SaveWithCascading(ctx, &domain.WorkflowRun{
		WorkflowId: workflow.Id, Status: domain.WorkflowRunStatusTypePending, Trigger: domain.WorkflowTriggerTypeManual, StartedAt: time.Now(),
		Graph: &domain.WorkflowGraph{Nodes: []*domain.WorkflowNode{
			{Id: "start", Type: domain.WorkflowNodeTypeStart, Data: domain.WorkflowNodeData{Config: domain.WorkflowNodeConfig{"trigger": "manual"}}},
			{Id: "end", Type: domain.WorkflowNodeTypeEnd},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var processingWrites, terminalWrites atomic.Int32
	pb.OnRecordUpdate("workflow_run").BindFunc(func(e *core.RecordEvent) error {
		switch e.Record.GetString("status") {
		case "processing":
			processingWrites.Add(1)
		case "succeeded":
			if terminalWrites.Add(1) == 1 {
				return errors.New("temporary write failure")
			}
		}
		return e.Next()
	})
	if err := wd.Start(ctx, run.Id); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		stored, err := runRepo.GetById(ctx, run.Id)
		if err != nil {
			t.Fatal(err)
		}
		if stored.Status == domain.WorkflowRunStatusTypeSucceeded && len(wd.GetStatistics().ProcessingRunIds) == 0 && !wd.IsRunBusy(run.Id) {
			latest, err := repository.NewWorkflowRepository().GetById(ctx, workflow.Id)
			if err != nil || latest.LastRunStatus != domain.WorkflowRunStatusTypeSucceeded || stored.EndedAt.IsZero() {
				t.Fatalf("terminal state did not cascade: %v", err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("run stayed in %s after terminal write failure", stored.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if processingWrites.Load() != 1 || terminalWrites.Load() != 2 {
		t.Fatalf("unexpected write counts: processing=%d terminal=%d", processingWrites.Load(), terminalWrites.Load())
	}
}

func (r waitingRunRepo) GetById(ctx context.Context, id string) (*domain.WorkflowRun, error) {
	if ctx.Done() != nil {
		close(r.entered)
		<-ctx.Done()
		close(r.exited)
		return nil, ctx.Err()
	}
	return &domain.WorkflowRun{Meta: domain.Meta{Id: id}, WorkflowId: "workflow", Status: domain.WorkflowRunStatusTypePending}, nil
}
func TestConcurrentDispatchClaimsQueuedRunOnce(t *testing.T) {
	r := waitingRunRepo{entered: make(chan struct{}), exited: make(chan struct{})}
	wd := &workflowDispatcher{booted: true, concurrency: 4, pendingRunQueue: []string{"run"}, processingTasks: map[string]*taskInfo{}, workflowRunRepo: r, syslog: slog.New(slog.NewTextHandler(io.Discard, nil))}
	wd.lifecycle, wd.stopRetries = context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() { defer wg.Done(); wd.tryNextAsync() }()
	}
	wg.Wait()
	select {
	case <-r.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not start")
	}
	stats := wd.GetStatistics()
	if len(stats.ProcessingRunIds) != 1 || len(stats.PendingRunIds) != 0 || !wd.IsRunBusy("run") {
		t.Fatalf("unexpected dispatch state: %+v", stats)
	}
	if err := wd.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.exited:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not stop")
	}
}
