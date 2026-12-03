// Package recurrence implements the scheduling math for repeating tasks:
// interval-based ("every N days after completion") and calendar-based
// (5-field cron) recurrences.
package recurrence

import (
	"fmt"
	"time"

	"github.com/robfig/cron/v3"

	"huistaak/internal/model"
)

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// ParseCron validates a 5-field cron expression (minute hour dom month dow).
func ParseCron(spec string) (cron.Schedule, error) {
	sched, err := parser.Parse(spec)
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression %q: %w", spec, err)
	}
	return sched, nil
}

// NextCron returns the next occurrence of a cron expression after from (UTC).
func NextCron(spec string, from time.Time, loc *time.Location) (time.Time, error) {
	sched, err := ParseCron(spec)
	if err != nil {
		return time.Time{}, err
	}
	next := sched.Next(from.In(loc))
	if next.IsZero() {
		return time.Time{}, fmt.Errorf("cron expression %q has no next occurrence", spec)
	}
	return next.UTC(), nil
}

// NextIntervalDue computes the next due date for an interval recurrence.
func NextIntervalDue(from time.Time, value int, unit string) time.Time {
	t := from
	if model.IntervalUnit(unit) == model.UnitMonth {
		for i := 0; i < value; i++ {
			t = addMonthClamped(t)
		}
		return t
	}
	for i := 0; i < value; i++ {
		switch model.IntervalUnit(unit) {
		case model.UnitHour:
			t = t.Add(time.Hour)
		case model.UnitDay:
			t = t.AddDate(0, 0, 1)
		case model.UnitWeek:
			t = t.AddDate(0, 0, 7)
		default:
			t = t.AddDate(0, 0, 1)
		}
	}
	return t
}

// addMonthClamped adds one calendar month, clamping to the last day of the
// target month when the source day overflows (Jan 31 -> Feb 28).
func addMonthClamped(t time.Time) time.Time {
	year, month, day := t.Date()
	lastDay := time.Date(year, month+2, 0, 0, 0, 0, 0, t.Location()).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(year, month+1, day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}
