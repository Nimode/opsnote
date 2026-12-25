package domain

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/certimate-go/certimate/internal/domain/expr"
)

var workflowNodeIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,31}$`)

// verifyStructure 检查全图身份和嵌套，避免执行器静默忽略不支持的子节点。
func verifyStructure(nodes []*WorkflowNode, parent WorkflowNodeType, depth int, ids map[string]*WorkflowNode) error {
	if depth > 64 {
		return fmt.Errorf("工作流嵌套不能超过 64 层")
	}
	for i, n := range nodes {
		if n == nil {
			return fmt.Errorf("工作流包含空节点")
		}
		if !workflowNodeIDPattern.MatchString(n.Id) {
			return fmt.Errorf("节点 ID %q 无效，应为 1–32 位字母、数字、下划线或连字符，且以字母或数字开头", n.Id)
		}
		if _, ok := ids[n.Id]; ok {
			return fmt.Errorf("节点 ID %q 重复", n.Id)
		}
		ids[n.Id] = n
		if len(ids) > 10000 {
			return fmt.Errorf("工作流节点不能超过 10000 个")
		}
		switch n.Type {
		case WorkflowNodeTypeStart:
			if parent != "" || i != 0 || n.Data.Disabled {
				return fmt.Errorf("节点 %q：开始节点只能位于工作流首位且必须启用", n.Id)
			}
		case WorkflowNodeTypeEnd:
			if i != len(nodes)-1 || n.Data.Disabled {
				return fmt.Errorf("节点 %q：结束节点必须位于当前执行路径末尾且启用", n.Id)
			}
		case WorkflowNodeTypeCondition:
			if len(n.Blocks) == 0 {
				return fmt.Errorf("节点 %q：条件节点至少需要一个条件分支", n.Id)
			}
		case WorkflowNodeTypeTryCatch:
			if len(n.Blocks) < 2 || n.Blocks[0] == nil || n.Blocks[0].Type != WorkflowNodeTypeTryBlock {
				return fmt.Errorf("节点 %q：TryCatch 必须包含一个首位 Try 分支及至少一个 Catch 分支", n.Id)
			}
		case WorkflowNodeTypeBranchBlock:
			if parent != WorkflowNodeTypeCondition {
				return fmt.Errorf("节点 %q：条件分支只能属于条件节点", n.Id)
			}
		case WorkflowNodeTypeTryBlock:
			if parent != WorkflowNodeTypeTryCatch || i != 0 {
				return fmt.Errorf("节点 %q：Try 分支只能位于 TryCatch 首位", n.Id)
			}
		case WorkflowNodeTypeCatchBlock:
			if parent != WorkflowNodeTypeTryCatch || i == 0 {
				return fmt.Errorf("节点 %q：Catch 分支必须位于 Try 分支之后", n.Id)
			}
		case WorkflowNodeTypeDelay, WorkflowNodeTypeBizApply, WorkflowNodeTypeBizUpload, WorkflowNodeTypeBizMonitor, WorkflowNodeTypeBizDeploy, WorkflowNodeTypeBizNotify:
		default:
			return fmt.Errorf("节点 %q 的类型 %q 未注册", n.Id, n.Type)
		}
		if parent == WorkflowNodeTypeCondition && n.Type != WorkflowNodeTypeBranchBlock {
			return fmt.Errorf("节点 %q：条件节点的子节点必须为条件分支", n.Id)
		}
		if parent == WorkflowNodeTypeTryCatch && n.Type != WorkflowNodeTypeTryBlock && n.Type != WorkflowNodeTypeCatchBlock {
			return fmt.Errorf("节点 %q：TryCatch 的子节点必须为 Try/Catch 分支", n.Id)
		}
		switch n.Type {
		case WorkflowNodeTypeCondition, WorkflowNodeTypeTryCatch, WorkflowNodeTypeBranchBlock, WorkflowNodeTypeTryBlock, WorkflowNodeTypeCatchBlock:
		default:
			if len(n.Blocks) > 0 {
				return fmt.Errorf("节点 %q 不支持子节点", n.Id)
			}
		}
		if err := verifyStructure(n.Blocks, n.Type, depth+1, ids); err != nil {
			return err
		}
	}
	return nil
}

// 每个分支继承父路径的前序节点；分支输出不自动成为其他路径的必有输入。
func verifyInputs(nodes []*WorkflowNode, inherited map[string]*WorkflowNode) error {
	available := maps.Clone(inherited)
	for _, n := range nodes {
		if n.Data.Disabled {
			continue
		}
		if n.Type == WorkflowNodeTypeBranchBlock {
			cfg, err := n.Data.Config.AsBranchBlock()
			if err != nil {
				return fmt.Errorf("节点 %q：%w", n.Id, err)
			}
			if cfg.Expression != nil {
				typ, err := verifyExpression(cfg.Expression, available, 0)
				if err != nil {
					return fmt.Errorf("节点 %q：%w", n.Id, err)
				}
				if typ != expr.Boolean {
					return fmt.Errorf("节点 %q：分支条件必须返回布尔值", n.Id)
				}
			}
		}
		if n.Type == WorkflowNodeTypeBizDeploy {
			cfg := n.Data.Config.AsBizDeploy()
			refs, _ := n.Data.Config["_assetRefs"].(map[string]any)
			if id, ok := refs["certificateId"].(string); !ok || strings.TrimSpace(id) == "" {
				source, ok := available[cfg.CertificateOutputNodeId]
				if !ok || source.Type != WorkflowNodeTypeBizApply && source.Type != WorkflowNodeTypeBizUpload {
					return fmt.Errorf("节点 %q：请选择当前路径中已执行的申请/导入证书节点，或关联证书记录", n.Id)
				}
			}
		}
		if err := verifyInputs(n.Blocks, available); err != nil {
			return err
		}
		available[n.Id] = n
	}
	return nil
}

func verifyExpression(e expr.Expr, available map[string]*WorkflowNode, depth int) (expr.ExprValueType, error) {
	if depth > 64 {
		return "", fmt.Errorf("条件表达式嵌套不能超过 64 层")
	}
	switch e := e.(type) {
	case expr.ConstantExpr:
		switch e.ValueType {
		case expr.Boolean:
			if e.Value != "true" && e.Value != "false" {
				return "", fmt.Errorf("布尔常量必须为 true 或 false")
			}
		case expr.Number:
			if number, err := strconv.ParseFloat(e.Value, 64); err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
				return "", fmt.Errorf("数值常量无效")
			}
		case expr.String:
		default:
			return "", fmt.Errorf("不支持的常量类型 %q", e.ValueType)
		}
		return e.ValueType, nil
	case expr.VariantExpr:
		source, ok := available[e.Selector.Id]
		if !ok {
			return "", fmt.Errorf("变量引用节点 %q 不存在、未启用或不在当前路径的前序节点中", e.Selector.Id)
		}
		if strings.TrimSpace(e.Selector.Name) == "" {
			return "", fmt.Errorf("变量名称不能为空")
		}
		if e.Selector.Type != expr.Boolean && e.Selector.Type != expr.Number && e.Selector.Type != expr.String {
			return "", fmt.Errorf("不支持的变量类型 %q", e.Selector.Type)
		}
		expected := nodeVariableType(source.Type, e.Selector.Name)
		if expected == "" || expected != e.Selector.Type {
			return "", fmt.Errorf("节点 %q 不提供 %q 类型为 %q 的变量", source.Id, e.Selector.Name, e.Selector.Type)
		}
		return e.Selector.Type, nil
	case expr.ComparisonExpr:
		l, err := verifyExpression(e.Left, available, depth+1)
		if err != nil {
			return "", err
		}
		r, err := verifyExpression(e.Right, available, depth+1)
		if err != nil {
			return "", err
		}
		if l != r {
			return "", fmt.Errorf("比较表达式左右类型不一致")
		}
		switch e.Operator {
		case expr.Equal, expr.NotEqual:
		case expr.GreaterThan, expr.GreaterOrEqual, expr.LessThan, expr.LessOrEqual:
			if l == expr.Boolean {
				return "", fmt.Errorf("布尔值不支持大小比较")
			}
		default:
			return "", fmt.Errorf("未知比较操作符 %q", e.Operator)
		}
		return expr.Boolean, nil
	case expr.LogicalExpr:
		if e.Operator != expr.And && e.Operator != expr.Or {
			return "", fmt.Errorf("未知逻辑操作符 %q", e.Operator)
		}
		l, err := verifyExpression(e.Left, available, depth+1)
		if err != nil {
			return "", err
		}
		r, err := verifyExpression(e.Right, available, depth+1)
		if err != nil {
			return "", err
		}
		if l != expr.Boolean || r != expr.Boolean {
			return "", fmt.Errorf("逻辑表达式必须使用布尔值")
		}
		return expr.Boolean, nil
	case expr.NotExpr:
		typ, err := verifyExpression(e.Expr, available, depth+1)
		if err != nil {
			return "", err
		}
		if typ != expr.Boolean {
			return "", fmt.Errorf("取反表达式必须使用布尔值")
		}
		return expr.Boolean, nil
	default:
		return "", fmt.Errorf("不支持的条件表达式")
	}
}

func nodeVariableType(nodeType WorkflowNodeType, name string) expr.ExprValueType {
	if name == "node.id" || name == "node.name" {
		return expr.String
	}
	if name == "node.skipped" && (nodeType == WorkflowNodeTypeBizApply || nodeType == WorkflowNodeTypeBizUpload || nodeType == WorkflowNodeTypeBizDeploy) {
		return expr.Boolean
	}
	if nodeType != WorkflowNodeTypeBizApply && nodeType != WorkflowNodeTypeBizUpload && nodeType != WorkflowNodeTypeBizMonitor {
		return ""
	}
	switch name {
	case "certificate.domain", "certificate.domains", "certificate.commonName", "certificate.subjectAltNames", "certificate.notBefore", "certificate.notAfter":
		return expr.String
	case "certificate.secondsLeft", "certificate.hoursLeft", "certificate.daysLeft":
		return expr.Number
	case "certificate.validity":
		return expr.Boolean
	}
	return ""
}
