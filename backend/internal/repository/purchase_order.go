package repository

import (
	"context"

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
	col *mongo.Collection
}

func NewPurchaseOrderRepository(db *mongo.Database) *PurchaseOrderRepository {
	return &PurchaseOrderRepository{col: db.Collection(models.ColPurchaseOrders)}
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
