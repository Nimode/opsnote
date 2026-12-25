package dispatcher

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/samber/lo"

	"github.com/certimate-go/certimate/internal/app"
	"github.com/certimate-go/certimate/internal/domain"
	"github.com/certimate-go/certimate/internal/repository"
	"github.com/certimate-go/certimate/internal/workflow/engine"
	"github.com/certimate-go/certimate/pkg/logging"
	xenv "github.com/certimate-go/certimate/pkg/utils/env"
	"github.com/certimate-go/certimate/pkg/utils/redact"
)

var envMaxWorkers = 1

func init() {
	envMaxWorkers = xenv.GetOrDefaultInt("CERTIMATE_WORKFLOW_MAX_WORKERS", runtime.GOMAXPROCS(0))
	if envMaxWorkers <= 0 {
		envMaxWorkers = max(1, runtime.NumCPU())
	}
}

type WorkflowDispatcher interface {
	GetStatistics() Statistics
	IsRunBusy(runId string) bool

	Bootup(ctx context.Context) error
	Shutdown(ctx context.Context) error
	Start(ctx context.Context, runId string) error
	Cancel(ctx context.Context, runId string) error
}

type Statistics struct {
	Concurrency      int
	PendingRunIds    []string
	ProcessingRunIds []string
}

type workflowDispatcher struct {
	booted      bool
	concurrency int
	lifecycle   context.Context
	stopRetries context.CancelFunc

	taskMtx         sync.RWMutex
	pendingRunQueue []string
	processingTasks map[string]*taskInfo // Key: RunId
	finishingRuns   map[string]bool      // Key: RunId (正在异步重试终态写入的运行)

	workflowRepo    workflowRepository
	workflowRunRepo workflowRunRepository
	workflowLogRepo workflowLogRepository

	syslog *slog.Logger
}

var _ WorkflowDispatcher = (*workflowDispatcher)(nil)

func (wd *workflowDispatcher) GetStatistics() Statistics {
	wd.taskMtx.RLock()
	defer wd.taskMtx.RUnlock()

	stats := Statistics{
		Concurrency:      wd.concurrency,
		PendingRunIds:    make([]string, 0),
		ProcessingRunIds: make([]string, 0),
	}
	for _, pendingRunId := range wd.pendingRunQueue {
		stats.PendingRunIds = append(stats.PendingRunIds, pendingRunId)
	}
	for _, processingRunId := range wd.processingTasks {
		stats.ProcessingRunIds = append(stats.ProcessingRunIds, processingRunId.RunId)
	}

	return stats
}

func (wd *workflowDispatcher) IsRunBusy(runId string) bool {
	wd.taskMtx.RLock()
	defer wd.taskMtx.RUnlock()

	if _, ok := wd.processingTasks[runId]; ok {
		return true
	}
	if wd.finishingRuns[runId] {
		return true
	}
	return slices.Contains(wd.pendingRunQueue, runId)
}

func (wd *workflowDispatcher) Bootup(ctx context.Context) error {
	wd.taskMtx.Lock()
	defer wd.taskMtx.Unlock()

	if wd.booted {
		return fmt.Errorf("could not re-bootup")
	}

	if err := wd.workflowRunRepo.ResetStatusIfHanging(ctx); err != nil {
		return err
	}

	wd.booted = true
	wd.lifecycle, wd.stopRetries = context.WithCancel(context.Background())

	return nil
}

func (wd *workflowDispatcher) Shutdown(ctx context.Context) error {
	wd.taskMtx.Lock()
	defer wd.taskMtx.Unlock()

	if !wd.booted {
		return fmt.Errorf("could not re-shutdown")
	}

	if wd.stopRetries != nil {
		wd.stopRetries()
	}
	for _, task := range wd.processingTasks {
		task.cancel()
	}

	wd.booted = false
	wd.pendingRunQueue = make([]string, 0)
	wd.processingTasks = make(map[string]*taskInfo)
	return nil
}

