package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
)

const maxOrderItems = 100

var ErrOrderAlreadyReceived = errors.New("this purchase order has already been received")

type PurchaseOrderService struct {
	orders    *repository.PurchaseOrderRepository
	suppliers *repository.SupplierRepository
	drugs     *repository.DrugRepository
}

func NewPurchaseOrderService(orders *repository.PurchaseOrderRepository, suppliers *repository.SupplierRepository, drugs *repository.DrugRepository) *PurchaseOrderService {
	return &PurchaseOrderService{orders: orders, suppliers: suppliers, drugs: drugs}
}

type OrderItemInput struct {
	DrugID     string
	Quantity   int
	CostPrice  int64  // cents per unit
	SellPrice  int64  // cents per unit
	BatchNo    string // optional, can be given when receiving
	ExpiryDate string // optional YYYY-MM-DD, can be given when receiving
}

type CreateOrderInput struct {
	SupplierID string
	Items      []OrderItemInput
}

type ListOrdersInput struct {
	Status     string
	SupplierID string
	Page       int
	Limit      int
}

type OrderPage struct {
	Orders []models.PurchaseOrderSummary `json:"orders"`
	Page   int                           `json:"page"`
	Limit  int                           `json:"limit"`
	Total  int64                         `json:"total"`
}

// Create saves a new order with status "ordered". Stock is not touched until the order is received.
func (s *PurchaseOrderService) Create(ctx context.Context, actor *models.User, in CreateOrderInput) (*models.PurchaseOrderView, error) {
	supplierID, err := bson.ObjectIDFromHex(in.SupplierID)
	if err != nil {
		return nil, &ValidationError{"supplier_id is not a valid id"}
	}
	supplier, err := s.suppliers.FindByID(ctx, supplierID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, &ValidationError{"supplier_id does not match any supplier"}
	}
	if err != nil {
		return nil, err
	}
	if len(in.Items) == 0 || len(in.Items) > maxOrderItems {
		return nil, &ValidationError{fmt.Sprintf("an order needs 1 to %d items", maxOrderItems)}
	}

	now := time.Now().UTC()
	items := make([]models.POItem, 0, len(in.Items))
	seen := map[bson.ObjectID]bool{}
	ids := make([]bson.ObjectID, 0, len(in.Items))
	var total int64
	for i, line := range in.Items {
		item, err := validOrderLine(line, now)
		if err != nil {
			return nil, itemError(i, err)
		}
		if seen[item.DrugID] {
			return nil, itemError(i, &ValidationError{"this drug is already on the order; combine the quantities"})
		}
		seen[item.DrugID] = true
		ids = append(ids, item.DrugID)
		items = append(items, item)
		total += int64(item.Quantity) * item.CostPrice
	}

	drugs, err := s.drugs.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, it := range items {
		d, ok := drugs[it.DrugID]
		if !ok {
			return nil, itemError(i, &ValidationError{"drug_id does not match any drug"})
		}
		if !d.Active {
			return nil, itemError(i, &ValidationError{d.Name + " is deactivated"})
		}
	}

	po := &models.PurchaseOrder{
		SupplierID: supplierID, Status: models.POOrdered, Items: items,
		TotalCost: total, CreatedBy: actor.ID, CreatedAt: now,
	}
	if err := s.orders.Insert(ctx, po); err != nil {
		return nil, err
	}
	return buildView(po, supplier.Name, drugs), nil
}

