package service

import (
	"context"
	"time"

	"pharmacy/internal/models"
)

const (
	dashboardTrendDays = 7
	dashboardListSize  = 5
	dashboardExpiryWin = 30
)

// DashboardService builds the owner's overview from the report and alert services,
// so the numbers always match the reports.
type DashboardService struct {
	reports *ReportService
	alerts  *AlertService
	now     func() time.Time
}

func NewDashboardService(reports *ReportService, alerts *AlertService) *DashboardService {
	return &DashboardService{reports: reports, alerts: alerts, now: time.Now}
}

// WithClock sets the clock of the service and of the services it uses (for tests).
func (s *DashboardService) WithClock(now func() time.Time) *DashboardService {
	s.now = now
	s.reports.WithClock(now)
	s.alerts.WithClock(now)
	return s
}

// Get returns the dashboard. timeZone decides where "today" starts (default UTC).
func (s *DashboardService) Get(ctx context.Context, timeZone string) (*models.Dashboard, error) {
	if timeZone == "" {
		timeZone = "UTC"
	}
	loc, err := time.LoadLocation(timeZone)
	if err != nil {
		return nil, &ValidationError{"tz must be a time zone name such as UTC or Asia/Colombo"}
	}
	now := s.now().UTC()
	today := civilDay(now.In(loc))
	from := today.AddDate(0, 0, -(dashboardTrendDays - 1))

	sales, err := s.reports.DailySales(ctx, from.Format(dateLayout), today.Format(dateLayout), timeZone)
	if err != nil {
		return nil, err
	}
	low, err := s.reports.LowStock(ctx)
	if err != nil {
		return nil, err
	}
	expiring, err := s.alerts.Expiring(ctx, dashboardExpiryWin, 1, dashboardListSize)
	if err != nil {
		return nil, err
	}
	expired, err := s.alerts.Expired(ctx, 1, dashboardListSize)
	if err != nil {
		return nil, err
	}

	d := &models.Dashboard{
		GeneratedAt: now, TimeZone: timeZone,
		Today:      sales.Days[len(sales.Days)-1],
		Week:       sales.Totals,
		SalesTrend: sales.Days,
		LowStock:   models.DashboardLowStock{Total: low.Total, Items: low.Items},
		Expiring:   models.DashboardExpiry{AlertTotals: expiring.AlertTotals, Items: expiring.Alerts},
		Expired:    models.DashboardExpiry{AlertTotals: expired.AlertTotals, Items: expired.Alerts},
	}
	if len(d.LowStock.Items) > dashboardListSize {
		d.LowStock.Items = d.LowStock.Items[:dashboardListSize]
	}
	return d, nil
}
