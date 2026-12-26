package service_test

// B17: many sales at the same moment must never oversell. These use the same throwaway-database
// setup as sale_integration_test.go (they skip themselves if MongoDB is not running).

import (
	"context"
	"errors"
	"sort"
	"sync"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"pharmacy/internal/models"
	"pharmacy/internal/service"
)

type result struct {
	sale *models.SaleView
	err  error
}

// stampede runs every cart at the same moment (they all wait for one starting signal).
func (e *env) stampede(carts [][]service.SaleLineInput) []result {
	e.t.Helper()
	results := make([]result, len(carts))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, cart := range carts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			s, err := e.sell(cart...)
			results[i] = result{s, err}
		}()
	}
	close(start)
	wg.Wait()
	return results
}

// sold counts the units in the successful sales and checks every failure is a clean refusal.
func sold(t *testing.T, results []result) (okCount, refused, stockChanged int, units map[bson.ObjectID]int) {
	t.Helper()
	units = map[bson.ObjectID]int{}
	for _, r := range results {
		var short *service.InsufficientStockError
		switch {
		case r.err == nil:
			okCount++
			for _, it := range r.sale.Items {
				units[it.DrugID] += it.Quantity
			}
		case errors.As(r.err, &short):
			refused++
		case errors.Is(r.err, service.ErrStockChanged):
			stockChanged++
		default:
			t.Errorf("unexpected failure (only clean refusals are allowed): %v", r.err)
		}
	}
	return
}

// checkInvoices: the saved sales match the successful ones, and invoice numbers are unique and
// run 1..N with no gaps (a refused sale must not use up a number).
func (e *env) checkInvoices(okCount int) {
	e.t.Helper()
	cur, err := e.db.Collection(models.ColSales).Find(context.Background(), bson.M{})
	if err != nil {
		e.t.Fatal(err)
	}
	var saved []models.Sale
	if err := cur.All(context.Background(), &saved); err != nil {
		e.t.Fatal(err)
	}
	if len(saved) != okCount {
		e.t.Errorf("saved sales = %d, successful sales = %d", len(saved), okCount)
	}
	nos := make([]string, len(saved))
	for i, s := range saved {
		nos[i] = s.InvoiceNo
	}
	sort.Strings(nos)
	for i, no := range nos {
		if want := "INV-" + pad6(i+1); no != want {
			e.t.Fatalf("invoice numbers are not 1..%d without gaps or repeats: position %d is %s, want %s", okCount, i+1, no, want)
		}
	}
	if got := e.counter(); got != int64(okCount) {
		e.t.Errorf("invoice counter = %d, want %d", got, okCount)
	}
}

func pad6(n int) string {
	s := "000000" + itoa(n)
	return s[len(s)-6:]
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	d := ""
	for ; n > 0; n /= 10 {
		d = string(rune('0'+n%10)) + d
	}
	return d
}

// 60 customers each want 3 units, but only 100 units exist (60 in one batch, 40 in the next).
// Exactly 33 sales can succeed (99 units); the other 27 must be refused; 1 unit stays.
func TestConcurrentSalesNeverOversell(t *testing.T) {
	e := newEnv(t)
	drug := e.drug("Paracetamol", true)
	first := e.batch(drug, "FIRST", 60, 100, 30) // earlier expiry, sold first
	second := e.batch(drug, "SECOND", 40, 100, 90)

	carts := make([][]service.SaleLineInput, 60)
	for i := range carts {
		carts[i] = []service.SaleLineInput{line(drug, 3)}
	}
	results := e.stampede(carts)
	okCount, refused, changed, units := sold(t, results)
	t.Logf("sales ok=%d refused=%d stock_changed=%d", okCount, refused, changed)

	q1, q2 := e.qty(first), e.qty(second)
	if q1 < 0 || q2 < 0 {
		t.Fatalf("STOCK WENT NEGATIVE: first=%d second=%d", q1, q2)
	}
	if okCount != 33 || units[drug] != 99 {
		t.Errorf("successful sales = %d (%d units), want exactly 33 sales (99 units)", okCount, units[drug])
	}
	if remaining := q1 + q2; remaining != 100-units[drug] || remaining != 1 {
		t.Errorf("remaining stock = %d, want 1 (sold %d of 100)", remaining, units[drug])
	}
	if q1 != 0 {
		t.Errorf("the earlier-expiry batch must be emptied first: first=%d second=%d", q1, q2)
	}
	e.checkInvoices(okCount)
}

// Carts that take the same two drugs in opposite order must not deadlock or oversell.
// Each of 60 customers wants 2 of A and 2 of B; 60 units of each exist, so exactly 30 can succeed.
func TestConcurrentMultiItemSalesStayConsistent(t *testing.T) {
	e := newEnv(t)
	a := e.drug("Drug A", true)
	b := e.drug("Drug B", true)
	ba := e.batch(a, "A1", 60, 100, 90)
	bb := e.batch(b, "B1", 60, 100, 90)

	carts := make([][]service.SaleLineInput, 60)
	for i := range carts {
		if i%2 == 0 {
			carts[i] = []service.SaleLineInput{line(a, 2), line(b, 2)}
		} else {
			carts[i] = []service.SaleLineInput{line(b, 2), line(a, 2)} // opposite order
		}
	}
	results := e.stampede(carts)
	okCount, refused, changed, units := sold(t, results)
	t.Logf("sales ok=%d refused=%d stock_changed=%d", okCount, refused, changed)

	qa, qb := e.qty(ba), e.qty(bb)
	if qa < 0 || qb < 0 {
		t.Fatalf("STOCK WENT NEGATIVE: A=%d B=%d", qa, qb)
	}
	if okCount != 30 || qa != 0 || qb != 0 {
		t.Errorf("want 30 sales and both drugs sold out, got %d sales, A left=%d, B left=%d", okCount, qa, qb)
	}
	if units[a] != units[b] || units[a] != 60 {
		t.Errorf("every sale takes the same of A and B: A sold %d, B sold %d, want 60 each", units[a], units[b])
	}
	e.checkInvoices(okCount)
}

// Heavy demand for the very last unit: 40 customers want 1 unit each, 1 unit exists.
func TestConcurrentSalesForTheLastUnit(t *testing.T) {
	e := newEnv(t)
	drug := e.drug("Last One", true)
	b := e.batch(drug, "ONLY", 1, 100, 90)

	carts := make([][]service.SaleLineInput, 40)
	for i := range carts {
		carts[i] = []service.SaleLineInput{line(drug, 1)}
	}
	okCount, _, _, _ := sold(t, e.stampede(carts))
	if got := e.qty(b); got != 0 || okCount != 1 {
		t.Fatalf("exactly one customer must get the last unit: sales ok=%d, stock left=%d", okCount, got)
	}
	e.checkInvoices(okCount)
}
