package service_test

// Reports against a real MongoDB in a throwaway database, with the clock fixed (see alertNow).
// Skipped if MongoDB is not running.

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

func (e *env) reportService() *service.ReportService {
	return service.NewReportService(
		repository.NewReportRepository(e.db), repository.NewStockRepository(e.db), repository.NewAlertRepository(e.db),
	).WithClock(func() time.Time { return alertNow })
}

// sale saves a finished sale directly: `units` split over two items, `total` in cents.
func (e *env) saleAt(at time.Time, units int, total int64) {
	e.t.Helper()
	first := units / 2
	s := models.Sale{
		ID: bson.NewObjectID(), InvoiceNo: "INV-" + bson.NewObjectID().Hex(), CashierID: e.cashier.ID, Total: total, CreatedAt: at,
		Items: []models.SaleItem{{DrugID: bson.NewObjectID(), Quantity: first}, {DrugID: bson.NewObjectID(), Quantity: units - first}},
	}
	if _, err := e.db.Collection(models.ColSales).InsertOne(context.Background(), s); err != nil {
		e.t.Fatal(err)
	}
}

func seedSales(e *env) {
	e.saleAt(time.Date(2026, 12, 27, 23, 59, 59, 0, time.UTC), 9, 9000) // just before the range in UTC
	e.saleAt(time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC), 3, 1000)
	e.saleAt(time.Date(2026, 12, 28, 23, 30, 0, 0, time.UTC), 1, 500)
	e.saleAt(time.Date(2026, 12, 30, 20, 0, 0, 0, time.UTC), 2, 700) // 31 Dec in Colombo
}

func TestDailySalesReportInUTC(t *testing.T) {
	e := newEnv(t)
	seedSales(e)
	rep, err := e.reportService().DailySales(context.Background(), "2026-12-28", "2026-12-30", "")
	if err != nil {
		t.Fatal(err)
	}
	if rep.From != "2026-12-28" || rep.To != "2026-12-30" || rep.TimeZone != "UTC" || len(rep.Days) != 3 {
		t.Fatalf("%+v", rep)
	}
	want := []models.DaySales{
		{Date: "2026-12-28", Sales: 2, Units: 4, Revenue: 1500},
		{Date: "2026-12-29"}, // a day with no sales is still listed
		{Date: "2026-12-30", Sales: 1, Units: 2, Revenue: 700},
	}
	for i, w := range want {
		if rep.Days[i] != w {
			t.Errorf("day %d: got %+v, want %+v", i, rep.Days[i], w)
		}
	}
	if rep.Totals.Sales != 3 || rep.Totals.Units != 6 || rep.Totals.Revenue != 2200 || rep.Totals.AverageSale != 733 {
		t.Errorf("totals: %+v (the sale made before the range must not count)", rep.Totals)
	}
}

func TestDailySalesReportUsesTheRequestedTimeZone(t *testing.T) {
	e := newEnv(t)
	seedSales(e)
	rep, err := e.reportService().DailySales(context.Background(), "2026-12-28", "2026-12-31", "Asia/Colombo")
	if err != nil {
		t.Fatal(err)
	}
	// Colombo is UTC+5:30: the 27th 23:59:59 UTC sale is 05:29 on the 28th, the 28th 23:30 UTC sale is
	// 05:00 on the 29th, and the 30th 20:00 UTC sale is 01:30 on the 31st.
	want := []models.DaySales{
		{Date: "2026-12-28", Sales: 2, Units: 9 + 3, Revenue: 10000},
		{Date: "2026-12-29", Sales: 1, Units: 1, Revenue: 500},
		{Date: "2026-12-30"},
		{Date: "2026-12-31", Sales: 1, Units: 2, Revenue: 700},
	}
	if len(rep.Days) != 4 {
		t.Fatalf("%+v", rep.Days)
	}
	for i, w := range want {
		if rep.Days[i] != w {
			t.Errorf("day %d: got %+v, want %+v", i, rep.Days[i], w)
		}
	}
	if rep.TimeZone != "Asia/Colombo" || rep.Totals.Sales != 4 {
		t.Errorf("%+v", rep)
	}
}

func TestDailySalesReportDefaultsAndEmpty(t *testing.T) {
	e := newEnv(t)
	svc := e.reportService()
	ctx := context.Background()

	rep, err := svc.DailySales(ctx, "", "", "")
	if err != nil || len(rep.Days) != 30 || rep.To != "2026-12-30" || rep.From != "2026-12-01" {
		t.Fatalf("default is the last 30 days up to today: %+v, %v", rep, err)
	}
	if rep.Totals.Sales != 0 || rep.Totals.AverageSale != 0 {
		t.Errorf("no sales: %+v", rep.Totals)
	}
	for _, d := range rep.Days {
		if d.Sales != 0 || d.Revenue != 0 {
			t.Errorf("empty database but %+v", d)
		}
	}
	if rep, err := svc.DailySales(ctx, "", "2026-06-15", ""); err != nil || rep.From != "2026-05-17" || len(rep.Days) != 30 {
		t.Errorf("only `to` given: from should be 29 days earlier: %+v, %v", rep, err)
	}
	if rep, err := svc.DailySales(ctx, "2026-12-25", "", ""); err != nil || rep.To != "2026-12-30" || len(rep.Days) != 6 {
		t.Errorf("only `from` given: to should be today: %+v, %v", rep, err)
	}
	if rep, err := svc.DailySales(ctx, "2026-12-01", "2026-12-01", ""); err != nil || len(rep.Days) != 1 {
		t.Errorf("a single day should work: %+v, %v", rep, err)
	}
	// "today" depends on the zone: 20:00 UTC on the 30th is already the 31st in Colombo
	late := svc.WithClock(func() time.Time { return time.Date(2026, 12, 30, 20, 0, 0, 0, time.UTC) })
	if rep, err := late.DailySales(ctx, "", "", "Asia/Colombo"); err != nil || rep.To != "2026-12-31" {
		t.Errorf("today in Colombo is 31 Dec: %+v, %v", rep, err)
	}
}

