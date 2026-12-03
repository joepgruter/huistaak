package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"sort"
	"time"

	"huistaak/internal/model"
	"huistaak/internal/recurrence"
)

type TaskInput struct {
	Title          string
	Description    *string
	Type           model.TaskType
	RecurrenceType *model.RecurrenceType
	IntervalValue  *int
	IntervalUnit   *model.IntervalUnit
	Cron           *string
	AssignMode     string
	AssigneeID     *int64
	CreatedBy      *int64
	DueAt          *time.Time // due date for the first instance; default now
}

// ValidateTaskInput checks the recurrence-specific fields of a task definition.
func ValidateTaskInput(in TaskInput) error {
	if in.Title == "" {
		return fmt.Errorf("title is required")
	}
	switch in.AssignMode {
	case "", model.AssignManual, model.AssignRotate, model.AssignRandom, model.AssignLeast:
	default:
		return fmt.Errorf("invalid assign_mode %q", in.AssignMode)
	}
	switch in.Type {
	case model.TaskSingle:
		if in.RecurrenceType != nil || in.IntervalValue != nil || in.IntervalUnit != nil || (in.Cron != nil && *in.Cron != "") {
			return fmt.Errorf("single tasks cannot have recurrence settings")
		}
	case model.TaskRecurring:
		if in.RecurrenceType == nil {
			return fmt.Errorf("recurring tasks require recurrence_type (interval or calendar)")
		}
		switch *in.RecurrenceType {
		case model.RecurrenceInterval:
			if in.IntervalValue == nil || *in.IntervalValue < 1 {
				return fmt.Errorf("interval tasks require interval_value >= 1")
			}
			if in.IntervalUnit == nil {
				return fmt.Errorf("interval tasks require interval_unit")
			}
			switch *in.IntervalUnit {
			case model.UnitHour, model.UnitDay, model.UnitWeek, model.UnitMonth:
			default:
				return fmt.Errorf("invalid interval_unit %q", *in.IntervalUnit)
			}
		case model.RecurrenceCalendar:
			if in.Cron == nil || *in.Cron == "" {
				return fmt.Errorf("calendar tasks require a 5-field cron expression")
			}
			if _, err := recurrence.ParseCron(*in.Cron); err != nil {
				return err
			}
		default:
			return fmt.Errorf("invalid recurrence_type %q", *in.RecurrenceType)
		}
	default:
		return fmt.Errorf("invalid type %q", in.Type)
	}
	return nil
}

func (s *Store) CreateTask(ctx context.Context, in TaskInput, now time.Time) (*model.Task, error) {
	if err := ValidateTaskInput(in); err != nil {
		return nil, err
	}
	due := now
	if in.DueAt != nil {
		due = in.DueAt.UTC()
	}
	if in.Type == model.TaskRecurring && *in.RecurrenceType == model.RecurrenceCalendar {
		next, err := recurrence.NextCron(*in.Cron, now, time.UTC)
		if err != nil {
			return nil, err
		}
		due = next
	}

	// Automatic assignment only applies without a fixed assignee.
	assignMode := in.AssignMode
	if assignMode == "" {
		assignMode = model.AssignManual
	}
	assignee := in.AssigneeID
	if assignMode != model.AssignManual {
		assignee = nil
	}
	firstAssignee := s.assignForTask(ctx, 0, assignMode, assignee)

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `INSERT INTO tasks
		(title, description, type, recurrence_type, interval_value, interval_unit, cron, assign_mode, assignee_id, active, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		in.Title, derefOrEmpty(in.Description), in.Type,
		recurrenceStr(in.RecurrenceType), intPtrArg(in.IntervalValue), unitStr(in.IntervalUnit),
		cronStr(in.Cron), assignMode, nullableID(assignee), nullableID(in.CreatedBy), dbTime(now))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO task_instances (task_id, due_at, status, assignee_id, created_at) VALUES (?, ?, 'pending', ?, ?)`,
		id, dbTime(due), nullableID(firstAssignee), dbTime(now)); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	details := map[string]any{"title": in.Title, "type": in.Type}
	if in.RecurrenceType != nil {
		details["recurrence_type"] = string(*in.RecurrenceType)
	}
	if in.IntervalValue != nil && in.IntervalUnit != nil {
		details["interval"] = fmt.Sprintf("%d %s", *in.IntervalValue, *in.IntervalUnit)
	}
	if in.Cron != nil && *in.Cron != "" {
		details["cron"] = *in.Cron
	}
	s.audit(ctx, "task", id, "create", details)
	return s.GetTask(ctx, id, now)
}

