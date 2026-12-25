package app

import (
	"fmt"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/pocketbase/pocketbase/tools/cron"
)

var schedulerOnce sync.Once

const CronExpressionMaxLength = 1024

const cronSearchYears = 40

func SchedulerLocation() *time.Location {
	return time.Local
}

func GetScheduler() *cron.Cron {
	scheduler := GetApp().Cron()
	schedulerOnce.Do(func() {
		scheduler.Stop()
		scheduler.SetTimezone(SchedulerLocation())
		scheduler.Start()
	})

	return scheduler
}

func NextCronExecutions(schedule *cron.Schedule, after time.Time, count int) []time.Time {
	times := make([]time.Time, 0, count)
	limit := after.AddDate(cronSearchYears, 0, 0)
	for candidate := after.Truncate(time.Minute).Add(time.Minute); len(times) < count && !candidate.After(limit); {
		moment := cron.NewMoment(candidate)
		_, day := schedule.Days[moment.Day]
		_, weekday := schedule.DaysOfWeek[moment.DayOfWeek]
		_, month := schedule.Months[moment.Month]
		if day && weekday && month {
			if schedule.IsDue(moment) {
				times = append(times, candidate)
			}
			candidate = candidate.Add(time.Minute)
			continue
		}

		// Stop sooner at an offset change so missing and repeated local times match real scheduler ticks.
		next := candidate.Add(time.Duration(24*60-moment.Hour*60-moment.Minute) * time.Minute)
		if _, end := candidate.ZoneBounds(); end.After(candidate) && end.Before(next) {
			next = end.Add(time.Minute - time.Nanosecond).Truncate(time.Minute)
		}
		candidate = next
	}
	return times
}

// ValidateCronExpression 校验定时表达式格式及未来 40 年内是否存在可执行时间。
func ValidateCronExpression(expression string) error {
	if len(expression) > CronExpressionMaxLength {
		return fmt.Errorf("定时表达式过长")
	}
	schedule, err := cron.NewSchedule(expression)
	if err != nil {
		return fmt.Errorf("定时表达式无效：%w", err)
	}
	if len(NextCronExecutions(schedule, time.Now().In(SchedulerLocation()), 1)) == 0 {
		return fmt.Errorf("定时表达式在未来 40 年内没有可执行时间")
	}
	return nil
}
