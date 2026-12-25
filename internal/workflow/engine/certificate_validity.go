package engine

import (
	"math"
	"strconv"
	"time"

	"github.com/certimate-go/certimate/internal/domain/expr"
)

const certificateAlertWindow = 30 * 24 * time.Hour

func (r *NodeExecutionResult) addCertificateValidityVariables(nodeID string, notBefore, notAfter, now time.Time) {
	var remaining time.Duration
	if !notAfter.IsZero() {
		remaining = notAfter.Sub(now)
	}

	seconds := int64(remaining / time.Second)
	if remaining%time.Second > 0 {
		seconds++
	}
	for _, scope := range []string{"", nodeID} {
		r.AddVariableWithScope(scope, stateVarKeyCertificateNotBefore, notBefore, stateValTypeDateTime)
		r.AddVariableWithScope(scope, stateVarKeyCertificateNotAfter, notAfter, stateValTypeDateTime)
		r.AddVariableWithScope(scope, stateVarKeyCertificateSecondsLeft, seconds, stateValTypeNumber)
		r.AddVariableWithScope(scope, stateVarKeyCertificateHoursLeft, int32(math.Floor(remaining.Hours())), stateValTypeNumber)
		r.AddVariableWithScope(scope, stateVarKeyCertificateDaysLeft, int32(math.Floor(remaining.Hours()/24)), stateValTypeNumber)
		r.AddVariableWithScope(scope, stateVarKeyCertificateValidity, notAfter.After(now), stateValTypeBoolean)
	}
}

// 兼容旧模板中「证书有效且剩余天数不超过 30」的到期判断。
func preciseCertificateAlert(condition expr.Expr) expr.Expr {
	group, ok := condition.(expr.LogicalExpr)
	if !ok || group.Operator != expr.And {
		return condition
	}
	valid, validOK := group.Left.(expr.ComparisonExpr)
	days, daysOK := group.Right.(expr.ComparisonExpr)
	if !validOK || !daysOK || valid.Operator != expr.Equal || days.Operator != expr.LessOrEqual {
		return condition
	}
	validity, validityOK := valid.Left.(expr.VariantExpr)
	validValue, validValueOK := valid.Right.(expr.ConstantExpr)
	remaining, remainingOK := days.Left.(expr.VariantExpr)
	limit, limitOK := days.Right.(expr.ConstantExpr)
	if !validityOK || !validValueOK || !remainingOK || !limitOK ||
		validity.Selector.Name != stateVarKeyCertificateValidity || validValue.ValueType != expr.Boolean || validValue.Value != "true" ||
		remaining.Selector.Name != stateVarKeyCertificateDaysLeft || remaining.Selector.Id != validity.Selector.Id ||
		limit.ValueType != expr.Number || limit.Value != "30" {
		return condition
	}
	remaining.Selector.Name = stateVarKeyCertificateSecondsLeft
	limit.Value = strconv.FormatInt(int64(certificateAlertWindow/time.Second), 10)
	days.Left, days.Right = remaining, limit
	group.Right = days
	return group
}
