package repository

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"pharmacy/internal/models"
)

type AlertRepository struct {
	batches *mongo.Collection
}

func NewAlertRepository(db *mongo.Database) *AlertRepository {
	return &AlertRepository{batches: db.Collection(models.ColBatches)}
}

// ExpiryWindow selects batches by expiry date. A batch is expired when its expiry date is
// not after `now`; this is the same rule the sales use.
type ExpiryWindow struct {
	Expired bool       // true: batches that have expired
	Until   *time.Time // when Expired is false: batches expiring after now and not later than Until
}

// List returns one page of batches that still have stock and fall in the window, earliest expiry
// first, with the drug name filled in, and the totals over ALL matching batches.
func (r *AlertRepository) List(ctx context.Context, w ExpiryWindow, now time.Time, skip, limit int64) ([]models.ExpiryAlert, models.AlertTotals, error) {
	expiry := bson.M{}
	if w.Expired {
		expiry["$lte"] = now
	} else {
		expiry["$gt"] = now
		if w.Until != nil {
			expiry["$lte"] = *w.Until
		}
	}

	pipeline := bson.A{
		bson.M{"$match": bson.M{"quantity": bson.M{"$gt": 0}, "expiry_date": expiry}},
		bson.M{"$sort": bson.D{{Key: "expiry_date", Value: 1}, {Key: "_id", Value: 1}}},
		bson.M{"$facet": bson.M{
			"items": bson.A{
				bson.M{"$skip": skip},
				bson.M{"$limit": limit},
				bson.M{"$lookup": bson.M{"from": models.ColDrugs, "localField": "drug_id", "foreignField": "_id", "as": "d"}},
				bson.M{"$addFields": bson.M{
					"drug_name":    bson.M{"$ifNull": bson.A{bson.M{"$first": "$d.name"}, ""}},
					"generic_name": bson.M{"$ifNull": bson.A{bson.M{"$first": "$d.generic_name"}, ""}},
					"unit":         bson.M{"$ifNull": bson.A{bson.M{"$first": "$d.unit"}, ""}},
				}},
				bson.M{"$project": bson.M{"d": 0}},
			},
			"totals": bson.A{bson.M{"$group": bson.M{
				"_id":     nil,
				"batches": bson.M{"$sum": 1},
				"units":   bson.M{"$sum": "$quantity"},
				"value":   bson.M{"$sum": bson.M{"$multiply": bson.A{"$quantity", "$cost_price"}}},
			}}},
		}},
	}
	cur, err := r.batches.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, models.AlertTotals{}, err
	}
	var out []struct {
		Items  []models.ExpiryAlert `bson:"items"`
		Totals []struct {
			Batches int   `bson:"batches"`
			Units   int   `bson:"units"`
			Value   int64 `bson:"value"`
		} `bson:"totals"`
	}
	if err := cur.All(ctx, &out); err != nil {
		return nil, models.AlertTotals{}, err
	}
	rows, totals := []models.ExpiryAlert{}, models.AlertTotals{}
	if len(out) > 0 {
		if out[0].Items != nil {
			rows = out[0].Items
		}
		if len(out[0].Totals) > 0 {
			t := out[0].Totals[0]
			totals = models.AlertTotals{Total: t.Batches, TotalUnits: t.Units, TotalValue: t.Value}
		}
	}
	return rows, totals, nil
}
