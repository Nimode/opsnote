package workflow

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/certimate-go/certimate/internal/domain"
	"github.com/certimate-go/certimate/internal/domain/dtos"
	"github.com/certimate-go/certimate/internal/workflow/dispatcher"
)

type startFixture struct {
	sync.Mutex
	workflows map[string]*domain.Workflow
	runs      map[string]*domain.WorkflowRun
}
type startWorkflows struct {
	workflowRepository
	fixture *startFixture
}

func (r startWorkflows) GetById(_ context.Context, id string) (*domain.Workflow, error) {
	r.fixture.Lock()
	defer r.fixture.Unlock()
	v := *r.fixture.workflows[id]
	return &v, nil
}

type startRuns struct {
	workflowRunRepository
	fixture *startFixture
}

func (r startRuns) SaveWithCascading(_ context.Context, run *domain.WorkflowRun) (*domain.WorkflowRun, error) {
	r.fixture.Lock()
	defer r.fixture.Unlock()
	if run.Id == "" {
		run.Id = fmt.Sprint(len(r.fixture.runs) + 1)
	}
	v := *run
	r.fixture.runs[run.Id] = &v
	w := r.fixture.workflows[run.WorkflowId]
	w.LastRunId = run.Id
	w.LastRunStatus = run.Status
	return run, nil
}

type startDispatcher struct {
	dispatcher.WorkflowDispatcher
	calls atomic.Int32
	fail  atomic.Bool
}

func (d *startDispatcher) Start(context.Context, string) error {
	d.calls.Add(1)
	if d.fail.Load() {
		return errors.New("queue unavailable")
	}
	return nil
}
func newStartFixture() (*startFixture, *startDispatcher, []*WorkflowService) {
	f := &startFixture{workflows: map[string]*domain.Workflow{}, runs: map[string]*domain.WorkflowRun{}}
	for _, id := range []string{"first", "second"} {
		f.workflows[id] = &domain.Workflow{Meta: domain.Meta{Id: id}, HasContent: true, GraphContent: &domain.WorkflowGraph{Nodes: []*domain.WorkflowNode{{Id: "start", Type: domain.WorkflowNodeTypeStart}, {Id: "end", Type: domain.WorkflowNodeTypeEnd}}}}
	}
	d := &startDispatcher{}
	services := []*WorkflowService{}
	for range 3 {
		services = append(services, &WorkflowService{dispatcher: d, workflowRepo: startWorkflows{fixture: f}, workflowRunRepo: startRuns{fixture: f}})
	}
	return f, d, services
}
func TestStartRunDeduplicatesAcrossServicesAndTriggers(t *testing.T) {
	f, d, services := newStartFixture()
	var wg sync.WaitGroup
	var accepted atomic.Int32
	for i := range 30 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			trigger := domain.WorkflowTriggerTypeManual
			if i%2 == 0 {
				trigger = domain.WorkflowTriggerTypeScheduled
			}
			if _, err := services[i%3].StartRun(context.Background(), &dtos.WorkflowStartRunReq{WorkflowId: "first", RunTrigger: trigger}); err == nil {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 || d.calls.Load() != 1 || len(f.runs) != 1 {
		t.Fatalf("accepted=%d enqueued=%d records=%d", accepted.Load(), d.calls.Load(), len(f.runs))
	}
	if _, err := services[1].StartRun(context.Background(), &dtos.WorkflowStartRunReq{WorkflowId: "second"}); err != nil {
		t.Fatal("independent workflow blocked", err)
	}
	f.workflows["first"].LastRunStatus = domain.WorkflowRunStatusTypeCanceled
	if _, err := services[2].StartRun(context.Background(), &dtos.WorkflowStartRunReq{WorkflowId: "first"}); err != nil {
		t.Fatal("canceled workflow cannot restart", err)
	}
}
func TestStartRunQueueFailureAndCanceledRequest(t *testing.T) {
	f, d, services := newStartFixture()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := services[0].StartRun(ctx, &dtos.WorkflowStartRunReq{WorkflowId: "first"}); err == nil || len(f.runs) != 0 {
		t.Fatal("canceled request persisted a run")
	}
	d.fail.Store(true)
	if _, err := services[0].StartRun(context.Background(), &dtos.WorkflowStartRunReq{WorkflowId: "first"}); err == nil {
		t.Fatal("queue error ignored")
	}
	if f.workflows["first"].LastRunStatus != domain.WorkflowRunStatusTypeFailed || f.runs["1"].EndedAt.IsZero() {
		t.Fatal("failed enqueue left workflow busy")
	}
	d.fail.Store(false)
	if _, err := services[1].StartRun(context.Background(), &dtos.WorkflowStartRunReq{WorkflowId: "first"}); err != nil {
		t.Fatal("cannot retry failed enqueue", err)
	}
}

func TestScheduledCallbackRejectsDisabledOrOutdatedWorkflow(t *testing.T) {
	f, d, services := newStartFixture()
	wf := f.workflows["first"]
	wf.Enabled = false
	wf.Trigger = domain.WorkflowTriggerTypeScheduled
	wf.TriggerCron = "0 9 * * *"

	// 已禁用时，禁用前残留的定时回调必须被拦截
	if _, err := services[0].StartRun(context.Background(), &dtos.WorkflowStartRunReq{
		WorkflowId:          "first",
		RunTrigger:          domain.WorkflowTriggerTypeScheduled,
		CheckScheduleActive: true,
		ExpectedTriggerCron: "0 9 * * *",
	}); err == nil || d.calls.Load() != 0 {
		t.Fatalf("disabled workflow accepted stale scheduled callback: err=%v calls=%d", err, d.calls.Load())
	}

	// 手动触发仍可正常运行
	if _, err := services[0].StartRun(context.Background(), &dtos.WorkflowStartRunReq{
		WorkflowId: "first",
		RunTrigger: domain.WorkflowTriggerTypeManual,
	}); err != nil {
		t.Fatalf("manual trigger blocked on disabled workflow: %v", err)
	}

	// 启用后，过期 cron 的回调依然必须被拦截
	wf.LastRunStatus = domain.WorkflowRunStatusTypeSucceeded
	wf.Enabled = true
	wf.TriggerCron = "30 9 * * *"
	if _, err := services[1].StartRun(context.Background(), &dtos.WorkflowStartRunReq{
		WorkflowId:          "first",
		RunTrigger:          domain.WorkflowTriggerTypeScheduled,
		CheckScheduleActive: true,
		ExpectedTriggerCron: "0 9 * * *",
	}); err == nil {
		t.Fatal("outdated cron callback was accepted")
	}

	// 启用且 cron 匹配时正常触发
	if _, err := services[1].StartRun(context.Background(), &dtos.WorkflowStartRunReq{
		WorkflowId:          "first",
		RunTrigger:          domain.WorkflowTriggerTypeScheduled,
		CheckScheduleActive: true,
		ExpectedTriggerCron: "30 9 * * *",
	}); err != nil {
		t.Fatalf("active scheduled workflow rejected: %v", err)
	}
}
