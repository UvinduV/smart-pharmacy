package service_test

// Prescriptions and sales: a prescription is dispensed by a sale, exactly once.
// Same throwaway-database setup as the other integration tests (skipped if MongoDB is not running).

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

func (e *env) prescription(status models.PrescriptionStatus) bson.ObjectID {
	e.t.Helper()
	rx := models.Prescription{
		ID: bson.NewObjectID(), PatientID: bson.NewObjectID(), DoctorName: "Dr Test",
		Items: []models.PrescriptionItem{}, Warnings: []models.Warning{}, Status: status,
		CreatedBy: bson.NewObjectID(), CreatedAt: time.Now().UTC(),
	}
	if _, err := e.db.Collection(models.ColPrescriptions).InsertOne(context.Background(), rx); err != nil {
		e.t.Fatal(err)
	}
	return rx.ID
}

func (e *env) rxStatus(id bson.ObjectID) models.PrescriptionStatus {
	e.t.Helper()
	var rx models.Prescription
	if err := e.db.Collection(models.ColPrescriptions).FindOne(context.Background(), bson.M{"_id": id}).Decode(&rx); err != nil {
		e.t.Fatal(err)
	}
	return rx.Status
}

func (e *env) sellFor(rx bson.ObjectID, items ...service.SaleLineInput) (*models.SaleView, error) {
	return e.sales.Create(context.Background(), e.cashier, service.CreateSaleInput{Items: items, PrescriptionID: rx.Hex()})
}

func TestSaleDispensesAPrescriptionOnce(t *testing.T) {
	e := newEnv(t)
	drug := e.drug("Amoxicillin", true)
	b := e.batch(drug, "B1", 50, 100, 90)
	rx := e.prescription(models.RxPending)

	s, err := e.sellFor(rx, line(drug, 5))
	if err != nil {
		t.Fatal(err)
	}
	if s.PrescriptionID == nil || *s.PrescriptionID != rx {
		t.Errorf("the sale should record the prescription: %+v", s.PrescriptionID)
	}
	if e.rxStatus(rx) != models.RxDispensed {
		t.Errorf("status = %s, want dispensed", e.rxStatus(rx))
	}

	// the second sale for the same prescription is refused and takes no stock
	if _, err := e.sellFor(rx, line(drug, 5)); !errors.Is(err, service.ErrPrescriptionNotPending) {
		t.Fatalf("want ErrPrescriptionNotPending, got %v", err)
	}
	if e.qty(b) != 45 || e.count(models.ColSales) != 1 {
		t.Errorf("stock = %d (want 45), sales = %d (want 1)", e.qty(b), e.count(models.ColSales))
	}
}

func TestCancelledPrescriptionCannotBeDispensed(t *testing.T) {
	e := newEnv(t)
	drug := e.drug("Aspirin", true)
	b := e.batch(drug, "B1", 10, 100, 90)
	rx := e.prescription(models.RxCancelled)

	if _, err := e.sellFor(rx, line(drug, 1)); !errors.Is(err, service.ErrPrescriptionNotPending) {
		t.Fatalf("want ErrPrescriptionNotPending, got %v", err)
	}
	if e.qty(b) != 10 {
		t.Error("no stock may be taken")
	}
}

func TestFailedSaleLeavesThePrescriptionPending(t *testing.T) {
	e := newEnv(t)
	drug := e.drug("Scarce", true)
	e.batch(drug, "B1", 2, 100, 90)
	rx := e.prescription(models.RxPending)

	var short *service.InsufficientStockError
	if _, err := e.sellFor(rx, line(drug, 5)); !errors.As(err, &short) {
		t.Fatalf("want InsufficientStockError, got %v", err)
	}
	if e.rxStatus(rx) != models.RxPending {
		t.Fatalf("a sale that failed must not use up the prescription, status = %s", e.rxStatus(rx))
	}
	// and it can still be dispensed afterwards
	if _, err := e.sellFor(rx, line(drug, 2)); err != nil {
		t.Fatalf("the prescription should still be usable: %v", err)
	}
}

