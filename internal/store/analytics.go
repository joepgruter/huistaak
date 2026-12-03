package store

import (
	"context"
	"fmt"
	"time"
)

type Summary struct {
	CompletedTotal    int64 `json:"completed_total"`
	CompletedLast7d   int64 `json:"completed_last_7d"`
	CompletedLast30d  int64 `json:"completed_last_30d"`
	PendingOpen       int64 `json:"pending_open"`
	OverdueNow        int64 `json:"overdue_now"`
	ShoppingUnchecked int64 `json:"shopping_unchecked"`
}

func (s *Store) AnalyticsSummary(ctx context.Context, now time.Time) (*Summary, error) {
	nowStr := dbTime(now)
	var out Summary
	q := `SELECT
		(SELECT COUNT(*) FROM task_instances WHERE status = 'done'),
		(SELECT COUNT(*) FROM task_instances WHERE status = 'done' AND completed_at >= ?),
		(SELECT COUNT(*) FROM task_instances WHERE status = 'done' AND completed_at >= ?),
		(SELECT COUNT(*) FROM task_instances WHERE status = 'pending'),
		(SELECT COUNT(*) FROM task_instances WHERE status = 'pending' AND due_at < ?),
		(SELECT COUNT(*) FROM shopping_items WHERE checked = 0)`
	err := s.DB.QueryRowContext(ctx, q,
		dbTime(now.AddDate(0, 0, -7)), dbTime(now.AddDate(0, 0, -30)), nowStr).Scan(
		&out.CompletedTotal, &out.CompletedLast7d, &out.CompletedLast30d,
		&out.PendingOpen, &out.OverdueNow, &out.ShoppingUnchecked)
	if err != nil {
		return nil, fmt.Errorf("analytics summary: %w", err)
	}
	return &out, nil
}

type LeaderboardEntry struct {
	MemberID        int64      `json:"member_id"`
	Name            string     `json:"name"`
	Color           string     `json:"color"`
	Completions     int64      `json:"completions"`
	LastCompletion  *time.Time `json:"last_completion"`
}

func (s *Store) AnalyticsLeaderboard(ctx context.Context, now time.Time, days int) ([]LeaderboardEntry, error) {
	since := dbTime(now.AddDate(0, 0, -days))
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.name, m.color, COUNT(i.id) AS c, MAX(i.completed_at)
		FROM members m
		LEFT JOIN task_instances i ON i.completed_by = m.id AND i.status = 'done' AND i.completed_at >= ?
		GROUP BY m.id ORDER BY c DESC, m.name COLLATE NOCASE`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LeaderboardEntry
	for rows.Next() {
		var e LeaderboardEntry
		var last *string
		if err := rows.Scan(&e.MemberID, &e.Name, &e.Color, &e.Completions, &last); err != nil {
			return nil, err
		}
		if last != nil {
			t, perr := parseDBTime(*last)
			if perr == nil {
				e.LastCompletion = &t
			}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type ActivityDay struct {
	Date     string         `json:"date"` // YYYY-MM-DD
	Total    int64          `json:"total"`
	ByMember map[string]int `json:"by_member"`
}

func (s *Store) AnalyticsActivity(ctx context.Context, now time.Time, days int) ([]ActivityDay, error) {
	since := dbTime(now.AddDate(0, 0, -days))
	rows, err := s.DB.QueryContext(ctx, `SELECT date(i.completed_at) AS d, COALESCE(m.name, ''), COUNT(*) AS c
		FROM task_instances i LEFT JOIN members m ON m.id = i.completed_by
		WHERE i.status = 'done' AND i.completed_at >= ?
		GROUP BY d, m.name ORDER BY d`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byDate := map[string]*ActivityDay{}
	var order []string
	for rows.Next() {
		var d, member string
		var c int64
		if err := rows.Scan(&d, &member, &c); err != nil {
			return nil, err
		}
		day, ok := byDate[d]
		if !ok {
			day = &ActivityDay{Date: d, ByMember: map[string]int{}}
			byDate[d] = day
			order = append(order, d)
		}
		day.Total += c
		if member != "" {
			day.ByMember[member] += int(c)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]ActivityDay, 0, len(order))
	for _, d := range order {
		out = append(out, *byDate[d])
	}
	return out, nil
}

type OverdueItem struct {
	InstanceID int64      `json:"instance_id"`
	TaskID     int64      `json:"task_id"`
	TaskTitle  string     `json:"task_title"`
	AssigneeID *int64     `json:"assignee_id"`
	Assignee   string     `json:"assignee"`
	DueAt      time.Time  `json:"due_at"`
}

type TaskLateness struct {
	TaskID         int64    `json:"task_id"`
	Title          string   `json:"title"`
	Completions    int64    `json:"completions"`
	AvgLateHours   *float64 `json:"avg_late_hours"`
	MaxLateHours   *float64 `json:"max_late_hours"`
	OnTimePct      float64  `json:"on_time_pct"`
}

type OverdueReport struct {
	Items []OverdueItem  `json:"items"`
	Tasks []TaskLateness `json:"tasks"`
}

func (s *Store) AnalyticsOverdue(ctx context.Context, now time.Time) (*OverdueReport, error) {
	nowStr := dbTime(now)
	report := &OverdueReport{Items: []OverdueItem{}, Tasks: []TaskLateness{}}

	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, t.id, t.title, t.assignee_id, COALESCE(m.name, ''), i.due_at
		FROM task_instances i
		JOIN tasks t ON t.id = i.task_id
		LEFT JOIN members m ON m.id = t.assignee_id
		WHERE i.status = 'pending' AND i.due_at < ?
		ORDER BY i.due_at ASC`, nowStr)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it OverdueItem
		var due string
		if err := rows.Scan(&it.InstanceID, &it.TaskID, &it.TaskTitle, &it.AssigneeID, &it.Assignee, &due); err != nil {
			return nil, err
		}
		if t, perr := parseDBTime(due); perr == nil {
			it.DueAt = t
		}
		report.Items = append(report.Items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	latenessRows, err := s.DB.QueryContext(ctx, `SELECT
			i.task_id, t.title, COUNT(*) AS c,
			AVG(MAX(0, (julianday(i.completed_at) - julianday(i.due_at)) * 24)),
			MAX(MAX(0, (julianday(i.completed_at) - julianday(i.due_at)) * 24)),
			AVG(CASE WHEN i.completed_at <= i.due_at THEN 1.0 ELSE 0.0 END)
		FROM task_instances i JOIN tasks t ON t.id = i.task_id
		WHERE i.status = 'done' AND i.completed_at IS NOT NULL
		GROUP BY i.task_id ORDER BY c DESC`)
	if err != nil {
		return nil, err
	}
	defer latenessRows.Close()
	for latenessRows.Next() {
		var lt TaskLateness
		var avg, maxLate, onTime float64
		if err := latenessRows.Scan(&lt.TaskID, &lt.Title, &lt.Completions, &avg, &maxLate, &onTime); err != nil {
			return nil, err
		}
		lt.AvgLateHours = &avg
		lt.MaxLateHours = &maxLate
		lt.OnTimePct = onTime * 100
		report.Tasks = append(report.Tasks, lt)
	}
	return report, latenessRows.Err()
}
