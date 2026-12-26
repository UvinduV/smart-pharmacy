package repository

import (
	"context"
	"regexp"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"pharmacy/internal/models"
)

// StockFilter narrows the stock list. Empty fields are ignored.
type StockFilter struct {
	Query    string // part of the name or generic name, any case
	Category string
	Active   *bool
	LowOnly  bool // only drugs with available <= reorder_level
}

type StockRepository struct {
	drugs *mongo.Collection
}

func NewStockRepository(db *mongo.Database) *StockRepository {
	return &StockRepository{drugs: db.Collection(models.ColDrugs)}
}

// List calculates the stock of every matching drug from its batches.
// Drugs with no batches are included with zero stock. Returns one page and the total.
func (r *StockRepository) List(ctx context.Context, f StockFilter, now time.Time, skip, limit int64) ([]models.StockItem, int64, error) {
	match := bson.M{}
	if f.Query != "" {
		re := bson.Regex{Pattern: regexp.QuoteMeta(f.Query), Options: "i"}
		match["$or"] = bson.A{bson.M{"name": re}, bson.M{"generic_name": re}}
	}
	if f.Category != "" {
		match["category"] = f.Category
	}
	if f.Active != nil {
		match["active"] = *f.Active
	}

	notExpired := bson.M{"$gt": bson.A{"$expiry_date", now}}
	sellable := bson.M{"$and": bson.A{notExpired, bson.M{"$gt": bson.A{"$quantity", 0}}}}

	pipeline := bson.A{
		bson.M{"$match": match},
		bson.M{"$lookup": bson.M{
			"from": models.ColBatches,
			"let":  bson.M{"id": "$_id"},
			"pipeline": bson.A{
				bson.M{"$match": bson.M{"$expr": bson.M{"$eq": bson.A{"$drug_id", "$$id"}}}},
				bson.M{"$group": bson.M{
					"_id":            nil,
					"available":      bson.M{"$sum": bson.M{"$cond": bson.A{notExpired, "$quantity", 0}}},
					"expired":        bson.M{"$sum": bson.M{"$cond": bson.A{notExpired, 0, "$quantity"}}},
					"batch_count":    bson.M{"$sum": bson.M{"$cond": bson.A{sellable, 1, 0}}},
					"nearest_expiry": bson.M{"$min": bson.M{"$cond": bson.A{sellable, "$expiry_date", nil}}},
				}},
			},
			"as": "s",
		}},
		bson.M{"$addFields": bson.M{"s": bson.M{"$first": "$s"}}},
		bson.M{"$addFields": bson.M{
			"available":      bson.M{"$ifNull": bson.A{"$s.available", 0}},
			"expired":        bson.M{"$ifNull": bson.A{"$s.expired", 0}},
			"batch_count":    bson.M{"$ifNull": bson.A{"$s.batch_count", 0}},
			"nearest_expiry": "$s.nearest_expiry",
		}},
		bson.M{"$addFields": bson.M{"low": bson.M{"$lte": bson.A{"$available", "$reorder_level"}}}},
	}
	sort := bson.D{{Key: "name", Value: 1}}
	if f.LowOnly {
		pipeline = append(pipeline, bson.M{"$match": bson.M{"low": true}})
		sort = bson.D{{Key: "available", Value: 1}, {Key: "name", Value: 1}} // emptiest first
	}
	pipeline = append(pipeline,
		bson.M{"$sort": sort},
		bson.M{"$facet": bson.M{
			"items": bson.A{bson.M{"$skip": skip}, bson.M{"$limit": limit}},
			"total": bson.A{bson.M{"$count": "n"}},
		}},
	)

	cur, err := r.drugs.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, 0, err
	}
	var out []struct {
		Items []models.StockItem `bson:"items"`
		Total []struct {
			N int64 `bson:"n"`
		} `bson:"total"`
	}
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	items, total := []models.StockItem{}, int64(0)
	if len(out) > 0 {
		if out[0].Items != nil {
			items = out[0].Items
		}
		if len(out[0].Total) > 0 {
			total = out[0].Total[0].N
		}
	}
	return items, total, nil
}