func (wd *workflowDispatcher) Start(ctx context.Context, runId string) error {
	wd.taskMtx.Lock()
	defer wd.taskMtx.Unlock()

	if !wd.booted {
		return fmt.Errorf("workflow dispatcher is stopped")
	}
	if _, exists := wd.processingTasks[runId]; exists {
		return fmt.Errorf("workflow run %s is already processing", runId)
	}

	for _, pendingRunId := range wd.pendingRunQueue {
		if pendingRunId == runId {
			return fmt.Errorf("workflow run %s is already in the queue", runId)
		}
	}

	wd.pendingRunQueue = append(wd.pendingRunQueue, runId)
	go func() { wd.tryNextAsync() }()

	return nil
}

func (wd *workflowDispatcher) Cancel(ctx context.Context, runId string) error {
	wd.taskMtx.Lock()
	defer wd.taskMtx.Unlock()

	workflowRun, err := wd.workflowRunRepo.GetById(ctx, runId)
	if err != nil {
		return err
	} else if workflowRun.Status != domain.WorkflowRunStatusTypePending && workflowRun.Status != domain.WorkflowRunStatusTypeProcessing {
		return fmt.Errorf("workrun #%s is already completed", workflowRun.Id)
	}

	workflow, err := wd.workflowRepo.GetById(ctx, workflowRun.WorkflowId)
	if err != nil {
		return err
	}

	workflowRun.Status = domain.WorkflowRunStatusTypeCanceled
	workflowRun.EndedAt = time.Now()
	if workflow.LastRunId == workflowRun.Id {
		_, err := wd.workflowRunRepo.SaveWithCascading(ctx, workflowRun)
		if err != nil {
			return err
		}
	} else {
		_, err := wd.workflowRunRepo.Save(ctx, workflowRun)
		if err != nil {
			return err
		}
	}

	if task, exists := wd.processingTasks[runId]; exists {
		task.cancel()

		wd.syslog.Info(fmt.Sprintf("workrun #%s was canceled", task.RunId))
	}

	for i, pendingRunId := range wd.pendingRunQueue {
		if pendingRunId == runId {
			wd.pendingRunQueue = append(wd.pendingRunQueue[:i], wd.pendingRunQueue[i+1:]...)
			break
		}
	}

	go func() { wd.tryNextAsync() }()

	return nil
}

