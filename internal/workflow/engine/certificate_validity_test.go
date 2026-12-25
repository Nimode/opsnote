package engine

import (
	"testing"
	"time"

	"github.com/certimate-go/certimate/internal/domain/expr"
)

func TestCertificateAlertUsesExactThirtyDayWindow(t *testing.T) {
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	const nodeID = "certificate"
	selector := func(key string, valueType expr.ExprValueType) expr.VariantExpr {
		return expr.VariantExpr{Type: expr.VariantExprType, Selector: expr.ExprValueSelector{Id: nodeID, Name: key, Type: valueType}}
	}
	group := func(key, limit string) expr.LogicalExpr {
		return expr.LogicalExpr{
			Type:     expr.LogicalExprType,
			Operator: expr.And,
			Left: expr.ComparisonExpr{
				Type:     expr.ComparisonExprType,
				Operator: expr.Equal,
				Left:     selector(stateVarKeyCertificateValidity, expr.Boolean),
				Right:    expr.ConstantExpr{Type: expr.ConstantExprType, Value: "true", ValueType: expr.Boolean},
			},
			Right: expr.ComparisonExpr{
				Type:     expr.ComparisonExprType,
				Operator: expr.LessOrEqual,
				Left:     selector(key, expr.Number),
				Right:    expr.ConstantExpr{Type: expr.ConstantExprType, Value: limit, ValueType: expr.Number},
			},
		}
	}
	legacy := group(stateVarKeyCertificateDaysLeft, "30")
	for _, tc := range []struct {
		name      string
		remaining time.Duration
		want      bool
	}{
		{"more than thirty days", certificateAlertWindow + 20*time.Hour, false},
		{"just outside", certificateAlertWindow + time.Nanosecond, false},
		{"exactly thirty days", certificateAlertWindow, true},
		{"just inside", certificateAlertWindow - time.Nanosecond, true},
		{"expired", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := &NodeExecutionResult{}
			result.addCertificateValidityVariables(nodeID, now.AddDate(0, -1, 0), now.Add(tc.remaining), now)
			values := map[string]map[string]any{nodeID: {}}
			for _, variable := range result.Variables {
				if variable.Scope == nodeID {
					values[nodeID][variable.Key] = variable.ValueString()
				}
			}
			for _, condition := range []expr.Expr{preciseCertificateAlert(legacy), group(stateVarKeyCertificateSecondsLeft, "2592000")} {
				matched, err := condition.Eval(values)
				if err != nil {
					t.Fatal(err)
				}
				got, err := matched.GetBool()
				if err != nil || got != tc.want {
					t.Errorf("expiry condition: want %v, got %v (%v)", tc.want, got, err)
				}
			}
			if tc.remaining == certificateAlertWindow+20*time.Hour {
				if values[nodeID][stateVarKeyCertificateDaysLeft] != "30" {
					t.Fatal("notification should still display whole days")
				}
				standalone := legacy.Right
				unmodified, err := preciseCertificateAlert(standalone).Eval(values)
				if err != nil {
					t.Fatal(err)
				}
				if got, err := unmodified.GetBool(); err != nil || !got {
					t.Fatalf("standalone whole-day comparison changed: %v (%v)", got, err)
				}
			}
		})
	}
}