// 20 customers try to dispense the same prescription at the same moment: only one may succeed.
func TestSamePrescriptionCannotBeDispensedTwiceAtOnce(t *testing.T) {
	e := newEnv(t)
	drug := e.drug("Metformin", true)
	b := e.batch(drug, "B1", 100, 100, 90)
	rx := e.prescription(models.RxPending)

	carts := make([][]service.SaleLineInput, 20)
	for i := range carts {
		carts[i] = []service.SaleLineInput{line(drug, 4)}
	}
	// reuse the stampede helper, but every cart carries the prescription
	results := make([]result, len(carts))
	start := make(chan struct{})
	done := make(chan struct{}, len(carts))
	for i, cart := range carts {
		go func() {
			<-start
			s, err := e.sellFor(rx, cart...)
			results[i] = result{s, err}
			done <- struct{}{}
		}()
	}
	close(start)
	for range carts {
		<-done
	}

	okCount := 0
	for _, r := range results {
		switch {
		case r.err == nil:
			okCount++
		case errors.Is(r.err, service.ErrPrescriptionNotPending):
		default:
			t.Errorf("unexpected failure: %v", r.err)
		}
	}
	if okCount != 1 {
		t.Fatalf("exactly one sale may dispense the prescription, got %d", okCount)
	}
	if e.qty(b) != 96 {
		t.Errorf("stock = %d, want 96 (stock taken once)", e.qty(b))
	}
	e.checkInvoices(1)
}

// The list shows how many warnings a prescription has and whether any is severe. Nothing creates
// warnings yet (the AI service comes later), so this saves prescriptions with warnings directly.
func TestPrescriptionListShowsWarningCounts(t *testing.T) {
	e := newEnv(t)
	patient := models.Patient{ID: bson.NewObjectID(), Name: "Test Patient", Phone: "0770001111"}
	if _, err := e.db.Collection(models.ColPatients).InsertOne(context.Background(), patient); err != nil {
		t.Fatal(err)
	}
	add := func(doctor string, warnings []models.Warning, at time.Time) {
		rx := models.Prescription{
			ID: bson.NewObjectID(), PatientID: patient.ID, DoctorName: doctor,
			Items:    []models.PrescriptionItem{{DrugID: bson.NewObjectID()}, {DrugID: bson.NewObjectID()}},
			Warnings: warnings, Status: models.RxPending, CreatedBy: bson.NewObjectID(), CreatedAt: at,
		}
		if _, err := e.db.Collection(models.ColPrescriptions).InsertOne(context.Background(), rx); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	add("Dr None", []models.Warning{}, now.Add(-3*time.Minute))
	add("Dr Mild", []models.Warning{{DrugA: "a", DrugB: "b", Severity: models.SeverityMild}}, now.Add(-2*time.Minute))
	add("Dr Severe", []models.Warning{
		{DrugA: "warfarin", DrugB: "aspirin", Severity: models.SeveritySevere},
		{DrugA: "c", DrugB: "d", Severity: models.SeverityModerate},
	}, now.Add(-1*time.Minute))
	// an old record with no warnings field at all must not break the list
	if _, err := e.db.Collection(models.ColPrescriptions).InsertOne(context.Background(), bson.M{
		"_id": bson.NewObjectID(), "patient_id": patient.ID, "doctor_name": "Dr Old", "items": bson.A{},
		"status": "pending", "created_by": bson.NewObjectID(), "created_at": now.Add(-4 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	rows, total, err := repository.NewPrescriptionRepository(e.db).List(context.Background(), repository.PrescriptionFilter{}, 0, 20)
	if err != nil || total != 4 || len(rows) != 4 {
		t.Fatalf("total=%d rows=%d err=%v", total, len(rows), err)
	}
	want := []struct {
		doctor string
		count  int
		severe bool
	}{{"Dr Severe", 2, true}, {"Dr Mild", 1, false}, {"Dr None", 0, false}, {"Dr Old", 0, false}} // newest first
	for i, w := range want {
		r := rows[i]
		if r.DoctorName != w.doctor || r.WarningCount != w.count || r.HasSevere != w.severe || r.PatientName != "Test Patient" || r.ItemCount != 2 && w.doctor != "Dr Old" {
			t.Errorf("row %d: %+v, want %+v", i, r, w)
		}
	}
}
