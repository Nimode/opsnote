package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/certimate-go/certimate/internal/domain"
)

func TestBranchConditionsFailClosed(t *testing.T) {
	for _, tc := range []struct {
		name       string
		expression any
		entered    bool
		wantError  string
	}{
		{"unconditional", nil, true, ""},
		{"true", map[string]any{"type": "const", "valueType": "boolean", "value": "true"}, true, ""},
		{"false", map[string]any{"type": "const", "valueType": "boolean", "value": "false"}, false, ""},
		{"unknown expression", map[string]any{"type": "invalid-expression"}, false, "invalid branch expression"},
		{"malformed nested expression", map[string]any{"type": "not", "expr": map[string]any{"type": "unknown"}}, false, "invalid branch expression"},
		{"unserializable", make(chan int), false, "invalid branch expression"},
		{"string result", map[string]any{"type": "const", "valueType": "string", "value": "true"}, false, "must return a boolean"},
		{"invalid boolean", map[string]any{"type": "const", "valueType": "boolean", "value": "invalid"}, false, "must return a boolean"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 未注册的子节点作为执行探针，进入分支时必定返回特定错误。
			node := &Node{Id: "branch", Type: NodeTypeBranchBlock, Data: domain.WorkflowNodeData{Config: domain.WorkflowNodeConfig{"expression": tc.expression}}, Blocks: []*Node{{Id: "probe", Type: "execution-probe"}}}
			ctx := (&NodeExecutionContext{}).SetExecutingNode(node).SetContext(context.Background()).SetEngine(&workflowEngine{}).SetVariablesManager(newVariableManager())
			_, err := newBranchBlockNodeExecutor().Execute(ctx)
			entered := err != nil && strings.Contains(err.Error(), "no executor registered")
			if entered != tc.entered {
				t.Fatalf("entered=%v, error=%v", entered, err)
			}
			if tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("expected %q, got %v", tc.wantError, err)
			}
			if !tc.entered && tc.wantError == "" && err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestEngineRejectsMalformedSnapshotBeforeExecution(t *testing.T) {
	we := &workflowEngine{}
	started := false
	we.OnStart(func(context.Context) error { started = true; return nil })
	graph := &Graph{Nodes: []*Node{{Id: "start", Type: NodeTypeStart}, {Id: "unknown", Type: "unknown"}, {Id: "end", Type: NodeTypeEnd}}}
	if err := we.Invoke(context.Background(), WorkflowExecution{Graph: graph}); err == nil {
		t.Fatal("malformed snapshot accepted")
	}
	if started {
		t.Fatal("execution started before structure validation")
	}
}
