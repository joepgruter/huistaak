package model

import "time"

type Member struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	CreatedAt time.Time `json:"created_at"`
}

type TaskType string

const (
	TaskSingle    TaskType = "single"
	TaskRecurring TaskType = "recurring"
)

type RecurrenceType string

const (
	RecurrenceInterval RecurrenceType = "interval"
	RecurrenceCalendar RecurrenceType = "calendar"
)

type IntervalUnit string

const (
	UnitHour  IntervalUnit = "hour"
	UnitDay   IntervalUnit = "day"
	UnitWeek  IntervalUnit = "week"
	UnitMonth IntervalUnit = "month"
)

type Task struct {
	ID             int64           `json:"id"`
	Title          string          `json:"title"`
	Description    string          `json:"description"`
	Type           TaskType        `json:"type"`
	RecurrenceType *RecurrenceType `json:"recurrence_type"`
	IntervalValue  *int            `json:"interval_value"`
	IntervalUnit   *IntervalUnit   `json:"interval_unit"`
	Cron           *string         `json:"cron"`
	AssignMode     string          `json:"assign_mode"`
	AssigneeID     *int64          `json:"assignee_id"`
	Assignee       *Member         `json:"assignee,omitempty"`
	Active         bool            `json:"active"`
	CreatedBy      *int64          `json:"created_by"`
	CreatedAt      time.Time       `json:"created_at"`
	NextInstance   *TaskInstance   `json:"next_instance,omitempty"`
}

// AssignMode determines who an occurrence is assigned to when it is scheduled.
const (
	AssignManual string = "manual" // fixed assignee (or none)
	AssignRotate string = "rotate" // next in line, cycling through members
	AssignRandom string = "random" // random member
	AssignLeast  string = "least"  // member who completed this task the fewest times
)

type InstanceStatus string

const (
	InstancePending InstanceStatus = "pending"
	InstanceDone    InstanceStatus = "done"
)

// EffectiveStatus adds the derived "overdue" state (pending with due_at in the past).
type EffectiveStatus string

const (
	EffectivePending EffectiveStatus = "pending"
	EffectiveDone    EffectiveStatus = "done"
	EffectiveOverdue EffectiveStatus = "overdue"
)

type TaskInstance struct {
	ID          int64           `json:"id"`
	TaskID      int64           `json:"task_id"`
	Task        *Task           `json:"task,omitempty"`
	TaskTitle   string          `json:"task_title,omitempty"`
	DueAt       time.Time       `json:"due_at"`
	Status      EffectiveStatus `json:"status"`
	AssigneeID  *int64          `json:"assignee_id"`
	Assignee    *Member         `json:"assignee,omitempty"`
	CompletedAt *time.Time      `json:"completed_at"`
	CompletedBy *int64          `json:"completed_by"`
	Completed   *Member         `json:"completed_by_member,omitempty"`
	// Mark describes how the task was struck off on the notepad: "check"
	// (checkmark in the box) or "strike" (line through the text). Points are
	// the normalized [x, y, pressure] stroke used to draw it.
	MarkKind   string      `json:"mark_kind,omitempty"`
	MarkPoints [][]float64 `json:"mark_points,omitempty"`
	CreatedAt  time.Time   `json:"created_at"`
}

type ShoppingItem struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Quantity  string     `json:"quantity"`
	Category  string     `json:"category"`
	Store     string     `json:"store"`
	Checked   bool       `json:"checked"`
	CheckedAt *time.Time `json:"checked_at"`
	CheckedBy *int64     `json:"checked_by"`
	CheckedByMember *Member `json:"checked_by_member,omitempty"`
	CreatedBy *int64     `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	Position  int        `json:"position"`
}

type AuditEntry struct {
	ID         int64          `json:"id"`
	At         time.Time      `json:"at"`
	MemberID   *int64         `json:"member_id"`
	Member     string         `json:"member_name,omitempty"`
	Source     string         `json:"source"`
	EntityType string         `json:"entity_type"`
	EntityID   int64          `json:"entity_id"`
	Action     string         `json:"action"`
	Details    map[string]any `json:"details"`
}
