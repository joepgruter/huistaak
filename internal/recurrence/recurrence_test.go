package recurrence

import (
	"testing"
	"time"
)

func TestNextIntervalDue(t *testing.T) {
	base := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		value int
		unit  string
		want  time.Time
	}{
		{1, "day", base.AddDate(0, 0, 1)},
		{3, "day", base.AddDate(0, 0, 3)},
		{2, "week", base.AddDate(0, 0, 14)},
		{4, "hour", base.Add(4 * time.Hour)},
		{1, "month", base.AddDate(0, 1, 0)},
	}
	for _, c := range cases {
		got := NextIntervalDue(base, c.value, c.unit)
		if !got.Equal(c.want) {
			t.Errorf("NextIntervalDue(%d %s) = %v, want %v", c.value, c.unit, got, c.want)
		}
	}
}

func TestNextIntervalDueMonthEnd(t *testing.T) {
	// Jan 31 + 1 month must not skip February.
	base := time.Date(2026, 1, 31, 12, 0, 0, 0, time.UTC)
	got := NextIntervalDue(base, 1, "month")
	if got.Month() != time.February {
		t.Errorf("Jan 31 + 1 month = %v, want February (normalized)", got)
	}
}

func TestNextCron(t *testing.T) {
	base := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC) // a Sunday
	// Every Monday 09:00
	got, err := NextCron("0 9 * * 1", base, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("next Monday 09:00 = %v, want %v", got, want)
	}
	// 1st of month at 08:30
	got, err = NextCron("30 8 1 * *", base, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	want = time.Date(2026, 12, 1, 8, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("next 1st-of-month = %v, want %v", got, want)
	}
	// Every 15 minutes
	got, err = NextCron("*/15 * * * *", base, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	want = time.Date(2026, 11, 29, 10, 15, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Errorf("next quarter hour = %v, want %v", got, want)
	}
}

func TestNextCronInvalid(t *testing.T) {
	for _, spec := range []string{"", "not a cron", "61 * * * *", "0 9 * *"} {
		if _, err := NextCron(spec, time.Now(), time.UTC); err == nil {
			t.Errorf("NextCron(%q) should fail", spec)
		}
	}
}
