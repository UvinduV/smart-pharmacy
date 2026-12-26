package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
)

const maxSaleLines = 100

var ErrStockChanged = errors.New("stock changed while the sale was being made; please try again")

// InsufficientStockError says which drug could not be supplied and how much is really sellable.
type InsufficientStockError struct {
	Drug      string
	Requested int
	Available int
}

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("not enough stock for %s: requested %d, available %d", e.Drug, e.Requested, e.Available)
}

type SaleService struct {
	sales *repository.SaleRepository
	drugs *repository.DrugRepository
}

func NewSaleService(sales *repository.SaleRepository, drugs *repository.DrugRepository) *SaleService {
	return &SaleService{sales: sales, drugs: drugs}
}

type SaleLineInput struct {
	DrugID   string
	Quantity int
}

type CreateSaleInput struct {
	Items          []SaleLineInput
	PrescriptionID string // optional
}

type saleLine struct {
	drugID   bson.ObjectID
	quantity int
}

// Create sells the items and returns the saved sale. It is ONE transaction:
//
//  1. For each drug, take the batches that have stock and have not expired, earliest expiry first (FEFO).
//  2. Take stock from the first batch, then the next, until the quantity is covered. Each batch is
//     reduced with a conditional update (quantity >= amount), so stock can never go negative.
//  3. Save the sale with the batches used and the next invoice number.
//
// If anything fails (not enough stock, a batch changed, a database error) the whole sale is rolled
// back: no stock is taken and no invoice number is used.
func (s *SaleService) Create(ctx context.Context, cashier *models.User, in CreateSaleInput) (*models.Sale, error) {
	lines, err := mergeSaleLines(in.Items)
	if err != nil {
		return nil, err
	}

	ids := make([]bson.ObjectID, len(lines))
	for i, l := range lines {
		ids[i] = l.drugID
	}
	drugs, err := s.drugs.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, l := range lines {
		d, ok := drugs[l.drugID]
		if !ok {
			return nil, itemError(i, &ValidationError{"drug_id does not match any drug"})
		}
		if !d.Active {
			return nil, itemError(i, &ValidationError{d.Name + " is deactivated and cannot be sold"})
		}
	}

	var rxID *bson.ObjectID
	if in.PrescriptionID != "" {
		id, err := bson.ObjectIDFromHex(in.PrescriptionID)
		if err != nil {
			return nil, &ValidationError{"prescription_id is not a valid id"}
		}
		ok, err := s.sales.PrescriptionExists(ctx, id)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, &ValidationError{"prescription_id does not match any prescription"}
		}
		rxID = &id
	}

	now := time.Now().UTC()
	res, err := s.sales.InTransaction(ctx, func(ctx context.Context) (any, error) {
		return s.sell(ctx, cashier, lines, drugs, rxID, now)
	})
	if err != nil {
		return nil, err
	}
	return res.(*models.Sale), nil
}

// sell runs inside the transaction. It may run more than once, so it builds a fresh sale each time.
func (s *SaleService) sell(ctx context.Context, cashier *models.User, lines []saleLine, drugs map[bson.ObjectID]models.Drug, rxID *bson.ObjectID, now time.Time) (*models.Sale, error) {
	sale := &models.Sale{CashierID: cashier.ID, PrescriptionID: rxID, CreatedAt: now, Items: []models.SaleItem{}}

	for _, l := range lines {
		batches, err := s.sales.FindSellableBatches(ctx, l.drugID, now)
		if err != nil {
			return nil, err
		}
		allocs, shortBy := allocate(batches, l.quantity)
		if shortBy > 0 {
			return nil, &InsufficientStockError{Drug: drugs[l.drugID].Name, Requested: l.quantity, Available: l.quantity - shortBy}
		}
		for _, a := range allocs {
			ok, err := s.sales.DeductBatch(ctx, a.Batch.ID, a.Take)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, ErrStockChanged
			}
		}
		sale.Items = append(sale.Items, saleItems(l.drugID, allocs)...)
	}

	for _, it := range sale.Items {
		sale.Total += int64(it.Quantity) * it.UnitPrice
	}
	seq, err := s.sales.NextInvoiceSeq(ctx)
	if err != nil {
		return nil, err
	}
	sale.InvoiceNo = fmt.Sprintf("INV-%06d", seq)
	if err := s.sales.InsertSale(ctx, sale); err != nil {
		return nil, err
	}
	return sale, nil
}

// ---------- pure helpers (no database) ----------

type allocation struct {
	Batch models.Batch
	Take  int
}

// allocate takes qty units from the batches in the order given (the caller sorts by expiry).
// It returns what to take from each batch, and how many units are still missing (0 = fully covered).
func allocate(batches []models.Batch, qty int) ([]allocation, int) {
	var out []allocation
	remaining := qty
	for _, b := range batches {
		if remaining == 0 {
			break
		}
		if b.Quantity <= 0 {
			continue
		}
		take := min(b.Quantity, remaining)
		out = append(out, allocation{Batch: b, Take: take})
		remaining -= take
	}
	return out, remaining
}

// saleItems turns the batches used for one drug into sale items. A sale item has one unit price, so
// batches with different sell prices become separate items; batches with the same price share one.
func saleItems(drugID bson.ObjectID, allocs []allocation) []models.SaleItem {
	var items []models.SaleItem
	index := map[int64]int{} // unit price -> position in items
	for _, a := range allocs {
		i, ok := index[a.Batch.SellPrice]
		if !ok {
			items = append(items, models.SaleItem{DrugID: drugID, UnitPrice: a.Batch.SellPrice, Batches: []models.BatchUse{}})
			i = len(items) - 1
			index[a.Batch.SellPrice] = i
		}
		items[i].Quantity += a.Take
		items[i].Batches = append(items[i].Batches, models.BatchUse{BatchID: a.Batch.ID, Quantity: a.Take})
	}
	return items
}

// mergeSaleLines validates the cart and adds up repeated drugs (the same drug on two lines becomes one).
func mergeSaleLines(in []SaleLineInput) ([]saleLine, error) {
	if len(in) == 0 || len(in) > maxSaleLines {
		return nil, &ValidationError{fmt.Sprintf("a sale needs 1 to %d items", maxSaleLines)}
	}
	var lines []saleLine
	index := map[bson.ObjectID]int{}
	for i, l := range in {
		id, err := bson.ObjectIDFromHex(l.DrugID)
		if err != nil {
			return nil, itemError(i, &ValidationError{"drug_id is not a valid id"})
		}
		if l.Quantity < 1 || l.Quantity > maxQuantity {
			return nil, itemError(i, &ValidationError{"quantity must be between 1 and 1000000"})
		}
		if at, ok := index[id]; ok {
			lines[at].quantity += l.Quantity
			if lines[at].quantity > maxQuantity {
				return nil, itemError(i, &ValidationError{"total quantity for this drug is too large"})
			}
			continue
		}
		index[id] = len(lines)
		lines = append(lines, saleLine{drugID: id, quantity: l.Quantity})
	}
	return lines, nil
}
