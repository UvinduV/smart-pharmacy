package service

import (
	"testing"
	"time"

	"pharmacy/internal/models"
)

func TestFillDays(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	found := []models.DaySales{{Date: "2026-12-29", Sales: 2, Units: 5, Revenue: 900}}

	got := fillDays(found, day(28), day(31))
	if len(got) != 4 {
		t.Fatalf("want 4 days, got %d: %+v", len(got), got)
	}
	want := []string{"2026-12-28", "2026-12-29", "2026-12-30", "2026-12-31"}
	for i, d := range got {
		if d.Date != want[i] {
			t.Errorf("day %d = %s, want %s", i, d.Date, want[i])
		}
	}
	if got[1].Sales != 2 || got[1].Revenue != 900 || got[0].Sales != 0 || got[3].Revenue != 0 {
		t.Errorf("sales landed on the wrong days: %+v", got)
	}
	if one := fillDays(nil, day(5), day(5)); len(one) != 1 || one[0].Date != "2026-12-05" {
		t.Errorf("a one-day range should give one row, got %+v", one)
	}
	// across a year end and a leap day
	if n := len(fillDays(nil, time.Date(2027, 12, 30, 0, 0, 0, 0, time.UTC), time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC))); n != 63 {
		t.Errorf("30 Dec 2027 to 1 Mar 2028 is 63 days (2028 is a leap year), got %d", n)
	}
}

func TestCivilDayUsesTheLocalDate(t *testing.T) {
	colombo, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		t.Skip("no time zone data")
	}
	// 20:00 UTC on 30 Dec is 01:30 on 31 Dec in Colombo (UTC+5:30)
	moment := time.Date(2026, 12, 30, 20, 0, 0, 0, time.UTC)
	if got := civilDay(moment.In(colombo)); !got.Equal(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Colombo date = %v, want 31 Dec", got)
	}
	if got := civilDay(moment); !got.Equal(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("UTC date = %v, want 30 Dec", got)
	}
}
