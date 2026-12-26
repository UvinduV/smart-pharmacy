package service_test

// These tests run the real sale transaction against MongoDB, in a throwaway database that is
// dropped afterwards (your real data is never touched). MongoDB must be running as a replica set
// (docker compose up -d). If it is not reachable the tests are skipped.
//
// Set MONGO_TEST_URI to use another server.

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"pharmacy/internal/database"
	"pharmacy/internal/models"
	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

type env struct {
	t       *testing.T
	db      *mongo.Database
	sales   *service.SaleService
	cashier *models.User
}

func newEnv(t *testing.T) *env {
	t.Helper()
	uri := os.Getenv("MONGO_TEST_URI")
	if uri == "" {
		uri = "mongodb://localhost:27017/?replicaSet=rs0&directConnection=true"
	}
	client, err := database.Connect(context.Background(), uri)
	if err != nil {
		t.Skipf("MongoDB not reachable, skipping: %v", err)
	}
	db := client.Database("pharmacy_test_" + bson.NewObjectID().Hex())
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = client.Disconnect(context.Background())
	})
	e := &env{
		t: t, db: db,
		sales:   service.NewSaleService(repository.NewSaleRepository(db), repository.NewDrugRepository(db), repository.NewUserRepository(db)),
		cashier: &models.User{ID: bson.NewObjectID(), Role: models.RoleCashier, Active: true},
	}
	// the invoice counter, as the seed program creates it
	if _, err := db.Collection(models.ColCounters).InsertOne(context.Background(), models.Counter{ID: "invoice", Seq: 0}); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) drug(name string, active bool) bson.ObjectID {
	e.t.Helper()
	d := models.Drug{ID: bson.NewObjectID(), Name: name, GenericName: name, Active: active, CreatedAt: time.Now()}
	if _, err := e.db.Collection(models.ColDrugs).InsertOne(context.Background(), d); err != nil {
		e.t.Fatal(err)
	}
	return d.ID
}

// batch adds a batch that expires in `days` days (negative = already expired).
func (e *env) batch(drug bson.ObjectID, no string, qty int, price int64, days int) bson.ObjectID {
	e.t.Helper()
	b := models.Batch{
		ID: bson.NewObjectID(), DrugID: drug, BatchNo: no, InitialQuantity: qty, Quantity: qty,
		SellPrice: price, ExpiryDate: time.Now().UTC().AddDate(0, 0, days), ReceivedAt: time.Now().UTC().AddDate(0, 0, -10),
	}
	if _, err := e.db.Collection(models.ColBatches).InsertOne(context.Background(), b); err != nil {
		e.t.Fatal(err)
	}
	return b.ID
}

func (e *env) qty(batch bson.ObjectID) int {
	e.t.Helper()
	var b models.Batch
	if err := e.db.Collection(models.ColBatches).FindOne(context.Background(), bson.M{"_id": batch}).Decode(&b); err != nil {
		e.t.Fatal(err)
	}
	return b.Quantity
}

func (e *env) count(col string) int64 {
	e.t.Helper()
	n, err := e.db.Collection(col).CountDocuments(context.Background(), bson.M{})
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) counter() int64 {
	e.t.Helper()
	var c models.Counter
	if err := e.db.Collection(models.ColCounters).FindOne(context.Background(), bson.M{"_id": "invoice"}).Decode(&c); err != nil {
		e.t.Fatal(err)
	}
	return c.Seq
}

func (e *env) sell(items ...service.SaleLineInput) (*models.SaleView, error) {
	return e.sales.Create(context.Background(), e.cashier, service.CreateSaleInput{Items: items})
}

func line(drug bson.ObjectID, qty int) service.SaleLineInput {
	return service.SaleLineInput{DrugID: drug.Hex(), Quantity: qty}
}

func TestSaleTakesStockAndNumbersInvoices(t *testing.T) {
	e := newEnv(t)
	drug := e.drug("Paracetamol", true)
	b := e.batch(drug, "B1", 100, 250, 200)

	s1, err := e.sell(line(drug, 10))
	if err != nil {
		t.Fatal(err)
	}
	if s1.InvoiceNo != "INV-000001" || s1.Total != 2500 || s1.Cashier.ID != e.cashier.ID {
		t.Errorf("unexpected sale: %+v", s1)
	}
	if len(s1.Items) != 1 || s1.Items[0].Quantity != 10 || s1.Items[0].Batches[0].BatchID != b {
		t.Errorf("unexpected items: %+v", s1.Items)
	}
	if got := e.qty(b); got != 90 {
		t.Errorf("stock = %d, want 90", got)
	}

	s2, err := e.sell(line(drug, 5))
	if err != nil || s2.InvoiceNo != "INV-000002" {
		t.Fatalf("second sale: %+v, %v", s2, err)
	}
	if e.count(models.ColSales) != 2 {
		t.Error("both sales should be saved")
	}
}

