package domain

import "testing"

func TestVerifyRejectsInvalidNestedBranchCondition(t *testing.T) {
	branch := &WorkflowNode{Id: "branch", Type: WorkflowNodeTypeBranchBlock, Data: WorkflowNodeData{Config: WorkflowNodeConfig{"expression": map[string]any{"type": "invalid-expression"}}}}
	g := &WorkflowGraph{Nodes: []*WorkflowNode{{Id: "start", Type: WorkflowNodeTypeStart}, {Id: "condition", Type: WorkflowNodeTypeCondition, Blocks: []*WorkflowNode{branch}}, {Id: "end", Type: WorkflowNodeTypeEnd}}}
	if err := g.Verify(); err == nil {
		t.Fatal("invalid nested condition passed preflight")
	}
	branch.Data.Config = nil
	if err := g.Verify(); err != nil {
		t.Fatal("unconditional branch rejected", err)
	}
}