func (wd *workflowDispatcher) tryExecuteAsync(task *taskInfo, queued *domain.WorkflowRun) {
	var workflowRun *domain.WorkflowRun
	var err error
	var runError error
	var runSucceeded bool

	defer func() {
		if r := recover(); r != nil {
			runError = fmt.Errorf("workflow dispatcher panic: %v", r)
			wd.syslog.Error(fmt.Sprintf("workflow dispatcher panic: %v", r), slog.String("workflowId", task.WorkflowId), slog.String("runId", task.RunId))
			slog.Error(fmt.Sprintf("workflow dispatcher panic: %v, stack trace: %s", r, string(debug.Stack())), slog.String("workflowId", task.WorkflowId), slog.String("runId", task.RunId))
		}

		if workflowRun != nil && (runSucceeded || runError != nil) {
			workflowRun.EndedAt = time.Now()
			switch {
			case task.ctx.Err() != nil || errors.Is(runError, context.Canceled) || errors.Is(runError, context.DeadlineExceeded):
				workflowRun.Status = domain.WorkflowRunStatusTypeCanceled
			case runError != nil:
				workflowRun.Status = domain.WorkflowRunStatusTypeFailed
				workflowRun.Error = redact.Text(runError.Error())
			default:
				workflowRun.Status = domain.WorkflowRunStatusTypeSucceeded
			}
			wd.persistTerminalRun(task.lifecycle, workflowRun)
		}

		task.cancel()
		wd.taskMtx.Lock()
		if wd.processingTasks[task.RunId] == task {
			delete(wd.processingTasks, task.RunId)
		}
		wd.taskMtx.Unlock()

		go func() { wd.tryNextAsync() }()
	}()

	// 查询运行实体，并级联更新状态
	if workflowRun, err = wd.workflowRunRepo.GetById(task.ctx, task.RunId); err != nil {
		workflowRun = queued
		runError = fmt.Errorf("failed to read workflow run: %w", err)
		return
	}
	if workflowRun.Status != domain.WorkflowRunStatusTypePending {
		return
	}
	workflowRun.Status = domain.WorkflowRunStatusTypeProcessing
	if _, err := wd.workflowRunRepo.SaveWithCascading(task.ctx, workflowRun); err != nil {
		runError = fmt.Errorf("failed to mark workflow run as processing: %w", err)
		return
	}

	// 查询工作流实体
	workflow, err := wd.workflowRepo.GetById(task.ctx, workflowRun.WorkflowId)
	if err != nil {
		runError = fmt.Errorf("failed to read workflow: %w", err)
		return
	}

	// 初始化工作流引擎
	logsBuf := make(domain.WorkflowLogs, 0)
	we := engine.NewWorkflowEngine()
	we.OnEnd(func(ctx context.Context) error {
		if errmsg := logsBuf.ErrorString(); errmsg == "" {
			runSucceeded = true
		} else {
			runError = errors.New(errmsg)
		}
		return nil
	})
	we.OnError(func(ctx context.Context, err error) error {
		runError = err
		return nil
	})
	we.OnNodeError(func(ctx context.Context, node *engine.Node, err error) error {
		if errors.Is(err, engine.ErrTerminated) || errors.Is(err, engine.ErrBlocksException) {
			return nil
		}

		log := domain.WorkflowLog{}
		log.WorkflowId = task.WorkflowId
		log.RunId = task.RunId
		log.NodeId = node.Id
		log.NodeName = node.Data.Name
		log.TimestampMilli = time.Now().UnixMilli()
		log.Level = int32(slog.LevelError)
		log.Message = err.Error()
		log.CreatedAt = time.Now()
		logsBuf = append(logsBuf, log)

		if _, err := wd.workflowLogRepo.Save(ctx, &log); err != nil {
			wd.syslog.Error(err.Error())
		}

		return nil
	})
	we.OnNodeLogging(func(ctx context.Context, node *engine.Node, record logging.Record) error {
		log := domain.WorkflowLog{}
		log.WorkflowId = task.WorkflowId
		log.RunId = task.RunId
		log.NodeId = node.Id
		log.NodeName = node.Data.Name
		log.TimestampMilli = record.Time.UnixMilli()
		log.Level = int32(record.Level)
		log.Message = redact.Text(record.Message)
		log.Data = record.Data()
		log.CreatedAt = time.Now()
		logsBuf = append(logsBuf, log)

		if _, err := wd.workflowLogRepo.Save(ctx, &log); err != nil {
			wd.syslog.Error(err.Error())
		}

		return nil
	})

	// 执行工作流
	wd.syslog.Info(fmt.Sprintf("workflow #%s's run #%s started", task.WorkflowId, task.RunId))
	we.Invoke(task.ctx, engine.WorkflowExecution{
		WorkflowId:          workflow.Id,
		WorkflowName:        workflow.Name,
		WorkflowDescription: workflow.Description,
		RunId:               workflowRun.Id,
		RunTrigger:          workflowRun.Trigger,
		RunAt:               workflowRun.StartedAt,
		Graph:               workflowRun.Graph,
	})
	wd.syslog.Info(fmt.Sprintf("workflow #%s's run #%s stopped", task.WorkflowId, task.RunId))
}