func TestDailySalesReportRefusesBadInput(t *testing.T) {
	e := newEnv(t)
	svc := e.reportService()
	cases := map[string][3]string{
		"from after to":      {"2026-12-30", "2026-12-01", ""},
		"bad from":           {"yesterday", "2026-12-30", ""},
		"bad to":             {"2026-12-01", "31/12/2026", ""},
		"more than 366 days": {"2025-12-01", "2026-12-30", ""},
		"unknown time zone":  {"2026-12-01", "2026-12-30", "Mars/Olympus"},
	}
	for name, c := range cases {
		_, err := svc.DailySales(context.Background(), c[0], c[1], c[2])
		var verr *service.ValidationError
		if !errors.As(err, &verr) {
			t.Errorf("%s: want a ValidationError, got %v", name, err)
		}
	}
	if _, err := svc.DailySales(context.Background(), "2025-12-30", "2026-12-30", ""); err != nil {
		t.Errorf("exactly 366 days is allowed: %v", err)
	}
}

func TestLowStockReport(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	mk := func(name string, reorder int, active bool) bson.ObjectID {
		d := models.Drug{ID: bson.NewObjectID(), Name: name, GenericName: name, Category: "Cat", Unit: "tablet", ReorderLevel: reorder, Active: active, CreatedAt: alertNow}
		if _, err := e.db.Collection(models.ColDrugs).InsertOne(ctx, d); err != nil {
			t.Fatal(err)
		}
		return d.ID
	}
	short := mk("Short", 10, true)
	atLevel := mk("AtLevel", 10, true)
	plenty := mk("Plenty", 10, true)
	retired := mk("Retired", 10, false)
	onlyExpired := mk("OnlyExpired", 5, true)
	none := mk("NoBatches", 3, true)

	e.batchAt(short, "S1", 4, 100, atDay(60))
	e.batchAt(atLevel, "A1", 10, 100, atDay(60))
	e.batchAt(plenty, "P1", 50, 100, atDay(60))
	e.batchAt(retired, "R1", 1, 100, atDay(60))
	e.batchAt(onlyExpired, "X1", 20, 100, atDay(-3)) // expired units do not count as available
	e.batchAt(onlyExpired, "X2", 3, 100, atDay(30))
	_ = none

	rep, err := e.reportService().LowStock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]models.LowStockRow{}
	order := []string{}
	for _, r := range rep.Items {
		got[r.Name] = r
		order = append(order, r.Name)
	}
	if rep.Total != 4 || len(rep.Items) != 4 {
		t.Fatalf("want Short, AtLevel, OnlyExpired and NoBatches: %v", order)
	}
	if _, in := got["Plenty"]; in {
		t.Error("a drug with plenty of stock is not low")
	}
	if _, in := got["Retired"]; in {
		t.Error("a deactivated drug is not reported")
	}
	if r := got["Short"]; r.Available != 4 || r.Shortfall != 6 || r.ReorderLevel != 10 {
		t.Errorf("Short: %+v", r)
	}
	if r := got["AtLevel"]; r.Available != 10 || r.Shortfall != 0 {
		t.Errorf("a drug exactly at its level is low with shortfall 0: %+v", r)
	}
	if r := got["OnlyExpired"]; r.Available != 3 || r.Expired != 20 || r.Shortfall != 2 {
		t.Errorf("OnlyExpired: %+v", r)
	}
	if r := got["NoBatches"]; r.Available != 0 || r.Shortfall != 3 {
		t.Errorf("NoBatches: %+v", r)
	}
	if order[0] != "NoBatches" || order[3] != "AtLevel" { // emptiest first
		t.Errorf("should be emptiest first, got %v", order)
	}
}

func TestExpiredStockReport(t *testing.T) {
	e := newEnv(t)
	seedAlertBatches(e)
	rep, err := e.reportService().Expired(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Items) != 2 || rep.Total != 2 || rep.TotalUnits != 15 || rep.TotalValue != 3500 {
		t.Fatalf("%d rows, totals %+v", len(rep.Items), rep.AlertTotals)
	}
	if rep.Items[0].BatchNo != "EXP-OLD" || rep.Items[0].DaysLeft != -29 || rep.Items[0].Value != 2000 || rep.Items[0].DrugName != "Paracetamol" {
		t.Errorf("first row: %+v", rep.Items[0])
	}
}
