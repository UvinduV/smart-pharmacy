package service

import (
	"testing"
	"time"
)

func TestValidExpiry(t *testing.T) {
	now := time.Date(2026, 12, 19, 23, 30, 0, 0, time.UTC)

	got, err := validExpiry("2027-06-30", now)
	if err != nil || !got.Equal(time.Date(2027, 6, 30, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("future date: got %v, %v", got, err)
	}
	if _, err := validExpiry(" 2026-12-20 ", now); err != nil {
		t.Errorf("tomorrow should pass: %v", err)
	}
	for _, in := range []string{"2026-12-19", "2026-12-18", "2020-01-01", "", "30/06/2027", "2027-13-01", "tomorrow"} {
		if _, err := validExpiry(in, now); err == nil {
			t.Errorf("%q should fail", in)
		}
	}
}
