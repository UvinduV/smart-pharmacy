package service_test

// Expiry alerts against a real MongoDB in a throwaway database, with the clock fixed so the day
// boundaries can be checked exactly. Skipped if MongoDB is not running.

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

// 30 Dec 2026, 10:00 UTC. Batches expire at midnight at the start of their expiry date.
var alertNow = time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

func atDay(offset int) time.Time {
	return time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, offset)
}

func (e *env) batchAt(drug bson.ObjectID, no string, qty int, cost int64, expiry time.Time) {
	e.t.Helper()
	b := models.Batch{
		ID: bson.NewObjectID(), DrugID: drug, BatchNo: no, InitialQuantity: qty, Quantity: qty,
		CostPrice: cost, SellPrice: cost * 2, ExpiryDate: expiry, ReceivedAt: alertNow.AddDate(0, 0, -100),
	}
	if _, err := e.db.Collection(models.ColBatches).InsertOne(context.Background(), b); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) alertService() *service.AlertService {
	return service.NewAlertService(repository.NewAlertRepository(e.db)).WithClock(func() time.Time { return alertNow })
}

func batchNos(p *service.AlertPage) []string {
	out := make([]string, len(p.Alerts))
	for i, a := range p.Alerts {
		out[i] = a.BatchNo
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func seedAlertBatches(e *env) bson.ObjectID {
	drug := e.drug("Paracetamol", true)
	e.batchAt(drug, "GONE-EMPTY", 0, 100, atDay(-40)) // expired but empty: never an alert
	e.batchAt(drug, "EXP-OLD", 10, 200, atDay(-29))   // expired 29 days ago
	e.batchAt(drug, "EXP-TODAY", 5, 300, atDay(0))    // expires at midnight today: already expired
	e.batchAt(drug, "D1", 4, 100, atDay(1))
	e.batchAt(drug, "D30", 6, 100, atDay(30)) // last day of the 30-day window
	e.batchAt(drug, "D31", 7, 100, atDay(31)) // first day of the 60-day window
	e.batchAt(drug, "D60", 8, 100, atDay(60))
	e.batchAt(drug, "D90", 9, 100, atDay(90))
	e.batchAt(drug, "D91", 3, 100, atDay(91)) // outside 90 days
	e.batchAt(drug, "FAR", 50, 100, atDay(500))
	return drug
}

func TestExpiryWindows(t *testing.T) {
	e := newEnv(t)
	seedAlertBatches(e)
	svc := e.alertService()
	ctx := context.Background()

	cases := []struct {
		days int
		want []string
	}{
		{30, []string{"D1", "D30"}},
		{60, []string{"D1", "D30", "D31", "D60"}},
		{90, []string{"D1", "D30", "D31", "D60", "D90"}},
		{365, []string{"D1", "D30", "D31", "D60", "D90", "D91"}},
		{0, []string{"D1", "D30"}}, // default is 30
	}
	for _, c := range cases {
		p, err := svc.Expiring(ctx, c.days, 0, 0)
		if err != nil {
			t.Fatalf("days=%d: %v", c.days, err)
		}
		if got := batchNos(p); !equal(got, c.want) {
			t.Errorf("days=%d: got %v, want %v", c.days, got, c.want)
		}
		if p.Total != len(c.want) {
			t.Errorf("days=%d: total = %d, want %d", c.days, p.Total, len(c.want))
		}
	}
}

func TestExpiredAlerts(t *testing.T) {
	e := newEnv(t)
	seedAlertBatches(e)
	p, err := e.alertService().Expired(context.Background(), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := batchNos(p); !equal(got, []string{"EXP-OLD", "EXP-TODAY"}) {
		t.Fatalf("got %v, want [EXP-OLD EXP-TODAY] (empty batches are not alerts, and a batch that expires at midnight today is expired)", got)
	}
	if p.Alerts[0].DaysLeft != -29 || p.Alerts[1].DaysLeft != 0 {
		t.Errorf("days_left = %d and %d, want -29 and 0", p.Alerts[0].DaysLeft, p.Alerts[1].DaysLeft)
	}
	// totals: 10 + 5 units; value 10x200 + 5x300 = 3500
	if p.Total != 2 || p.TotalUnits != 15 || p.TotalValue != 3500 {
		t.Errorf("totals = %d batches, %d units, %d value; want 2, 15, 3500", p.Total, p.TotalUnits, p.TotalValue)
	}
	if p.Alerts[0].Value != 2000 || p.Alerts[0].DrugName != "Paracetamol" || p.Alerts[0].Quantity != 10 {
		t.Errorf("first row: %+v", p.Alerts[0])
	}
}

func TestExpiringRowsAndTotals(t *testing.T) {
	e := newEnv(t)
	seedAlertBatches(e)
	p, err := e.alertService().Expiring(context.Background(), 30, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if p.Days != 30 || p.Alerts[0].DaysLeft != 1 || p.Alerts[1].DaysLeft != 30 {
		t.Errorf("days=%d, days_left %d and %d; want 30, 1 and 30", p.Days, p.Alerts[0].DaysLeft, p.Alerts[1].DaysLeft)
	}
	// D1: 4 x 100, D30: 6 x 100
	if p.TotalUnits != 10 || p.TotalValue != 1000 {
		t.Errorf("totals: %d units, %d value; want 10, 1000", p.TotalUnits, p.TotalValue)
	}
}

func TestAlertPagingKeepsTotalsForEverything(t *testing.T) {
	e := newEnv(t)
	seedAlertBatches(e)
	p, err := e.alertService().Expiring(context.Background(), 90, 2, 2) // page 2, 2 per page
	if err != nil {
		t.Fatal(err)
	}
	if got := batchNos(p); !equal(got, []string{"D31", "D60"}) {
		t.Errorf("page 2: got %v, want [D31 D60]", got)
	}
	if p.Total != 5 || p.TotalUnits != 4+6+7+8+9 || p.Page != 2 || p.Limit != 2 {
		t.Errorf("totals must cover all 5 batches: %+v", p.AlertTotals)
	}
	past, _ := e.alertService().Expiring(context.Background(), 90, 9, 2)
	if len(past.Alerts) != 0 || past.Total != 5 {
		t.Errorf("a page past the end is empty but the total stays: %+v", past)
	}
}

func TestAlertsWithNothingToReport(t *testing.T) {
	e := newEnv(t)
	svc := e.alertService()
	for name, run := range map[string]func() (*service.AlertPage, error){
		"expiring": func() (*service.AlertPage, error) { return svc.Expiring(context.Background(), 30, 0, 0) },
		"expired":  func() (*service.AlertPage, error) { return svc.Expired(context.Background(), 0, 0) },
	} {
		p, err := run()
		if err != nil || p.Alerts == nil || len(p.Alerts) != 0 || p.Total != 0 || p.TotalValue != 0 {
			t.Errorf("%s: %+v, %v (want an empty list, not null)", name, p, err)
		}
	}
}

func TestAlertDaysMustBeReasonable(t *testing.T) {
	e := newEnv(t)
	for _, days := range []int{-1, 366, 100000} {
		_, err := e.alertService().Expiring(context.Background(), days, 0, 0)
		var verr *service.ValidationError
		if err == nil || !asValidation(err, &verr) {
			t.Errorf("days=%d should be refused, got %v", days, err)
		}
	}
	if _, err := e.alertService().Expiring(context.Background(), 365, 0, 0); err != nil {
		t.Errorf("365 should be allowed: %v", err)
	}
}

func TestAlertForADrugThatWasRemoved(t *testing.T) {
	e := newEnv(t)
	e.batchAt(bson.NewObjectID(), "ORPHAN", 3, 100, atDay(5)) // its drug does not exist
	p, err := e.alertService().Expiring(context.Background(), 30, 0, 0)
	if err != nil || len(p.Alerts) != 1 || p.Alerts[0].DrugName != "" {
		t.Fatalf("%+v, %v", p, err)
	}
}

func asValidation(err error, target **service.ValidationError) bool {
	v, ok := err.(*service.ValidationError)
	if ok {
		*target = v
	}
	return ok
}
