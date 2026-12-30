package service_test

// The dashboard against a real MongoDB in a throwaway database, with the clock fixed (see alertNow).

import (
	"context"
	"fmt"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

func (e *env) dashboardService() *service.DashboardService {
	return service.NewDashboardService(
		service.NewReportService(repository.NewReportRepository(e.db), repository.NewStockRepository(e.db), repository.NewAlertRepository(e.db)),
		service.NewAlertService(repository.NewAlertRepository(e.db)),
	).WithClock(func() time.Time { return alertNow })
}

func (e *env) lowDrug(name string, reorder int) {
	e.t.Helper()
	d := models.Drug{ID: bson.NewObjectID(), Name: name, GenericName: name, Active: true, ReorderLevel: reorder, CreatedAt: time.Now()}
	if _, err := e.db.Collection(models.ColDrugs).InsertOne(context.Background(), d); err != nil {
		e.t.Fatal(err)
	}
}

func TestDashboard(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	// sales: one outside the 7 day window (24..30 Dec), two on the 28th, one today
	e.saleAt(time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC), 5, 5000)
	e.saleAt(time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC), 3, 1000)
	e.saleAt(time.Date(2026, 12, 28, 23, 30, 0, 0, time.UTC), 1, 500)
	e.saleAt(time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC), 2, 700)

	seedAlertBatches(e) // 2 expired batches (15 units), 2 expiring within 30 days
	for i := 1; i <= 7; i++ { // 7 drugs without stock, all below their reorder level
		e.lowDrug(fmt.Sprintf("Low%d", i), 10*i)
	}

	d, err := e.dashboardService().Get(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if d.TimeZone != "UTC" || len(d.SalesTrend) != 7 || d.SalesTrend[0].Date != "2026-12-24" || d.SalesTrend[6].Date != "2026-12-30" {
		t.Fatalf("trend: %+v", d.SalesTrend)
	}
	if d.Today != (models.DaySales{Date: "2026-12-30", Sales: 1, Units: 2, Revenue: 700}) {
		t.Errorf("today: %+v", d.Today)
	}
	if d.Week.Sales != 3 || d.Week.Units != 6 || d.Week.Revenue != 2200 || d.Week.AverageSale != 733 {
		t.Errorf("week: %+v (the sale on the 23rd must not count)", d.Week)
	}
	if d.LowStock.Total != 7 || len(d.LowStock.Items) != 5 {
		t.Errorf("low stock: total %d, listed %d (want 7 and 5)", d.LowStock.Total, len(d.LowStock.Items))
	}
	if d.Expiring.Total != 2 || d.Expiring.TotalUnits != 10 || len(d.Expiring.Items) != 2 || d.Expiring.Items[0].BatchNo != "D1" {
		t.Errorf("expiring: %+v", d.Expiring)
	}
	if d.Expired.Total != 2 || d.Expired.TotalUnits != 15 || len(d.Expired.Items) != 2 {
		t.Errorf("expired: %+v", d.Expired)
	}
}

func TestDashboardOnAnEmptyShop(t *testing.T) {
	e := newEnv(t)
	d, err := e.dashboardService().Get(context.Background(), "Asia/Colombo")
	if err != nil {
		t.Fatal(err)
	}
	// lists are empty arrays, not null, so the frontend can loop over them
	if d.SalesTrend == nil || len(d.SalesTrend) != 7 || d.Week.Sales != 0 || d.Today.Revenue != 0 {
		t.Errorf("%+v", d)
	}
	if d.LowStock.Items == nil || d.Expiring.Items == nil || d.Expired.Items == nil {
		t.Errorf("lists must be empty arrays, not null: %+v", d)
	}
	if _, err := e.dashboardService().Get(context.Background(), "Mars/Olympus"); err == nil {
		t.Error("bad time zone must be refused")
	}
}
