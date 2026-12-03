package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"time"

	"huistaak/internal/model"
)

// Actor describes who performed a change. It travels through the request
// context and is recorded with every audit entry.
type Actor struct {
	MemberID *int64
	Source   string // e.g. "web", "home-assistant", "api"; "system" when absent
}

type ctxKey struct{}

// WithActor returns a context carrying the acting member/source.
func WithActor(ctx context.Context, actor *Actor) context.Context {
	if actor == nil {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, actor)
}

// ActorFrom extracts the actor from a context (nil when absent).
func ActorFrom(ctx context.Context) *Actor {
	if v, ok := ctx.Value(ctxKey{}).(*Actor); ok {
		return v
	}
	return nil
}

// audit records a change in the audit log. Audit failures are logged but must
// never break the operation they describe.
func (s *Store) audit(ctx context.Context, entity string, id int64, action string, details map[string]any) {
	var memberID any
	source := "system"
	if actor := ActorFrom(ctx); actor != nil {
		if actor.MemberID != nil {
			memberID = *actor.MemberID
		}
		if actor.Source != "" {
			source = actor.Source
		}
	}
	var detailsArg any
	if details != nil {
		if b, err := json.Marshal(details); err == nil {
			detailsArg = string(b)
		}
	}
	if _, err := s.DB.ExecContext(ctx,
		`INSERT INTO audit_log (at, member_id, source, entity_type, entity_id, action, details)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		dbTime(time.Now()), memberID, source, entity, id, action, detailsArg); err != nil {
		log.Printf("store: audit insert failed: %v", err)
	}
}

// ListAudit returns audit entries, newest first.
func (s *Store) ListAudit(ctx context.Context, limit, offset int, entityType string, memberID *int64) ([]model.AuditEntry, error) {
	q := `SELECT a.id, a.at, a.member_id, COALESCE(m.name, ''), a.source, a.entity_type, a.entity_id, a.action, a.details
		FROM audit_log a LEFT JOIN members m ON m.id = a.member_id`
	var args []any
	if entityType != "" {
		q += " WHERE a.entity_type = ?"
		args = append(args, entityType)
	}
	if memberID != nil {
		if entityType == "" {
			q += " WHERE"
		} else {
			q += " AND"
		}
		q += " a.member_id = ?"
		args = append(args, *memberID)
	}
	q += " ORDER BY a.id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.AuditEntry
	for rows.Next() {
		var e model.AuditEntry
		var memberIDVal sql.NullInt64
		var at, details sql.NullString
		if err := rows.Scan(&e.ID, &at, &memberIDVal, &e.Member, &e.Source,
			&e.EntityType, &e.EntityID, &e.Action, &details); err != nil {
			return nil, err
		}
		if at.Valid {
			if t, perr := parseDBTime(at.String); perr == nil {
				e.At = t
			}
		}
		if memberIDVal.Valid {
			id := memberIDVal.Int64
			e.MemberID = &id
		}
		if details.Valid && details.String != "" {
			_ = json.Unmarshal([]byte(details.String), &e.Details)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
