package service

import (
	"context"
	"time"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
)

const maxAlertDays = 365

type AlertService struct {
	alerts *repository.AlertRepository
	now    func() time.Time // the clock; tests replace it
}

func NewAlertService(alerts *repository.AlertRepository) *AlertService {
	return &AlertService{alerts: alerts, now: time.Now}
}

// WithClock returns the service using the given clock instead of the real time (for tests).
func (s *AlertService) WithClock(now func() time.Time) *AlertService {
	s.now = now
	return s
}

type AlertPage struct {
	Alerts []models.ExpiryAlert `json:"alerts"`
	Page   int                  `json:"page"`
	Limit  int                  `json:"limit"`
	models.AlertTotals
	Days int `json:"days,omitempty"` // the window asked for (expiring alerts only)
}

// Expiring lists batches that expire within the next `days` days (30, 60 and 90 are the usual
// choices). The windows overlap on purpose: a batch expiring in 10 days is in the 30, 60 and 90 lists.
func (s *AlertService) Expiring(ctx context.Context, days, page, limit int) (*AlertPage, error) {
	if days == 0 {
		days = 30
	}
	if days < 1 || days > maxAlertDays {
		return nil, &ValidationError{"days must be between 1 and 365"}
	}
	now := s.now().UTC()
	until := startOfDay(now).AddDate(0, 0, days) // the whole last day counts
	out, err := s.list(ctx, repository.ExpiryWindow{Until: &until}, now, page, limit)
	if out != nil {
		out.Days = days
	}
	return out, err
}

// Expired lists batches that have expired but still have stock. They cannot be sold.
func (s *AlertService) Expired(ctx context.Context, page, limit int) (*AlertPage, error) {
	return s.list(ctx, repository.ExpiryWindow{Expired: true}, s.now().UTC(), page, limit)
}

func (s *AlertService) list(ctx context.Context, w repository.ExpiryWindow, now time.Time, page, limit int) (*AlertPage, error) {
	page, limit = normalizePaging(page, limit)
	rows, totals, err := s.alerts.List(ctx, w, now, int64(page-1)*int64(limit), int64(limit))
	if err != nil {
		return nil, err
	}
	fillAlertFields(rows, now)
	return &AlertPage{Alerts: rows, Page: page, Limit: limit, AlertTotals: totals}, nil
}

func startOfDay(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// daysBetween counts calendar days from today to the expiry date (negative once it has passed).
func daysBetween(today, expiry time.Time) int {
	return int(startOfDay(expiry).Sub(today).Hours() / 24)
}

// fillAlertFields works out days_left and value for each row.
func fillAlertFields(rows []models.ExpiryAlert, now time.Time) {
	today := startOfDay(now)
	for i := range rows {
		rows[i].DaysLeft = daysBetween(today, rows[i].ExpiryDate)
		rows[i].Value = int64(rows[i].Quantity) * rows[i].CostPrice
	}
}