func (wd *workflowDispatcher) persistTerminalRun(ctx context.Context, run *domain.WorkflowRun) {
	finished := func() bool {
		if ctx.Err() != nil {
			return true
		}
		_, err := wd.workflowRunRepo.SaveWithCascading(ctx, run)
		if err == nil || ctx.Err() != nil || errors.Is(err, sql.ErrNoRows) || domain.IsRecordNotFoundError(err) {
			return true
		}
		wd.syslog.Error("failed to persist workflow run result, will retry", "runId", run.Id, "status", run.Status, "error", err)
		return false
	}
	if finished() {
		return
	}
	wd.taskMtx.Lock()
	if wd.finishingRuns == nil {
		wd.finishingRuns = make(map[string]bool)
	}
	wd.finishingRuns[run.Id] = true
	wd.taskMtx.Unlock()
	// Ghi kết quả mà không chiếm lượt chạy hoặc thực thi lại các nút.
	go func() {
		defer func() {
			wd.taskMtx.Lock()
			delete(wd.finishingRuns, run.Id)
			wd.taskMtx.Unlock()
		}()
		for delay := 100 * time.Millisecond; ; delay = min(2*delay, 30*time.Second) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			if finished() {
				return
			}
		}
	}()
}

func (wd *workflowDispatcher) tryNextAsync() {
	// 选择、移出等待队列和登记执行占用必须在同一把写锁内完成。
	wd.taskMtx.Lock()
	defer wd.taskMtx.Unlock()
	if !wd.booted {
		return
	}

	for _, pendingRunId := range wd.pendingRunQueue {
		workflowRun, err := wd.workflowRunRepo.GetById(context.Background(), pendingRunId)
		if err != nil {
			wd.syslog.Error(fmt.Sprintf("failed to get workrun #%s record", pendingRunId), slog.Any("error", err))
			continue
		}

		var hasSameWorkflowTask bool // 相同 Workflow 的任务同一时间只能有一个 Run 在执行
		for _, processingTask := range wd.processingTasks {
			if processingTask.WorkflowId == workflowRun.WorkflowId {
				hasSameWorkflowTask = true
				break
			}
		}

		if hasSameWorkflowTask {
			wd.syslog.Warn(fmt.Sprintf("workflow #%s's run #%s is pending, because tasks that belonging to the same workflow already exists", workflowRun.WorkflowId, workflowRun.Id))
		} else if len(wd.processingTasks) >= wd.concurrency && wd.concurrency > 0 {
			wd.syslog.Warn(fmt.Sprintf("workflow #%s's run #%s is pending, because the maximum concurrency (limit: %d) has been reached", workflowRun.WorkflowId, workflowRun.Id, wd.concurrency))
		} else {
			ctxRun, ctxCancel := context.WithCancel(context.Background())
			lifecycle := wd.lifecycle
			if lifecycle == nil {
				lifecycle = context.Background()
			}
			task := &taskInfo{WorkflowId: workflowRun.WorkflowId, RunId: workflowRun.Id, ctx: ctxRun, cancel: ctxCancel, lifecycle: lifecycle}
			wd.pendingRunQueue = lo.Filter(wd.pendingRunQueue, func(s string, _ int) bool { return s != pendingRunId })
			wd.processingTasks[pendingRunId] = task
			wd.syslog.Info(fmt.Sprintf("workflow #%s's run #%s is being dispatched ...", task.WorkflowId, task.RunId))
			go wd.tryExecuteAsync(task, workflowRun)
			return
		}
	}

}

func newWorkflowDispatcher() WorkflowDispatcher {
	return &workflowDispatcher{
		concurrency: envMaxWorkers,

		pendingRunQueue: make([]string, 0),
		processingTasks: make(map[string]*taskInfo),
		finishingRuns:   make(map[string]bool),

		workflowRepo:    repository.NewWorkflowRepository(),
		workflowRunRepo: repository.NewWorkflowRunRepository(),
		workflowLogRepo: repository.NewWorkflowLogRepository(),

		syslog: app.GetLogger(),
	}
}
