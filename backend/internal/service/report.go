package service

import (
	"context"
	"time"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
)

const (
	maxReportDays = 366
	// Reports are not paged (they are printed and exported). This only guards against a runaway list.
	maxReportRows     = 10000
	defaultReportDays = 30
)

type ReportService struct {
	reports *repository.ReportRepository
	stock   *repository.StockRepository
	alerts  *repository.AlertRepository
	now     func() time.Time
}

func NewReportService(reports *repository.ReportRepository, stock *repository.StockRepository, alerts *repository.AlertRepository) *ReportService {
	return &ReportService{reports: reports, stock: stock, alerts: alerts, now: time.Now}
}

// WithClock returns the service using the given clock instead of the real time (for tests).
func (s *ReportService) WithClock(now func() time.Time) *ReportService {
	s.now = now
	return s
}

// DailySales reports sales per day from..to (both days included). Defaults: the last 30 days up to
// today. Days are calendar days in timeZone (default UTC), so a late-evening sale lands on the right day.
func (s *ReportService) DailySales(ctx context.Context, from, to, timeZone string) (*models.DailySalesReport, error) {
	if timeZone == "" {
		timeZone = "UTC"
	}
	loc, err := time.LoadLocation(timeZone)
	if err != nil {
		return nil, &ValidationError{"tz must be a time zone name such as UTC or Asia/Colombo"}
	}

	today := civilDay(s.now().In(loc))
	toDay, fromDay := today, today.AddDate(0, 0, -(defaultReportDays-1))
	if to != "" {
		if toDay, err = time.Parse(dateLayout, to); err != nil {
			return nil, &ValidationError{"to must be a date like 2026-12-31"}
		}
	}
	if from != "" {
		if fromDay, err = time.Parse(dateLayout, from); err != nil {
			return nil, &ValidationError{"from must be a date like 2026-12-31"}
		}
	} else if to != "" {
		fromDay = toDay.AddDate(0, 0, -(defaultReportDays - 1))
	}
	if fromDay.After(toDay) {
		return nil, &ValidationError{"from must not be after to"}
	}
	if int(toDay.Sub(fromDay).Hours()/24)+1 > maxReportDays {
		return nil, &ValidationError{"the date range is too long (max 366 days)"}
	}

	// the range as moments in time: from 00:00 of the first day to 00:00 after the last day, in the zone
	start := time.Date(fromDay.Year(), fromDay.Month(), fromDay.Day(), 0, 0, 0, 0, loc)
	end := time.Date(toDay.Year(), toDay.Month(), toDay.Day()+1, 0, 0, 0, 0, loc)
	found, err := s.reports.DailySales(ctx, start, end, timeZone)
	if err != nil {
		return nil, err
	}

	rep := &models.DailySalesReport{
		From: fromDay.Format(dateLayout), To: toDay.Format(dateLayout), TimeZone: timeZone,
		Days: fillDays(found, fromDay, toDay),
	}
	for _, d := range rep.Days {
		rep.Totals.Sales += d.Sales
		rep.Totals.Units += d.Units
		rep.Totals.Revenue += d.Revenue
	}
	if rep.Totals.Sales > 0 {
		rep.Totals.AverageSale = rep.Totals.Revenue / int64(rep.Totals.Sales)
	}
	return rep, nil
}

// LowStock lists every active drug at or below its reorder level, emptiest first.
func (s *ReportService) LowStock(ctx context.Context) (*models.LowStockReport, error) {
	now := s.now().UTC()
	active := true
	items, _, err := s.stock.List(ctx, repository.StockFilter{Active: &active, LowOnly: true}, now, 0, maxReportRows)
	if err != nil {
		return nil, err
	}
	rows := make([]models.LowStockRow, len(items))
	for i, it := range items {
		rows[i] = models.LowStockRow{
			DrugID: it.DrugID, Name: it.Name, GenericName: it.GenericName, Category: it.Category, Unit: it.Unit,
			Available: it.Available, Expired: it.Expired, ReorderLevel: it.ReorderLevel,
			Shortfall: max(it.ReorderLevel-it.Available, 0),
		}
	}
	return &models.LowStockReport{GeneratedAt: now, Total: len(rows), Items: rows}, nil
}

// Expired lists every batch that has expired but still has stock, with the money tied up in it.
func (s *ReportService) Expired(ctx context.Context) (*models.ExpiredReport, error) {
	now := s.now().UTC()
	rows, totals, err := s.alerts.List(ctx, repository.ExpiryWindow{Expired: true}, now, 0, maxReportRows)
	if err != nil {
		return nil, err
	}
	fillAlertFields(rows, now)
	return &models.ExpiredReport{GeneratedAt: now, Items: rows, AlertTotals: totals}, nil
}

// ---------- helpers ----------

// civilDay is the calendar date of t (in t's own zone) as midnight UTC, so dates can be compared and stepped safely.
func civilDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// fillDays returns one row for every day from..to, using the found rows and zeros for days without sales.
func fillDays(found []models.DaySales, from, to time.Time) []models.DaySales {
	byDate := make(map[string]models.DaySales, len(found))
	for _, d := range found {
		byDate[d.Date] = d
	}
	var out []models.DaySales
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		key := d.Format(dateLayout)
		row, ok := byDate[key]
		if !ok {
			row = models.DaySales{Date: key}
		}
		out = append(out, row)
	}
	return out
}
