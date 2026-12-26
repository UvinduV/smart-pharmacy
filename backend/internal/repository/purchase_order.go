package repository

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"pharmacy/internal/models"
)

// OrderFilter narrows the order list. Empty fields are ignored.
type OrderFilter struct {
	Status     models.POStatus
	SupplierID *bson.ObjectID
}

type PurchaseOrderRepository struct {
	client  *mongo.Client
	col     *mongo.Collection
	batches *mongo.Collection
}

func NewPurchaseOrderRepository(db *mongo.Database) *PurchaseOrderRepository {
	return &PurchaseOrderRepository{
		client:  db.Client(),
		col:     db.Collection(models.ColPurchaseOrders),
		batches: db.Collection(models.ColBatches),
	}
}

func (r *PurchaseOrderRepository) Insert(ctx context.Context, po *models.PurchaseOrder) error {
	res, err := r.col.InsertOne(ctx, po)
	if err != nil {
		return err
	}
	po.ID = res.InsertedID.(bson.ObjectID)
	return nil
}

func (r *PurchaseOrderRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.PurchaseOrder, error) {
	var po models.PurchaseOrder
	if err := r.col.FindOne(ctx, bson.M{"_id": id}).Decode(&po); err != nil {
		return nil, notFoundOr(err)
	}
	return &po, nil
}

// List returns one page of orders, newest first, with the supplier name and item count, and the total.
func (r *PurchaseOrderRepository) List(ctx context.Context, f OrderFilter, skip, limit int64) ([]models.PurchaseOrderSummary, int64, error) {
	match := bson.M{}
	if f.Status != "" {
		match["status"] = f.Status
	}
	if f.SupplierID != nil {
		match["supplier_id"] = *f.SupplierID
	}

	pipeline := bson.A{
		bson.M{"$match": match},
		bson.M{"$sort": bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}},
		bson.M{"$facet": bson.M{
			"items": bson.A{
				bson.M{"$skip": skip},
				bson.M{"$limit": limit},
				bson.M{"$lookup": bson.M{"from": models.ColSuppliers, "localField": "supplier_id", "foreignField": "_id", "as": "sup"}},
				bson.M{"$addFields": bson.M{
					"supplier_name": bson.M{"$ifNull": bson.A{bson.M{"$first": "$sup.name"}, ""}},
					"item_count":    bson.M{"$size": "$items"},
				}},
				bson.M{"$project": bson.M{"items": 0, "sup": 0}},
			},
			"total": bson.A{bson.M{"$count": "n"}},
		}},
	}
	cur, err := r.col.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, 0, err
	}
	var out []struct {
		Items []models.PurchaseOrderSummary `bson:"items"`
		Total []struct {
			N int64 `bson:"n"`
		} `bson:"total"`
	}
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	rows, total := []models.PurchaseOrderSummary{}, int64(0)
	if len(out) > 0 {
		if out[0].Items != nil {
			rows = out[0].Items
		}
		if len(out[0].Total) > 0 {
			total = out[0].Total[0].N
		}
	}
	return rows, total, nil
}

var (
	// ErrAlreadyReceived is returned when the order is no longer in the "ordered" state.
	ErrAlreadyReceived = errors.New("purchase order is already received")
)

// ExpiryMismatchError means a batch with this number already exists with a different expiry date.
type ExpiryMismatchError struct{ BatchNo string }

func (e *ExpiryMismatchError) Error() string {
	return "batch " + e.BatchNo + " already exists with a different expiry date"
}

// Receive marks the order received and adds its stock, all in ONE transaction:
// if anything fails, the order stays "ordered" and no batch is created or changed.
//
// For each item: if the drug already has a batch with the same batch number (and the same
// expiry date) the quantity is added to it, otherwise a new batch is created.
func (r *PurchaseOrderRepository) Receive(ctx context.Context, po *models.PurchaseOrder, items []models.POItem, now time.Time) ([]models.BatchReceipt, error) {
	session, err := r.client.StartSession()
	if err != nil {
		return nil, err
	}
	defer session.EndSession(ctx)

	result, err := session.WithTransaction(ctx, func(ctx context.Context) (any, error) {
		// Only an order that is still "ordered" can be received. This also stops two people
		// receiving the same order at the same moment.
		res, err := r.col.UpdateOne(ctx,
			bson.M{"_id": po.ID, "status": models.POOrdered},
			bson.M{"$set": bson.M{"status": models.POReceived, "received_at": now, "items": items}})
		if err != nil {
			return nil, err
		}
		if res.MatchedCount == 0 {
			return nil, ErrAlreadyReceived
		}

		receipts := make([]models.BatchReceipt, 0, len(items))
		for _, it := range items {
			var existing models.Batch
			err := r.batches.FindOne(ctx, bson.M{"drug_id": it.DrugID, "batch_no": it.BatchNo}).Decode(&existing)
			switch {
			case err == nil:
				if !existing.ExpiryDate.Equal(*it.ExpiryDate) {
					return nil, &ExpiryMismatchError{BatchNo: it.BatchNo}
				}
				if _, err := r.batches.UpdateOne(ctx, bson.M{"_id": existing.ID},
					bson.M{"$inc": bson.M{"quantity": it.Quantity, "initial_quantity": it.Quantity}}); err != nil {
					return nil, err
				}
				receipts = append(receipts, models.BatchReceipt{
					BatchID: existing.ID, DrugID: it.DrugID, BatchNo: it.BatchNo, QuantityAdded: it.Quantity, Merged: true})
			case errors.Is(err, mongo.ErrNoDocuments):
				b := models.Batch{
					DrugID: it.DrugID, BatchNo: it.BatchNo,
					InitialQuantity: it.Quantity, Quantity: it.Quantity,
					CostPrice: it.CostPrice, SellPrice: it.SellPrice,
					ExpiryDate: *it.ExpiryDate, SupplierID: po.SupplierID, ReceivedAt: now,
				}
				ins, err := r.batches.InsertOne(ctx, b)
				if err != nil {
					return nil, err
				}
				receipts = append(receipts, models.BatchReceipt{
					BatchID: ins.InsertedID.(bson.ObjectID), DrugID: it.DrugID, BatchNo: it.BatchNo, QuantityAdded: it.Quantity})
			default:
				return nil, err
			}
		}
		return receipts, nil
	})
	if err != nil {
		return nil, err
	}
	return result.([]models.BatchReceipt), nil
}