func TestSaleUsesEarliestExpiryFirstAndSpansBatches(t *testing.T) {
	e := newEnv(t)
	drug := e.drug("Amoxicillin", true)
	late := e.batch(drug, "LATE", 10, 200, 300) // inserted first, but expires last
	soon := e.batch(drug, "SOON", 5, 200, 30)   // expires first
	mid := e.batch(drug, "MID", 10, 200, 100)

	s, err := e.sell(line(drug, 8))
	if err != nil {
		t.Fatal(err)
	}
	if e.qty(soon) != 0 || e.qty(mid) != 7 || e.qty(late) != 10 {
		t.Errorf("stock after: soon=%d mid=%d late=%d, want 0, 7, 10", e.qty(soon), e.qty(mid), e.qty(late))
	}
	uses := s.Items[0].Batches
	if len(s.Items) != 1 || len(uses) != 2 || uses[0].BatchID != soon || uses[0].Quantity != 5 || uses[1].BatchID != mid || uses[1].Quantity != 3 {
		t.Errorf("sale should record SOON(5) then MID(3): %+v", s.Items)
	}
}

func TestBatchesWithDifferentPricesBecomeSeparateItems(t *testing.T) {
	e := newEnv(t)
	drug := e.drug("Ibuprofen", true)
	e.batch(drug, "OLD", 3, 100, 30) // cheaper, sold first
	e.batch(drug, "NEW", 10, 150, 90)

	s, err := e.sell(line(drug, 5))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Items) != 2 || s.Items[0].UnitPrice != 100 || s.Items[0].Quantity != 3 || s.Items[1].UnitPrice != 150 || s.Items[1].Quantity != 2 {
		t.Fatalf("items: %+v", s.Items)
	}
	if want := int64(3*100 + 2*150); s.Total != want {
		t.Errorf("total = %d, want %d", s.Total, want)
	}
}

func TestExpiredBatchesAreNeverSold(t *testing.T) {
	e := newEnv(t)
	drug := e.drug("Cetirizine", true)
	expired := e.batch(drug, "EXP", 100, 100, -5)
	good := e.batch(drug, "OK", 3, 100, 60)

	_, err := e.sell(line(drug, 5))
	var short *service.InsufficientStockError
	if !errors.As(err, &short) || short.Available != 3 || short.Requested != 5 || short.Drug != "Cetirizine" {
		t.Fatalf("want an InsufficientStockError (available 3), got %v", err)
	}
	if e.qty(expired) != 100 || e.qty(good) != 3 {
		t.Error("a refused sale must not change any stock")
	}
	if _, err := e.sell(line(drug, 3)); err != nil {
		t.Fatalf("selling exactly what is sellable should work: %v", err)
	}
	if e.qty(expired) != 100 {
		t.Error("the expired batch must stay untouched")
	}
}

func TestFailedSaleRollsBackEverything(t *testing.T) {
	e := newEnv(t)
	plenty := e.drug("Plenty", true)
	scarce := e.drug("Scarce", true)
	b1 := e.batch(plenty, "P1", 50, 100, 90)
	b2 := e.batch(scarce, "S1", 2, 100, 90)

	// first item is fine and would be deducted, second item cannot be covered
	_, err := e.sell(line(plenty, 10), line(scarce, 5))
	var short *service.InsufficientStockError
	if !errors.As(err, &short) || short.Drug != "Scarce" {
		t.Fatalf("want InsufficientStockError for Scarce, got %v", err)
	}
	if e.qty(b1) != 50 || e.qty(b2) != 2 {
		t.Errorf("rollback failed: plenty=%d (want 50), scarce=%d (want 2)", e.qty(b1), e.qty(b2))
	}
	if e.count(models.ColSales) != 0 {
		t.Error("no sale may be saved")
	}
	if e.counter() != 0 {
		t.Errorf("the invoice number must not be used up, counter = %d", e.counter())
	}
	// the next good sale still gets INV-000001: no gap
	if s, err := e.sell(line(plenty, 1)); err != nil || s.InvoiceNo != "INV-000001" {
		t.Fatalf("next sale: %+v, %v", s, err)
	}
}

func TestRepeatedDrugLinesAreAddedTogether(t *testing.T) {
	e := newEnv(t)
	drug := e.drug("Aspirin", true)
	b := e.batch(drug, "A1", 20, 100, 90)

	s, err := e.sell(line(drug, 3), line(drug, 4))
	if err != nil || len(s.Items) != 1 || s.Items[0].Quantity != 7 || e.qty(b) != 13 {
		t.Fatalf("%+v, %v, stock %d", s, err, e.qty(b))
	}
}

func TestSaleRefusesBadInput(t *testing.T) {
	e := newEnv(t)
	live := e.drug("Live", true)
	dead := e.drug("Dead", false)
	e.batch(live, "L1", 10, 100, 90)
	e.batch(dead, "D1", 10, 100, 90)

	cases := map[string][]service.SaleLineInput{
		"empty cart":    {},
		"unknown drug":  {line(bson.NewObjectID(), 1)},
		"inactive drug": {line(dead, 1)},
		"quantity zero": {{DrugID: live.Hex(), Quantity: 0}},
		"bad drug id":   {{DrugID: "zzz", Quantity: 1}},
	}
	for name, items := range cases {
		_, err := e.sell(items...)
		var verr *service.ValidationError
		if !errors.As(err, &verr) {
			t.Errorf("%s: want a ValidationError, got %v", name, err)
		}
	}
	if e.count(models.ColSales) != 0 || e.counter() != 0 {
		t.Error("refused sales must leave no trace")
	}

	_, err := e.sales.Create(context.Background(), e.cashier, service.CreateSaleInput{
		Items: []service.SaleLineInput{line(live, 1)}, PrescriptionID: bson.NewObjectID().Hex()})
	var verr *service.ValidationError
	if !errors.As(err, &verr) {
		t.Errorf("unknown prescription should be refused, got %v", err)
	}
}
