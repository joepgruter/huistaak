package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// TestMigrationFromOldSchema simulates a database created before the
// assign_mode / assignee_id / mark columns existed and verifies store.Open
// migrates it and the new queries work.
func TestMigrationFromOldSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	oldSchema := `
	CREATE TABLE members (
		id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE,
		color TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);
	CREATE TABLE tasks (
		id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '', type TEXT NOT NULL,
		recurrence_type TEXT, interval_value INTEGER, interval_unit TEXT, cron TEXT,
		assignee_id INTEGER, active INTEGER NOT NULL DEFAULT 1,
		created_by INTEGER, created_at TEXT NOT NULL);
	CREATE TABLE task_instances (
		id INTEGER PRIMARY KEY AUTOINCREMENT, task_id INTEGER NOT NULL,
		due_at TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending',
		completed_at TEXT, completed_by INTEGER, created_at TEXT NOT NULL);
	INSERT INTO members (name, created_at) VALUES ('Old', '2026-01-01 00:00:00.000');
	INSERT INTO tasks (title, type, created_at) VALUES ('Old task', 'single', '2026-01-01 00:00:00.000');
	INSERT INTO task_instances (task_id, due_at, status, created_at)
		VALUES (1, '2026-01-01 00:00:00.000', 'pending', '2026-01-01 00:00:00.000');
	`
	if _, err := db.Exec(oldSchema); err != nil {
		t.Fatal(err)
	}
	db.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatalf("open with migration: %v", err)
	}
	defer st.Close()

	ctx := context.Background()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	// Legacy data must be readable through the new queries.
	tasks, err := st.ListTasks(ctx, now)
	if err != nil {
		t.Fatalf("list tasks after migration: %v", err)
	}
	if len(tasks) != 1 || tasks[0].AssignMode != "manual" {
		t.Fatalf("unexpected tasks after migration: %+v", tasks)
	}

	// New writes must work end-to-end (queries reference migrated columns).
	in := TaskInput{Title: "New task", Type: "single"}
	if _, err := st.CreateTask(ctx, in, now); err != nil {
		t.Fatalf("create task after migration: %v", err)
	}
	open, err := st.ListOpenInstances(ctx, now)
	if err != nil {
		t.Fatalf("list open after migration: %v", err)
	}
	if len(open) != 2 {
		t.Fatalf("expected 2 open instances, got %d", len(open))
	}

	mark := &CompletionMark{Kind: "strike", Points: [][]float64{{0.1, 0.5, 0.4}, {0.9, 0.5, 0.7}}}
	if _, err := st.CompleteInstance(ctx, open[0].ID, nil, mark, now); err != nil {
		t.Fatalf("complete after migration: %v", err)
	}
	got, err := st.GetInstance(ctx, open[0].ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.MarkKind != "strike" || len(got.MarkPoints) != 2 {
		t.Fatalf("mark not persisted after migration: %+v", got)
	}
}
