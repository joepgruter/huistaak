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

type ShoppingInput struct {
	Name     string
	Quantity *string
	Category *string
	Store    *string
}

func (s *Store) CreateShoppingItem(ctx context.Context, in ShoppingInput, now time.Time) (*model.ShoppingItem, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}
	var pos sql.NullInt64
	_ = s.DB.QueryRowContext(ctx, `SELECT MAX(position) FROM shopping_items`).Scan(&pos)
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO shopping_items (name, quantity, category, store, created_at, position)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		name, derefOrEmpty(in.Quantity), derefOrEmpty(in.Category), derefOrEmpty(in.Store), dbTime(now), pos.Int64+1)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	s.audit(ctx, "shopping", id, "create", map[string]any{
		"name": name, "quantity": derefOrEmpty(in.Quantity),
		"category": derefOrEmpty(in.Category), "store": derefOrEmpty(in.Store),
	})
	return s.GetShoppingItem(ctx, id)
}

func (s *Store) GetShoppingItem(ctx context.Context, id int64) (*model.ShoppingItem, error) {
	it, err := scanShoppingItem(s.DB.QueryRowContext(ctx,
		`SELECT id, name, quantity, category, store, checked, checked_at, checked_by, created_by, created_at, position
		 FROM shopping_items WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.finalizeShoppingItems(ctx, []*model.ShoppingItem{it})
	return it, nil
}

func (s *Store) ListShoppingItems(ctx context.Context, includeChecked bool) ([]model.ShoppingItem, error) {
	q := `SELECT id, name, quantity, category, store, checked, checked_at, checked_by, created_by, created_at, position
		 FROM shopping_items`
	if !includeChecked {
		q += ` WHERE checked = 0`
	}
	q += ` ORDER BY checked ASC, position ASC, id ASC`
	rows, err := s.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*model.ShoppingItem
	for rows.Next() {
		it, err := scanShoppingItem(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.finalizeShoppingItems(ctx, list)
	out := make([]model.ShoppingItem, 0, len(list))
	for _, it := range list {
		out = append(out, *it)
	}
	return out, nil
}

func (s *Store) UpdateShoppingItem(ctx context.Context, id int64, in ShoppingInput) (*model.ShoppingItem, error) {
	it, err := s.GetShoppingItem(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.Name != "" {
		it.Name = strings.TrimSpace(in.Name)
	}
	if in.Quantity != nil {
		it.Quantity = *in.Quantity
	}
	if in.Category != nil {
		it.Category = *in.Category
	}
	if in.Store != nil {
		it.Store = *in.Store
	}
	_, err = s.DB.ExecContext(ctx,
		`UPDATE shopping_items SET name = ?, quantity = ?, category = ?, store = ? WHERE id = ?`,
		it.Name, it.Quantity, it.Category, it.Store, id)
	if err != nil {
		return nil, err
	}
	changed := map[string]any{"name": it.Name}
	if in.Quantity != nil {
		changed["quantity"] = *in.Quantity
	}
	if in.Category != nil {
		changed["category"] = *in.Category
	}
	if in.Store != nil {
		changed["store"] = *in.Store
	}
	s.audit(ctx, "shopping", id, "update", changed)
	return s.GetShoppingItem(ctx, id)
}

// CheckShoppingItem toggles the checked state of a shopping item.
func (s *Store) CheckShoppingItem(ctx context.Context, id int64, checked bool, memberID *int64, now time.Time) (*model.ShoppingItem, error) {
	it, err := s.GetShoppingItem(ctx, id)
	if err != nil {
		return nil, err
	}
	if checked {
		_, err = s.DB.ExecContext(ctx,
			`UPDATE shopping_items SET checked = 1, checked_at = ?, checked_by = ? WHERE id = ?`,
			dbTime(now), nullableID(memberID), id)
	} else {
		_, err = s.DB.ExecContext(ctx,
			`UPDATE shopping_items SET checked = 0, checked_at = NULL, checked_by = NULL WHERE id = ?`, id)
	}
	if err != nil {
		return nil, err
	}
	action := "uncheck"
	if checked {
		action = "check"
	}
	s.audit(ctx, "shopping", id, action, map[string]any{"name": it.Name})
	return s.GetShoppingItem(ctx, id)
}

func (s *Store) DeleteShoppingItem(ctx context.Context, id int64) error {
	var name string
	_ = s.DB.QueryRowContext(ctx, `SELECT name FROM shopping_items WHERE id = ?`, id).Scan(&name)
	res, err := s.DB.ExecContext(ctx, `DELETE FROM shopping_items WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	s.audit(ctx, "shopping", id, "delete", map[string]any{"name": name})
	return nil
}

// ClearCheckedShopping removes all checked items.
func (s *Store) ClearCheckedShopping(ctx context.Context) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM shopping_items WHERE checked = 1`)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	s.audit(ctx, "shopping", 0, "clear_checked", map[string]any{"removed": n})
	return n, nil
}

func (s *Store) SetShoppingCreatedBy(ctx context.Context, id, memberID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE shopping_items SET created_by = ? WHERE id = ?`, memberID, id)
	return err
}

func (s *Store) SetShoppingPosition(ctx context.Context, id int64, position int) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE shopping_items SET position = ? WHERE id = ?`, position, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	s.audit(ctx, "shopping", id, "reorder", map[string]any{"position": position})
	return nil
}

func scanShoppingItem(row interface{ Scan(...any) error }) (*model.ShoppingItem, error) {
	var it model.ShoppingItem
	var checkedAt sql.NullString
	var checkedBy, createdBy sql.NullInt64
	var checked int
	var created string
	if err := row.Scan(&it.ID, &it.Name, &it.Quantity, &it.Category, &it.Store, &checked,
		&checkedAt, &checkedBy, &createdBy, &created, &it.Position); err != nil {
		return nil, err
	}
	it.Checked = checked == 1
	if checkedAt.Valid {
		t, err := parseDBTime(checkedAt.String)
		if err != nil {
			return nil, err
		}
		it.CheckedAt = &t
	}
	if checkedBy.Valid {
		id := checkedBy.Int64
		it.CheckedBy = &id
	}
	if createdBy.Valid {
		id := createdBy.Int64
		it.CreatedBy = &id
	}
	createdAt, err := parseDBTime(created)
	if err != nil {
		return nil, err
	}
	it.CreatedAt = createdAt
	return &it, nil
}

func (s *Store) finalizeShoppingItems(ctx context.Context, list []*model.ShoppingItem) {
	for _, it := range list {
		if it.CheckedBy != nil {
			it.CheckedByMember = s.memberByID(ctx, *it.CheckedBy)
		}
	}
}
