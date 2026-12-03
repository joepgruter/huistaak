package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"huistaak/internal/model"
)

var ErrNotFound = errors.New("not found")

func (s *Store) CreateMember(ctx context.Context, name, color string) (*model.Member, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO members (name, color, created_at) VALUES (?, ?, ?)`,
		name, color, dbTime(time.Now()))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	s.audit(ctx, "member", id, "create", map[string]any{"name": name, "color": color})
	return s.GetMember(ctx, id)
}

func (s *Store) GetMember(ctx context.Context, id int64) (*model.Member, error) {
	m, err := scanMember(s.DB.QueryRowContext(ctx,
		`SELECT id, name, color, created_at FROM members WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return m, err
}

func (s *Store) ListMembers(ctx context.Context) ([]model.Member, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT id, name, color, created_at FROM members ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Member
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (s *Store) UpdateMember(ctx context.Context, id int64, name, color *string) (*model.Member, error) {
	m, err := s.GetMember(ctx, id)
	if err != nil {
		return nil, err
	}
	if name != nil {
		v := strings.TrimSpace(*name)
		if v == "" {
			return nil, fmt.Errorf("name cannot be empty")
		}
		m.Name = v
	}
	if color != nil {
		m.Color = *color
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE members SET name = ?, color = ? WHERE id = ?`,
		m.Name, m.Color, id)
	if err != nil {
		return nil, err
	}
	changed := map[string]any{}
	if name != nil {
		changed["name"] = m.Name
	}
	if color != nil {
		changed["color"] = m.Color
	}
	s.audit(ctx, "member", id, "update", changed)
	return s.GetMember(ctx, id)
}

func (s *Store) DeleteMember(ctx context.Context, id int64) error {
	var name string
	_ = s.DB.QueryRowContext(ctx, `SELECT name FROM members WHERE id = ?`, id).Scan(&name)
	res, err := s.DB.ExecContext(ctx, `DELETE FROM members WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	s.audit(ctx, "member", id, "delete", map[string]any{"name": name})
	return nil
}

func scanMember(row interface{ Scan(...any) error }) (*model.Member, error) {
	var m model.Member
	var created string
	if err := row.Scan(&m.ID, &m.Name, &m.Color, &created); err != nil {
		return nil, err
	}
	createdAt, err := parseDBTime(created)
	if err != nil {
		return nil, err
	}
	m.CreatedAt = createdAt
	return &m, nil
}

// memberByID is a helper used by other stores to hydrate member structs.
func (s *Store) memberByID(ctx context.Context, id int64) *model.Member {
	m, err := s.GetMember(ctx, id)
	if err != nil {
		return nil
	}
	return m
}
