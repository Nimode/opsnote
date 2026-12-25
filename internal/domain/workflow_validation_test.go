package domain

import (
	"fmt"
	"strings"
	"testing"
)

func graphNode(id string, typ WorkflowNodeType, children ...*WorkflowNode) *WorkflowNode {
	return &WorkflowNode{Id: id, Type: typ, Blocks: children}
}
func validGraph(middle ...*WorkflowNode) *WorkflowGraph {
	return &WorkflowGraph{Nodes: append(append([]*WorkflowNode{graphNode("start", WorkflowNodeTypeStart)}, middle...), graphNode("end", WorkflowNodeTypeEnd))}
}
func deployFrom(id, source string) *WorkflowNode {
	n := graphNode(id, WorkflowNodeTypeBizDeploy)
	n.Data.Config = WorkflowNodeConfig{"certificateOutputNodeId": source}
	return n
}
func branchUsing(id, source string) *WorkflowNode {
	n := graphNode(id, WorkflowNodeTypeBranchBlock)
	n.Data.Config = WorkflowNodeConfig{"expression": map[string]any{"type": "var", "selector": map[string]any{"id": source, "name": "certificate.validity", "type": "boolean"}}}
	return n
}
func TestWorkflowGraphStructureAndReferences(t *testing.T) {
	for _, tc := range []struct {
		name  string
		graph *WorkflowGraph
		valid bool
	}{
		{"simple", validGraph(), true},
		{"nil graph", nil, false},
		{"nil node", validGraph(nil), false},
		{"duplicate IDs", validGraph(graphNode("same", WorkflowNodeTypeDelay), graphNode("same", WorkflowNodeTypeDelay)), false},
		{"nested duplicate IDs", validGraph(graphNode("same", WorkflowNodeTypeDelay), graphNode("condition", WorkflowNodeTypeCondition, graphNode("branch", WorkflowNodeTypeBranchBlock, graphNode("same", WorkflowNodeTypeDelay)))), false},
		{"empty ID", validGraph(graphNode("", WorkflowNodeTypeDelay)), false},
		{"invalid ID", validGraph(graphNode("_bad", WorkflowNodeTypeDelay)), false},
		{"unknown type", validGraph(graphNode("unknown", "unknown")), false},
		{"extra start", validGraph(graphNode("extra", WorkflowNodeTypeStart)), false},
		{"early end", validGraph(graphNode("early", WorkflowNodeTypeEnd)), false},
		{"leaf children", validGraph(graphNode("delay", WorkflowNodeTypeDelay, graphNode("hidden", WorkflowNodeTypeDelay))), false},
		{"orphan branch", validGraph(graphNode("branch", WorkflowNodeTypeBranchBlock)), false},
		{"empty condition", validGraph(graphNode("condition", WorkflowNodeTypeCondition)), false},
		{"wrong condition child", validGraph(graphNode("condition", WorkflowNodeTypeCondition, graphNode("delay", WorkflowNodeTypeDelay))), false},
		{"empty branch", validGraph(graphNode("condition", WorkflowNodeTypeCondition, graphNode("branch", WorkflowNodeTypeBranchBlock))), true},
		{"trycatch missing catch", validGraph(graphNode("guard", WorkflowNodeTypeTryCatch, graphNode("try", WorkflowNodeTypeTryBlock))), false},
		{"trycatch reversed", validGraph(graphNode("guard", WorkflowNodeTypeTryCatch, graphNode("catch", WorkflowNodeTypeCatchBlock), graphNode("try", WorkflowNodeTypeTryBlock))), false},
		{"multiple try", validGraph(graphNode("guard", WorkflowNodeTypeTryCatch, graphNode("try", WorkflowNodeTypeTryBlock), graphNode("try2", WorkflowNodeTypeTryBlock))), false},
		{"valid catch termination", validGraph(graphNode("guard", WorkflowNodeTypeTryCatch, graphNode("try", WorkflowNodeTypeTryBlock), graphNode("catch", WorkflowNodeTypeCatchBlock, graphNode("catchEnd", WorkflowNodeTypeEnd)))), true},
		{"valid certificate source", validGraph(graphNode("source", WorkflowNodeTypeBizUpload), deployFrom("deploy", "source")), true},
		{"missing source", validGraph(deployFrom("deploy", "missing")), false},
		{"future source", validGraph(deployFrom("deploy", "source"), graphNode("source", WorkflowNodeTypeBizUpload)), false},
		{"self reference", validGraph(deployFrom("deploy", "deploy")), false},
		{"wrong output type", validGraph(graphNode("source", WorkflowNodeTypeBizMonitor), deployFrom("deploy", "source")), false},
		{"same branch source", validGraph(graphNode("condition", WorkflowNodeTypeCondition, graphNode("branch", WorkflowNodeTypeBranchBlock, graphNode("source", WorkflowNodeTypeBizUpload), deployFrom("deploy", "source")))), true},
		{"sibling branch source", validGraph(graphNode("condition", WorkflowNodeTypeCondition, graphNode("branch1", WorkflowNodeTypeBranchBlock, graphNode("source", WorkflowNodeTypeBizUpload)), graphNode("branch2", WorkflowNodeTypeBranchBlock, deployFrom("deploy", "source")))), false},
		{"conditional source outside branch", validGraph(graphNode("condition", WorkflowNodeTypeCondition, graphNode("branch", WorkflowNodeTypeBranchBlock, graphNode("source", WorkflowNodeTypeBizUpload))), deployFrom("deploy", "source")), false},
		{"valid variable source", validGraph(graphNode("source", WorkflowNodeTypeBizMonitor), graphNode("condition", WorkflowNodeTypeCondition, branchUsing("branch", "source"))), true},
		{"invalid variable source", validGraph(graphNode("source", WorkflowNodeTypeDelay), graphNode("condition", WorkflowNodeTypeCondition, branchUsing("branch", "source"))), false},
		{"missing variable source", validGraph(graphNode("condition", WorkflowNodeTypeCondition, branchUsing("branch", "missing"))), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.graph.Verify(); (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
	t.Run("disabled source", func(t *testing.T) {
		source := graphNode("source", WorkflowNodeTypeBizUpload)
		source.Data.Disabled = true
		if validGraph(source, deployFrom("deploy", "source")).Verify() == nil {
			t.Fatal("disabled source accepted")
		}
	})
	t.Run("direct certificate binding", func(t *testing.T) {
		deploy := deployFrom("deploy", "")
		deploy.Data.Config["_assetRefs"] = map[string]any{"certificateId": "certificate-record"}
		if err := validGraph(deploy).Verify(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("depth limit", func(t *testing.T) {
		n := graphNode("leaf", WorkflowNodeTypeDelay)
		for i := range 70 {
			n = graphNode(fmt.Sprintf("condition%d", i), WorkflowNodeTypeCondition, graphNode(fmt.Sprintf("branch%d", i), WorkflowNodeTypeBranchBlock, n))
		}
		if err := validGraph(n).Verify(); err == nil || !strings.Contains(err.Error(), "64") {
			t.Fatalf("expected depth error, got %v", err)
		}
	})
}

func TestWorkflowExpressionValidation(t *testing.T) {
	constant := func(value, kind string) map[string]any {
		return map[string]any{"type": "const", "value": value, "valueType": kind}
	}
	variable := func(name, kind string) map[string]any {
		return map[string]any{"type": "var", "selector": map[string]any{"id": "source", "name": name, "type": kind}}
	}
	for _, tc := range []struct {
		name  string
		e     map[string]any
		valid bool
	}{
		{"true", constant("true", "boolean"), true},
		{"false", constant("false", "boolean"), true},
		{"nonboolean root", constant("text", "string"), false},
		{"invalid boolean", constant("yes", "boolean"), false},
		{"unknown operator", map[string]any{"type": "comparison", "operator": "unknown", "left": constant("1", "number"), "right": constant("2", "number")}, false},
		{"mismatched operands", map[string]any{"type": "comparison", "operator": "eq", "left": constant("1", "number"), "right": constant("1", "string")}, false},
		{"nonfinite number", map[string]any{"type": "comparison", "operator": "eq", "left": constant("NaN", "number"), "right": constant("1", "number")}, false},
		{"bad variable name", variable("certificate.missing", "boolean"), false},
		{"bad variable type", variable("certificate.daysLeft", "string"), false},
		{"certificate comparison", map[string]any{"type": "comparison", "operator": "lte", "left": variable("certificate.daysLeft", "number"), "right": constant("30", "number")}, true},
		{"not", map[string]any{"type": "not", "expr": variable("certificate.validity", "boolean")}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			branch := graphNode("branch", WorkflowNodeTypeBranchBlock)
			branch.Data.Config = WorkflowNodeConfig{"expression": tc.e}
			g := validGraph(graphNode("source", WorkflowNodeTypeBizMonitor), graphNode("condition", WorkflowNodeTypeCondition, branch))
			if err := g.Verify(); (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
}