func recurrenceStr(r *model.RecurrenceType) any {
	if r == nil {
		return nil
	}
	return string(*r)
}

func unitStr(u *model.IntervalUnit) any {
	if u == nil {
		return nil
	}
	return string(*u)
}

func cronStr(c *string) any {
	if c == nil || *c == "" {
		return nil
	}
	return *c
}

func intPtrArg(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullableID(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func derefOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s *Store) GetTask(ctx context.Context, id int64, now time.Time) (*model.Task, error) {
	t, err := scanTask(s.DB.QueryRowContext(ctx, `SELECT
		id, title, description, type, recurrence_type, interval_value, interval_unit, cron, assign_mode, assignee_id, active, created_by, created_at
		FROM tasks WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.hydrateTask(ctx, t, now)
	return t, nil
}

func (s *Store) ListTasks(ctx context.Context, now time.Time) ([]model.Task, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT
		id, title, description, type, recurrence_type, interval_value, interval_unit, cron, assign_mode, assignee_id, active, created_by, created_at
		FROM tasks ORDER BY title COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Task
	var ids []int64
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
		ids = append(ids, t.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	nextByTask, err := s.pendingInstanceByTask(ctx, ids, now)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if inst, ok := nextByTask[out[i].ID]; ok {
			c := inst
			out[i].NextInstance = &c
		}
	}
	return out, nil
}

func (s *Store) hydrateTask(ctx context.Context, t *model.Task, now time.Time) {
	if t.AssigneeID != nil {
		t.Assignee = s.memberByID(ctx, *t.AssigneeID)
	}
	var ids []int64
	ids = append(ids, t.ID)
	nextByTask, err := s.pendingInstanceByTask(ctx, ids, now)
	if err == nil {
		if inst, ok := nextByTask[t.ID]; ok {
			t.NextInstance = &inst
		}
	}
}

func (s *Store) UpdateTask(ctx context.Context, id int64, in TaskInput, now time.Time) (*model.Task, error) {
	t, err := s.GetTask(ctx, id, now)
	if err != nil {
		return nil, err
	}
	if in.Title == "" {
		return nil, fmt.Errorf("title is required")
	}
	wasRecurring := t.Type == model.TaskRecurring
	oldCron := derefOrEmpty(t.Cron)
	oldInterval, oldUnit := 0, ""
	if t.IntervalValue != nil {
		oldInterval = *t.IntervalValue
	}
	if t.IntervalUnit != nil {
		oldUnit = string(*t.IntervalUnit)
	}
	oldAssignMode := t.AssignMode
	oldAssigneeID := t.AssigneeID
	sameAssignee := (oldAssigneeID == nil) == (in.AssigneeID == nil)
	if sameAssignee && oldAssigneeID != nil && *oldAssigneeID != *in.AssigneeID {
		sameAssignee = false
	}

	t.Title = in.Title
	if in.Description != nil {
		t.Description = *in.Description
	}
	t.Type = in.Type
	t.RecurrenceType = in.RecurrenceType
	t.IntervalValue = in.IntervalValue
	t.IntervalUnit = in.IntervalUnit
	t.Cron = in.Cron
	t.AssignMode = in.AssignMode
	if t.AssignMode == "" {
		t.AssignMode = model.AssignManual
	}
	t.AssigneeID = in.AssigneeID
	if t.AssignMode != model.AssignManual {
		// Automatic assignment ignores a fixed assignee.
		t.AssigneeID = nil
	}

	if err := ValidateTaskInput(TaskInput{
		Title: t.Title, Type: t.Type, RecurrenceType: t.RecurrenceType,
		IntervalValue: t.IntervalValue, IntervalUnit: t.IntervalUnit, Cron: t.Cron,
		AssignMode: t.AssignMode,
	}); err != nil {
		return nil, err
	}

	_, err = s.DB.ExecContext(ctx, `UPDATE tasks SET
		title = ?, description = ?, type = ?, recurrence_type = ?, interval_value = ?,
		interval_unit = ?, cron = ?, assign_mode = ?, assignee_id = ? WHERE id = ?`,
		t.Title, t.Description, t.Type, recurrenceStr(t.RecurrenceType), intPtrArg(t.IntervalValue),
		unitStr(t.IntervalUnit), cronStr(t.Cron), t.AssignMode, nullableID(t.AssigneeID), id)
	if err != nil {
		return nil, err
	}

	// Recompute the pending instance when the schedule definition changed.
	recurrenceChanged := false
	if t.Type == model.TaskRecurring && t.RecurrenceType != nil {
		switch *t.RecurrenceType {
		case model.RecurrenceInterval:
			newInterval := 0
			if t.IntervalValue != nil {
				newInterval = *t.IntervalValue
			}
			newUnit := ""
			if t.IntervalUnit != nil {
				newUnit = string(*t.IntervalUnit)
			}
			recurrenceChanged = !wasRecurring || newInterval != oldInterval || newUnit != oldUnit
		case model.RecurrenceCalendar:
			recurrenceChanged = !wasRecurring || derefOrEmpty(t.Cron) != oldCron
		}
	}
	if recurrenceChanged && t.NextInstance != nil {
		newDue := now
		if t.Type == model.TaskRecurring && t.RecurrenceType != nil {
			switch *t.RecurrenceType {
			case model.RecurrenceInterval:
				newDue = recurrence.NextIntervalDue(now, *t.IntervalValue, string(*t.IntervalUnit))
			case model.RecurrenceCalendar:
				newDue, err = recurrence.NextCron(*t.Cron, now, time.UTC)
				if err != nil {
					return nil, err
				}
			}
		}
		if _, err := s.DB.ExecContext(ctx,
			`UPDATE task_instances SET due_at = ? WHERE id = ? AND status = 'pending'`,
			dbTime(newDue), t.NextInstance.ID); err != nil {
			return nil, err
		}
	}
	// Re-assign the pending instance when the assignment changed.
	assignmentChanged := oldAssignMode != t.AssignMode || !sameAssignee
	if assignmentChanged && t.NextInstance != nil {
		var assignee *int64
		if t.AssignMode == model.AssignManual {
			assignee = t.AssigneeID
		} else {
			assignee = s.assignForTask(ctx, id, t.AssignMode, nil)
		}
		if _, err := s.DB.ExecContext(ctx,
			`UPDATE task_instances SET assignee_id = ? WHERE id = ? AND status = 'pending'`,
			nullableID(assignee), t.NextInstance.ID); err != nil {
			return nil, err
		}
	}
	s.audit(ctx, "task", id, "update", map[string]any{"title": t.Title})
	return s.GetTask(ctx, id, now)
}

func (s *Store) DeleteTask(ctx context.Context, id int64) error {
	var title string
	_ = s.DB.QueryRowContext(ctx, `SELECT title FROM tasks WHERE id = ?`, id).Scan(&title)
	res, err := s.DB.ExecContext(ctx, `DELETE FROM tasks WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	s.audit(ctx, "task", id, "delete", map[string]any{"title": title})
	return nil
}

func (s *Store) SetTaskActive(ctx context.Context, id int64, active bool) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE tasks SET active = ? WHERE id = ?`, active, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	action := "deactivate"
	if active {
		action = "activate"
	}
	s.audit(ctx, "task", id, action, nil)
	return nil
}

// ---- assignment ------------------------------------------------------------

// assignForTask picks the member an occurrence is assigned to.
//
//	manual: fixed assignee (may be nil = anyone)
//	rotate: next in line, cycling through members by ID
//	random: random member
//	least:  member who completed this task the fewest times (ties by lowest ID)
//
// taskID may be 0 for a not-yet-inserted task (no history to consider).
func (s *Store) assignForTask(ctx context.Context, taskID int64, mode string, manualAssignee *int64) *int64 {
	if mode == "" || mode == model.AssignManual {
		return manualAssignee
	}
	members, err := s.ListMembers(ctx)
	if err != nil || len(members) == 0 {
		return manualAssignee
	}
	ids := make([]int64, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.ID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	switch mode {
	case model.AssignRandom:
		return &ids[rand.IntN(len(ids))]

	case model.AssignRotate:
		var last sql.NullInt64
		_ = s.DB.QueryRowContext(ctx,
			`SELECT assignee_id FROM task_instances WHERE task_id = ? AND assignee_id IS NOT NULL ORDER BY id DESC LIMIT 1`,
			taskID).Scan(&last)
		if !last.Valid {
			return &ids[0]
		}
		for idx, id := range ids {
			if id == last.Int64 {
				return &ids[(idx+1)%len(ids)]
			}
		}
		return &ids[0]

	case model.AssignLeast:
		counts := make(map[int64]int, len(ids))
		rows, err := s.DB.QueryContext(ctx,
			`SELECT completed_by, COUNT(*) FROM task_instances
			 WHERE task_id = ? AND status = 'done' AND completed_by IS NOT NULL
			 GROUP BY completed_by`, taskID)
		if err == nil {
			for rows.Next() {
				var id int64
				var c int
				if rows.Scan(&id, &c) == nil {
					counts[id] = c
				}
			}
			rows.Close()
		}
		best := ids[0]
		for _, id := range ids[1:] {
			if counts[id] < counts[best] {
				best = id
			}
		}
		return &best
	}
	return manualAssignee
}

// ---- instances -------------------------------------------------------------

func (s *Store) GetInstance(ctx context.Context, id int64, now time.Time) (*model.TaskInstance, error) {
	inst, err := scanInstance(s.DB.QueryRowContext(ctx, `SELECT
		i.id, i.task_id, i.due_at, i.status, i.assignee_id, i.completed_at, i.completed_by, i.created_at, t.title, i.mark_kind, i.mark_points
		FROM task_instances i JOIN tasks t ON t.id = i.task_id WHERE i.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	finalizeInstance(ctx, s, []*model.TaskInstance{inst}, now)
	return inst, nil
}

func (s *Store) ListInstances(ctx context.Context, taskID int64, now time.Time) ([]model.TaskInstance, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT
		i.id, i.task_id, i.due_at, i.status, i.assignee_id, i.completed_at, i.completed_by, i.created_at, t.title, i.mark_kind, i.mark_points
		FROM task_instances i JOIN tasks t ON t.id = i.task_id
		WHERE i.task_id = ? ORDER BY i.due_at DESC, i.id DESC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectInstances(ctx, s, rows, now)
}

// ListOpenInstances returns all pending instances (overdue first), used by the API and HA.
func (s *Store) ListOpenInstances(ctx context.Context, now time.Time) ([]model.TaskInstance, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT
		i.id, i.task_id, i.due_at, i.status, i.assignee_id, i.completed_at, i.completed_by, i.created_at, t.title, i.mark_kind, i.mark_points
		FROM task_instances i JOIN tasks t ON t.id = i.task_id
		WHERE i.status = 'pending' ORDER BY i.due_at ASC, i.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectInstances(ctx, s, rows, now)
}

// CompletionMark records how a task was struck off on the notepad.
type CompletionMark struct {
	Kind   string      // "check" or "strike"
	Points [][]float64 // normalized [x, y, pressure] stroke points
}

// sanitizeMark validates and clamps a completion mark for storage.
func sanitizeMark(mark *CompletionMark) (kind any, points any) {
	if mark == nil {
		return nil, nil
	}
	if mark.Kind != "check" && mark.Kind != "strike" {
		return nil, nil
	}
	kind = mark.Kind
	const maxPoints = 800
	pts := mark.Points
	if len(pts) > maxPoints {
		pts = pts[:maxPoints]
	}
	clean := make([][]float64, 0, len(pts))
	for _, p := range pts {
		if len(p) < 2 {
			continue
		}
		clamp := func(v float64) float64 {
			if v < 0 {
				return 0
			}
			if v > 1 {
				return 1
			}
			return v
		}
		pr := 0.5
		if len(p) > 2 {
			pr = clamp(p[2])
		}
		clean = append(clean, []float64{clamp(p[0]), clamp(p[1]), pr})
	}
	if b, err := json.Marshal(clean); err == nil && len(clean) > 0 {
		points = string(b)
	}
	return kind, points
}

// ListCompletedSince returns instances completed at or after the given time,
// newest first (used by the notepad view).
func (s *Store) ListCompletedSince(ctx context.Context, since, now time.Time) ([]model.TaskInstance, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT
		i.id, i.task_id, i.due_at, i.status, i.assignee_id, i.completed_at, i.completed_by, i.created_at, t.title, i.mark_kind, i.mark_points
		FROM task_instances i JOIN tasks t ON t.id = i.task_id
		WHERE i.status = 'done' AND i.completed_at >= ?
		ORDER BY i.completed_at DESC, i.id DESC`, dbTime(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectInstances(ctx, s, rows, now)
}

// NotepadData is the payload for the notepad view: open occurrences plus
// everything completed today (with their drawn marks).
type NotepadData struct {
	Date string               `json:"date"`
	Open []model.TaskInstance `json:"open"`
	Done []model.TaskInstance `json:"done"`
}

// NotepadView assembles the notepad page data for "now".
func (s *Store) NotepadView(ctx context.Context, now time.Time) (*NotepadData, error) {
	openList, err := s.ListOpenInstances(ctx, now)
	if err != nil {
		return nil, err
	}
	y, m, d := now.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	doneList, err := s.ListCompletedSince(ctx, midnight, now)
	if err != nil {
		return nil, err
	}
	if openList == nil {
		openList = []model.TaskInstance{}
	}
	if doneList == nil {
		doneList = []model.TaskInstance{}
	}
	return &NotepadData{
		Date: now.Format("2006-01-02"),
		Open: openList,
		Done: doneList,
	}, nil
}

// CompleteInstance marks an instance done and schedules the next occurrence
// for interval-recurring tasks.
func (s *Store) CompleteInstance(ctx context.Context, id int64, memberID *int64, mark *CompletionMark, now time.Time) (*model.TaskInstance, error) {
	inst, err := s.GetInstance(ctx, id, now)
	if err != nil {
		return nil, err
	}
	if inst.Status == model.EffectiveDone {
		return inst, nil
	}
	markKind, markPoints := sanitizeMark(mark)
	if _, err := s.DB.ExecContext(ctx,
		`UPDATE task_instances SET status = 'done', completed_at = ?, completed_by = ?, mark_kind = ?, mark_points = ? WHERE id = ?`,
		dbTime(now), nullableID(memberID), markKind, markPoints, id); err != nil {
		return nil, err
	}
	// Interval recurrence: next due = completion + interval.
	var recurrenceType, intervalUnit, assignMode string
	var intervalValue int
	var taskAssignee sql.NullInt64
	err = s.DB.QueryRowContext(ctx, `SELECT recurrence_type, interval_value, interval_unit, assign_mode, assignee_id
		FROM tasks WHERE id = ?`, inst.TaskID).Scan(&recurrenceType, &intervalValue, &intervalUnit, &assignMode, &taskAssignee)
	if err == nil && recurrenceType == string(model.RecurrenceInterval) && intervalValue > 0 {
		next := recurrence.NextIntervalDue(now, intervalValue, intervalUnit)
		nextAssignee := s.assignForTask(ctx, inst.TaskID, assignMode, ptrFromNull(taskAssignee))
		if _, err := s.DB.ExecContext(ctx,
			`INSERT INTO task_instances (task_id, due_at, status, assignee_id, created_at) VALUES (?, ?, 'pending', ?, ?)`,
			inst.TaskID, dbTime(next), nullableID(nextAssignee), dbTime(now)); err != nil {
			return nil, err
		}
		s.audit(ctx, "instance", id, "complete", map[string]any{
			"task_title": inst.TaskTitle, "completed_by": memberID, "next_due_at": next.UTC().Format(dbTimeLayout),
		})
	}
	return s.GetInstance(ctx, id, now)
}

// ReopenInstance sets a completed instance back to pending. If the task is an
// interval recurrence, the follow-up instance generated by the completion is removed.
func (s *Store) ReopenInstance(ctx context.Context, id int64, now time.Time) (*model.TaskInstance, error) {
	inst, err := s.GetInstance(ctx, id, now)
	if err != nil {
		return nil, err
	}
	if inst.Status != model.EffectiveDone {
		return inst, nil
	}
	completedAt := inst.CompletedAt
	var recurrenceType string
	var intervalValue int
	_ = s.DB.QueryRowContext(ctx, `SELECT recurrence_type, interval_value FROM tasks WHERE id = ?`,
		inst.TaskID).Scan(&recurrenceType, &intervalValue)

	if recurrenceType == string(model.RecurrenceInterval) && intervalValue > 0 && completedAt != nil {
		_, _ = s.DB.ExecContext(ctx,
			`DELETE FROM task_instances WHERE task_id = ? AND status = 'pending'
			 AND created_at >= ? AND id != ?`,
			inst.TaskID, dbTime(*completedAt), id)
	}
	if _, err := s.DB.ExecContext(ctx,
		`UPDATE task_instances SET status = 'pending', completed_at = NULL, completed_by = NULL WHERE id = ?`,
		id); err != nil {
		return nil, err
	}
	s.audit(ctx, "instance", id, "reopen", map[string]any{"task_title": inst.TaskTitle})
	return s.GetInstance(ctx, id, now)
}

func ptrFromNull(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	id := v.Int64
	return &id
}

// SetPendingDue overrides the due date of a task's pending instance.
func (s *Store) SetPendingDue(ctx context.Context, taskID int64, due time.Time) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE task_instances SET due_at = ? WHERE task_id = ? AND status = 'pending'`,
		dbTime(due), taskID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.audit(ctx, "instance", taskID, "reschedule", map[string]any{
		"due_at": due.UTC().Format(dbTimeLayout),
	})
	return nil
}

// EnsureCalendarInstance materializes the next occurrence for a calendar task
// if none is pending. Used by the scheduler ticker.
func (s *Store) EnsureCalendarInstance(ctx context.Context, taskID int64, cronSpec string, now time.Time) error {
	var assignMode string
	var taskAssignee sql.NullInt64
	if err := s.DB.QueryRowContext(ctx,
		`SELECT assign_mode, assignee_id FROM tasks WHERE id = ?`, taskID).
		Scan(&assignMode, &taskAssignee); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	var anchor sql.NullString
	err := s.DB.QueryRowContext(ctx,
		`SELECT MAX(due_at) FROM task_instances WHERE task_id = ?`, taskID).Scan(&anchor)
	if err != nil {
		return err
	}
	from := now
	if anchor.Valid {
		if t, err := parseDBTime(anchor.String); err == nil {
			from = t
		}
	}
	if from.Before(now) {
		from = now
	}
	next, err := recurrence.NextCron(cronSpec, from, time.UTC)
	if err != nil {
		return err
	}
	var pendingID int64
	var pendingDue string
	err = s.DB.QueryRowContext(ctx,
		`SELECT id, due_at FROM task_instances WHERE task_id = ? AND status = 'pending' LIMIT 1`,
		taskID).Scan(&pendingID, &pendingDue)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		assignee := s.assignForTask(ctx, taskID, assignMode, ptrFromNull(taskAssignee))
		if _, err = s.DB.ExecContext(ctx,
			`INSERT INTO task_instances (task_id, due_at, status, assignee_id, created_at) VALUES (?, ?, 'pending', ?, ?)`,
			taskID, dbTime(next), nullableID(assignee), dbTime(now)); err != nil {
			return err
		}
		s.audit(ctx, "instance", taskID, "schedule", map[string]any{"due_at": next.UTC().Format(dbTimeLayout)})
		return nil
	case err != nil:
		return err
	default:
		// Keep a future pending occurrence in sync with the schedule, but leave
		// overdue pending instances alone so they stay visible until completed.
		if existing, perr := parseDBTime(pendingDue); perr == nil && !existing.Equal(next) && existing.After(now) {
			if _, uerr := s.DB.ExecContext(ctx,
				`UPDATE task_instances SET due_at = ? WHERE id = ?`, dbTime(next), pendingID); uerr != nil {
				return uerr
			}
			s.audit(ctx, "instance", taskID, "reschedule", map[string]any{"due_at": next.UTC().Format(dbTimeLayout)})
		}
		return nil
	}
}

// ---- scanning helpers ------------------------------------------------------

func scanTask(row interface{ Scan(...any) error }) (*model.Task, error) {
	var t model.Task
	var recurrence, unit, cron sql.NullString
	var interval sql.NullInt64
	var assignee, createdBy sql.NullInt64
	var active int
	var created string
	if err := row.Scan(&t.ID, &t.Title, &t.Description, &t.Type, &recurrence, &interval,
		&unit, &cron, &t.AssignMode, &assignee, &active, &createdBy, &created); err != nil {
		return nil, err
	}
	if t.AssignMode == "" {
		t.AssignMode = model.AssignManual
	}
	if recurrence.Valid {
		rt := model.RecurrenceType(recurrence.String)
		t.RecurrenceType = &rt
	}
	if interval.Valid {
		v := int(interval.Int64)
		t.IntervalValue = &v
	}
	if unit.Valid {
		u := model.IntervalUnit(unit.String)
		t.IntervalUnit = &u
	}
	if cron.Valid {
		c := cron.String
		t.Cron = &c
	}
	if assignee.Valid {
		id := assignee.Int64
		t.AssigneeID = &id
	}
	if createdBy.Valid {
		id := createdBy.Int64
		t.CreatedBy = &id
	}
	t.Active = active == 1
	createdAt, err := parseDBTime(created)
	if err != nil {
		return nil, err
	}
	t.CreatedAt = createdAt
	return &t, nil
}

func scanInstance(row interface{ Scan(...any) error }) (*model.TaskInstance, error) {
	var i model.TaskInstance
	var status, completedAt sql.NullString
	var completedBy, assignee sql.NullInt64
	var markKind, markPoints sql.NullString
	var created, due string
	if err := row.Scan(&i.ID, &i.TaskID, &due, &status, &assignee, &completedAt, &completedBy, &created, &i.TaskTitle, &markKind, &markPoints); err != nil {
		return nil, err
	}
	if markKind.Valid {
		i.MarkKind = markKind.String
	}
	if markPoints.Valid && markPoints.String != "" {
		var pts [][]float64
		if err := json.Unmarshal([]byte(markPoints.String), &pts); err == nil {
			i.MarkPoints = pts
		}
	}
	dueAt, err := parseDBTime(due)
	if err != nil {
		return nil, err
	}
	i.DueAt = dueAt
	createdAt, err := parseDBTime(created)
	if err != nil {
		return nil, err
	}
	i.CreatedAt = createdAt
	if status.Valid && status.String == "done" {
		i.Status = model.EffectiveDone
	} else {
		i.Status = model.EffectivePending
	}
	if assignee.Valid {
		id := assignee.Int64
		i.AssigneeID = &id
	}
	if completedAt.Valid {
		t, err := parseDBTime(completedAt.String)
		if err != nil {
			return nil, err
		}
		i.CompletedAt = &t
	}
	if completedBy.Valid {
		id := completedBy.Int64
		i.CompletedBy = &id
	}
	return &i, nil
}

func collectInstances(ctx context.Context, s *Store, rows *sql.Rows, now time.Time) ([]model.TaskInstance, error) {
	var out []model.TaskInstance
	var list []*model.TaskInstance
	for rows.Next() {
		i, err := scanInstance(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, i)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	finalizeInstance(ctx, s, list, now)
	out = make([]model.TaskInstance, 0, len(list))
	for _, i := range list {
		out = append(out, *i)
	}
	return out, nil
}

// finalizeInstance derives the overdue status and hydrates member references.
func finalizeInstance(ctx context.Context, s *Store, list []*model.TaskInstance, now time.Time) {
	for _, i := range list {
		if i.Status == model.EffectivePending && i.DueAt.Before(now) {
			i.Status = model.EffectiveOverdue
		}
		if i.CompletedBy != nil {
			i.Completed = s.memberByID(ctx, *i.CompletedBy)
		}
		if i.AssigneeID != nil {
			i.Assignee = s.memberByID(ctx, *i.AssigneeID)
		}
	}
}

func (s *Store) pendingInstanceByTask(ctx context.Context, taskIDs []int64, now time.Time) (map[int64]model.TaskInstance, error) {
	out := map[int64]model.TaskInstance{}
	if len(taskIDs) == 0 {
		return out, nil
	}
	q := `SELECT i.id, i.task_id, i.due_at, i.status, i.assignee_id, i.completed_at, i.completed_by, i.created_at, t.title, i.mark_kind, i.mark_points
		FROM task_instances i JOIN tasks t ON t.id = i.task_id
		WHERE i.status = 'pending' AND i.task_id IN (`
	for idx := range taskIDs {
		if idx > 0 {
			q += ","
		}
		q += fmt.Sprintf("%d", taskIDs[idx])
	}
	q += `) ORDER BY i.due_at ASC`
	rows, err := s.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*model.TaskInstance
	for rows.Next() {
		i, err := scanInstance(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, i)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	finalizeInstance(ctx, s, list, now)
	for _, i := range list {
		if _, exists := out[i.TaskID]; !exists {
			out[i.TaskID] = *i
		}
	}
	return out, nil
}
