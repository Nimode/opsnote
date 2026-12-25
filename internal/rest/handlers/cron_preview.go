package handlers

import (
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/cron"

	"github.com/certimate-go/certimate/internal/app"
	"github.com/certimate-go/certimate/internal/rest/resp"
)

func previewCron(e *core.RequestEvent) error {
	var request struct {
		Expressions []string `json:"expressions"`
		Count       int      `json:"count"`
	}
	if err := e.BindBody(&request); err != nil {
		return e.BadRequestError("Invalid cron preview request", err)
	}
	if request.Count < 1 || request.Count > 5 || len(request.Expressions) > 100 {
		return e.BadRequestError("Request up to 100 cron expressions and 1 to 5 executions per expression", nil)
	}
	after := time.Now().In(app.SchedulerLocation())
	items := make([][]time.Time, len(request.Expressions))
	previews := make(map[string][]time.Time)
	for i, expression := range request.Expressions {
		if err := e.Request.Context().Err(); err != nil {
			return err
		}
		if len(expression) > app.CronExpressionMaxLength {
			continue
		}
		if times, ok := previews[expression]; ok {
			items[i] = times
			continue
		}
		schedule, err := cron.NewSchedule(expression)
		if err == nil {
			items[i] = app.NextCronExecutions(schedule, after, request.Count)
		}
		previews[expression] = items[i]
	}
	return resp.Ok(e, struct {
		Items [][]time.Time `json:"items"`
	}{Items: items})
}
