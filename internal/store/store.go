package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS members (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL UNIQUE,
	color      TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tasks (
	id               INTEGER PRIMARY KEY AUTOINCREMENT,
	title            TEXT NOT NULL,
	description      TEXT NOT NULL DEFAULT '',
	type             TEXT NOT NULL CHECK(type IN ('single','recurring')),
	recurrence_type  TEXT CHECK(recurrence_type IS NULL OR recurrence_type IN ('interval','calendar')),
	interval_value   INTEGER,
	interval_unit    TEXT CHECK(interval_unit IS NULL OR interval_unit IN ('hour','day','week','month')),
	cron             TEXT,
	assign_mode      TEXT NOT NULL DEFAULT 'manual' CHECK(assign_mode IN ('manual','rotate','random','least')),
	assignee_id      INTEGER REFERENCES members(id) ON DELETE SET NULL,
	active           INTEGER NOT NULL DEFAULT 1,
	created_by       INTEGER REFERENCES members(id) ON DELETE SET NULL,
	created_at       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS task_instances (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	task_id      INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
	due_at       TEXT NOT NULL,
	status       TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','done')),
	assignee_id  INTEGER REFERENCES members(id) ON DELETE SET NULL,
	mark_kind    TEXT CHECK(mark_kind IS NULL OR mark_kind IN ('check','strike')),
	mark_points  TEXT,
	completed_at TEXT,
	completed_by INTEGER REFERENCES members(id) ON DELETE SET NULL,
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_instances_status_due ON task_instances(status, due_at);
CREATE INDEX IF NOT EXISTS idx_instances_task ON task_instances(task_id, due_at);

CREATE TABLE IF NOT EXISTS shopping_items (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL,
	quantity   TEXT NOT NULL DEFAULT '',
	category   TEXT NOT NULL DEFAULT '',
	store      TEXT NOT NULL DEFAULT '',
	checked    INTEGER NOT NULL DEFAULT 0,
	checked_at TEXT,
	checked_by INTEGER REFERENCES members(id) ON DELETE SET NULL,
	created_by INTEGER REFERENCES members(id) ON DELETE SET NULL,
	created_at TEXT NOT NULL,
	position   INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_shopping_checked ON shopping_items(checked, position);

CREATE TABLE IF NOT EXISTS audit_log (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	at          TEXT NOT NULL,
	member_id   INTEGER REFERENCES members(id) ON DELETE SET NULL,
	source      TEXT NOT NULL DEFAULT 'system',
	entity_type TEXT NOT NULL CHECK(entity_type IN ('member','task','instance','shopping')),
	entity_id   INTEGER NOT NULL,
	action      TEXT NOT NULL,
	details     TEXT
);
CREATE INDEX IF NOT EXISTS idx_audit_at ON audit_log(at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_entity ON audit_log(entity_type, entity_id);
`

// Open opens (creating if needed) the SQLite database and applies migrations.
func Open(path string) (*Store, error) {
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// modernc/sqlite is safe for concurrent use but serializes writes; a single
	// connection avoids SQLITE_BUSY under light concurrency.
	db.SetMaxOpenConns(1)
	s := &Store{DB: db}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	// Migrations for databases created before a column existed.
	for _, m := range []struct{ table, column, definition string }{
		{"tasks", "assign_mode", "TEXT NOT NULL DEFAULT 'manual'"},
		{"task_instances", "assignee_id", "INTEGER"},
		{"task_instances", "mark_kind", "TEXT"},
		{"task_instances", "mark_points", "TEXT"},
	} {
		if err := ensureColumn(db, m.table, m.column, m.definition); err != nil {
			db.Close()
			return nil, fmt.Errorf("migrate %s.%s: %w", m.table, m.column, err)
		}
	}
	return s, nil
}

// ensureColumn adds a column to an existing table when it is missing.
func ensureColumn(db *sql.DB, table, column, definition string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return rows.Err()
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + definition)
	return err
}

func (s *Store) Close() error { return s.DB.Close() }

// ---- time helpers ----------------------------------------------------------
//
// Timestamps are stored in SQLite's native format (UTC, millisecond precision)
// so that SQL string comparisons and datetime()/date() functions behave
// consistently. The API layer converts to/from RFC 3339.

const dbTimeLayout = "2006-01-02 15:04:05.000"

func dbTime(t time.Time) string { return t.UTC().Format(dbTimeLayout) }

func parseDBTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(dbTimeLayout, s); err == nil {
		return t.UTC(), nil
	}
	t, err := time.Parse("2006-01-02 15:04:05", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse time %q: %w", s, err)
	}
	return t.UTC(), nil
}

func dbTimePtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return dbTime(*t)
}

func nullString(v any) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	if s, ok := v.(string); ok {
		return sql.NullString{String: s, Valid: true}
	}
	return sql.NullString{}
}

func trimSpacePtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	return &v
}
