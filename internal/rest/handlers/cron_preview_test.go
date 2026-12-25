package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/certimate-go/certimate/internal/app"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/cron"
	"github.com/pocketbase/pocketbase/tools/router"
)

func TestCronPreviewBatch(t *testing.T) {
	request := httptest.NewRequest("POST", "/api/workflows/cron-preview", strings.NewReader(
		`{"expressions":["0 9 * * *","invalid","0 9 31 2 *","0 9 * * *"],"count":2}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	event := &core.RequestEvent{Event: router.Event{Request: request, Response: recorder}}
	if err := previewCron(event); err != nil {
		t.Fatal(err)
	}
	var response struct {
		Data struct{ Items [][]string }
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	items := response.Data.Items
	if len(items) != 4 || len(items[0]) != 2 || items[1] != nil || items[2] == nil || len(items[2]) != 0 || !slices.Equal(items[0], items[3]) {
		t.Fatalf("unexpected preview items: %s", recorder.Body.String())
	}
}

func TestNextCronExecutions(t *testing.T) {
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name       string
		expression string
		after      time.Time
		want       []string
	}{
		{"daily in server time", "0 9 * * *", time.Date(2026, 12, 1, 9, 0, 0, 0, shanghai),
			[]string{"2026-12-02T09:00:00+08:00", "2026-12-03T09:00:00+08:00"}},
		{"date and weekday must match", "0 9 1 * 1", time.Date(2026, 12, 1, 0, 0, 0, 0, shanghai),
			[]string{"2027-02-01T09:00:00+08:00", "2027-03-01T09:00:00+08:00"}},
		{"missing local time", "30 2 * * *", time.Date(2027, 3, 14, 0, 0, 0, 0, newYork),
			[]string{"2027-03-15T02:30:00-04:00", "2027-03-16T02:30:00-04:00"}},
		{"repeated local time", "30 1 * * *", time.Date(2026, 11, 1, 0, 0, 0, 0, newYork),
			[]string{"2026-11-01T01:30:00-04:00", "2026-11-01T01:30:00-05:00"}},
		{"impossible date", "0 9 31 2 *", time.Date(2026, 12, 1, 0, 0, 0, 0, newYork), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schedule, err := cron.NewSchedule(tc.expression)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, next := range app.NextCronExecutions(schedule, tc.after, 2) {
				got = append(got, next.Format(time.RFC3339))
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
