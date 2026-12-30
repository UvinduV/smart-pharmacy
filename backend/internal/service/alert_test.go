package service

import (
	"testing"
	"time"
)

func TestDaysBetween(t *testing.T) {
	today := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

	cases := []struct {
		name   string
		expiry time.Time
		want   int
	}{
		{"today", day(2026, 12, 30), 0},
		{"tomorrow", day(2026, 12, 31), 1},
		{"in 30 days", day(2027, 1, 29), 30},
		{"across a year end", day(2027, 1, 1), 2},
		{"yesterday", day(2026, 12, 29), -1},
		{"a month ago", day(2026, 11, 30), -30},
		{"time of day is ignored", time.Date(2026, 12, 31, 18, 45, 0, 0, time.UTC), 1},
	}
	for _, c := range cases {
		if got := daysBetween(today, c.expiry); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestStartOfDay(t *testing.T) {
	got := startOfDay(time.Date(2026, 12, 30, 23, 59, 59, 0, time.UTC))
	if !got.Equal(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("got %v", got)
	}
}