// Get returns one order with the supplier and drug names filled in.
func (s *PurchaseOrderService) Get(ctx context.Context, id bson.ObjectID) (*models.PurchaseOrderView, error) {
	po, err := s.orders.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	supplierName := ""
	if sup, err := s.suppliers.FindByID(ctx, po.SupplierID); err == nil {
		supplierName = sup.Name
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	ids := make([]bson.ObjectID, len(po.Items))
	for i, it := range po.Items {
		ids[i] = it.DrugID
	}
	drugs, err := s.drugs.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	return buildView(po, supplierName, drugs), nil
}

func (s *PurchaseOrderService) List(ctx context.Context, in ListOrdersInput) (*OrderPage, error) {
	f := repository.OrderFilter{}
	if in.Status != "" {
		st := models.POStatus(in.Status)
		if st != models.POOrdered && st != models.POReceived {
			return nil, &ValidationError{"status must be ordered or received"}
		}
		f.Status = st
	}
	if in.SupplierID != "" {
		sid, err := bson.ObjectIDFromHex(in.SupplierID)
		if err != nil {
			return nil, &ValidationError{"supplier_id is not a valid id"}
		}
		f.SupplierID = &sid
	}
	page, limit := normalizePaging(in.Page, in.Limit)
	rows, total, err := s.orders.List(ctx, f, int64(page-1)*int64(limit), int64(limit))
	if err != nil {
		return nil, err
	}
	return &OrderPage{Orders: rows, Page: page, Limit: limit, Total: total}, nil
}

// ---------- helpers ----------

func buildView(po *models.PurchaseOrder, supplierName string, drugs map[bson.ObjectID]models.Drug) *models.PurchaseOrderView {
	items := make([]models.POItemView, len(po.Items))
	for i, it := range po.Items {
		items[i] = models.POItemView{POItem: it, DrugName: drugs[it.DrugID].Name}
	}
	return &models.PurchaseOrderView{
		ID: po.ID, SupplierID: po.SupplierID, SupplierName: supplierName, Status: po.Status,
		Items: items, TotalCost: po.TotalCost, CreatedBy: po.CreatedBy,
		CreatedAt: po.CreatedAt, ReceivedAt: po.ReceivedAt,
	}
}

// itemError puts the line number in front of a validation message ("item 2: ...").
func itemError(index int, err error) error {
	var verr *ValidationError
	if errors.As(err, &verr) {
		return &ValidationError{fmt.Sprintf("item %d: %s", index+1, verr.Message)}
	}
	return err
}

// validOrderLine checks one order line that does not need the database.
func validOrderLine(in OrderItemInput, now time.Time) (models.POItem, error) {
	drugID, err := bson.ObjectIDFromHex(in.DrugID)
	if err != nil {
		return models.POItem{}, &ValidationError{"drug_id is not a valid id"}
	}
	if in.Quantity < 1 || in.Quantity > maxQuantity {
		return models.POItem{}, &ValidationError{"quantity must be between 1 and 1000000"}
	}
	if in.CostPrice < 0 || in.CostPrice > maxPrice {
		return models.POItem{}, &ValidationError{"cost_price must be 0 or more (in cents)"}
	}
	if in.SellPrice < 1 || in.SellPrice > maxPrice {
		return models.POItem{}, &ValidationError{"sell_price must be more than 0 (in cents)"}
	}
	item := models.POItem{DrugID: drugID, Quantity: in.Quantity, CostPrice: in.CostPrice, SellPrice: in.SellPrice}

	if batchNo := strings.TrimSpace(in.BatchNo); batchNo != "" {
		if len(batchNo) > 50 {
			return models.POItem{}, &ValidationError{"batch_no is too long (max 50 characters)"}
		}
		item.BatchNo = batchNo
	}
	if strings.TrimSpace(in.ExpiryDate) != "" {
		exp, err := validExpiry(in.ExpiryDate, now)
		if err != nil {
			return models.POItem{}, err
		}
		item.ExpiryDate = &exp
	}
	return item, nil
}

// ---------- receiving ----------

// ReceiveItemInput supplies the batch number and/or expiry date for one order line.
// Values given here replace the ones saved on the order.
type ReceiveItemInput struct {
	DrugID     string
	BatchNo    string
	ExpiryDate string // YYYY-MM-DD
}

type ReceiveResult struct {
	Order    *models.PurchaseOrderView `json:"order"`
	Received []models.BatchReceipt     `json:"received"`
}

// Receive adds the order's goods to stock. Every line needs a batch number and an expiry date,
// either saved on the order or given in the overrides.
func (s *PurchaseOrderService) Receive(ctx context.Context, id bson.ObjectID, overrides []ReceiveItemInput) (*ReceiveResult, error) {
	po, err := s.orders.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if po.Status != models.POOrdered {
		return nil, ErrOrderAlreadyReceived
	}

	ids := make([]bson.ObjectID, len(po.Items))
	for i, it := range po.Items {
		ids[i] = it.DrugID
	}
	drugs, err := s.drugs.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	items, err := applyReceiveOverrides(po.Items, overrides, drugs, now)
	if err != nil {
		return nil, err
	}

	receipts, err := s.orders.Receive(ctx, po, items, now)
	var mismatch *repository.ExpiryMismatchError
	switch {
	case errors.Is(err, repository.ErrAlreadyReceived):
		return nil, ErrOrderAlreadyReceived
	case errors.As(err, &mismatch):
		return nil, &ValidationError{mismatch.Error()}
	case mongoIsDuplicate(err):
		return nil, &ValidationError{"another delivery just created one of these batches; try receiving again"}
	case err != nil:
		return nil, err
	}
	for i := range receipts {
		receipts[i].DrugName = drugs[receipts[i].DrugID].Name
	}

	view, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return &ReceiveResult{Order: view, Received: receipts}, nil
}

// applyReceiveOverrides merges the batch numbers and expiry dates given at receiving into the
// order lines, and checks that every line ends up complete. It does not change the input.
func applyReceiveOverrides(items []models.POItem, overrides []ReceiveItemInput, drugs map[bson.ObjectID]models.Drug, now time.Time) ([]models.POItem, error) {
	byDrug := map[bson.ObjectID]ReceiveItemInput{}
	onOrder := map[bson.ObjectID]bool{}
	for _, it := range items {
		onOrder[it.DrugID] = true
	}
	for _, o := range overrides {
		id, err := bson.ObjectIDFromHex(o.DrugID)
		if err != nil {
			return nil, &ValidationError{"drug_id " + strconv.Quote(o.DrugID) + " is not a valid id"}
		}
		if !onOrder[id] {
			return nil, &ValidationError{"drug_id " + o.DrugID + " is not on this order"}
		}
		if _, dup := byDrug[id]; dup {
			return nil, &ValidationError{"drug_id " + o.DrugID + " is given twice"}
		}
		byDrug[id] = o
	}

	out := make([]models.POItem, len(items))
	copy(out, items)
	for i := range out {
		name := drugs[out[i].DrugID].Name
		if o, ok := byDrug[out[i].DrugID]; ok {
			if v := strings.TrimSpace(o.BatchNo); v != "" {
				if len(v) > 50 {
					return nil, &ValidationError{name + ": batch_no is too long (max 50 characters)"}
				}
				out[i].BatchNo = v
			}
			if strings.TrimSpace(o.ExpiryDate) != "" {
				exp, err := validExpiry(o.ExpiryDate, now)
				if err != nil {
					return nil, &ValidationError{name + ": " + err.Error()}
				}
				out[i].ExpiryDate = &exp
			}
		}
		if out[i].BatchNo == "" {
			return nil, &ValidationError{name + ": batch_no is required to receive this item"}
		}
		if out[i].ExpiryDate == nil {
			return nil, &ValidationError{name + ": expiry_date is required to receive this item"}
		}
		if !out[i].ExpiryDate.After(now) {
			return nil, &ValidationError{name + ": expiry_date has passed; give a new expiry_date"}
		}
	}
	return out, nil
}

func mongoIsDuplicate(err error) bool { return err != nil && mongo.IsDuplicateKeyError(err) }
