package scheduler

import (
	"context"
	"log"
	"time"

	"huistaak/internal/model"
	"huistaak/internal/store"
)

type Ticker struct {
	Store *store.Store
}

// Tick walks all active calendar-recurring tasks and makes sure each has its
// next occurrence materialized. Safe to call repeatedly (idempotent).
func (t *Ticker) Tick(ctx context.Context, now time.Time) error {
	tasks, err := t.Store.ListTasks(ctx, now)
	if err != nil {
		return err
	}
	for _, task := range tasks {
		if !task.Active || task.Type != model.TaskRecurring || task.RecurrenceType == nil ||
			*task.RecurrenceType != model.RecurrenceCalendar || task.Cron == nil {
			continue
		}
		if err := t.Store.EnsureCalendarInstance(ctx, task.ID, *task.Cron, now); err != nil {
			log.Printf("scheduler: task %d (%s): %v", task.ID, task.Title, err)
		}
	}
	return nil
}

// Run ticks immediately, then every interval until the context is cancelled.
func (t *Ticker) Run(ctx context.Context, interval time.Duration) {
	if err := t.Tick(ctx, time.Now()); err != nil {
		log.Printf("scheduler: initial tick: %v", err)
	}
	go func() {
		tk := time.NewTicker(interval)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
				if err := t.Tick(ctx, time.Now()); err != nil {
					log.Printf("scheduler: tick: %v", err)
				}
			}
		}
	}()
}
