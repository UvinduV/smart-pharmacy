package repository

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"pharmacy/internal/models"
)

type SaleRepository struct {
	client        *mongo.Client
	sales         *mongo.Collection
	batches       *mongo.Collection
	counters      *mongo.Collection
	prescriptions *mongo.Collection
}

func NewSaleRepository(db *mongo.Database) *SaleRepository {
	return &SaleRepository{
		client:        db.Client(),
		sales:         db.Collection(models.ColSales),
		batches:       db.Collection(models.ColBatches),
		counters:      db.Collection(models.ColCounters),
		prescriptions: db.Collection(models.ColPrescriptions),
	}
}

// InTransaction runs fn inside one MongoDB transaction. If fn returns an error, everything fn
// wrote is rolled back. MongoDB may run fn again after a write conflict with another sale, so fn
// must not change anything outside the database.
func (r *SaleRepository) InTransaction(ctx context.Context, fn func(ctx context.Context) (any, error)) (any, error) {
	session, err := r.client.StartSession()
	if err != nil {
		return nil, err
	}
	defer session.EndSession(ctx)
	return session.WithTransaction(ctx, fn)
}

// FindSellableBatches returns the batches of a drug that have stock and have not expired,
// earliest expiry first (ties: the older delivery first).
func (r *SaleRepository) FindSellableBatches(ctx context.Context, drugID bson.ObjectID, now time.Time) ([]models.Batch, error) {
	cur, err := r.batches.Find(ctx,
		bson.M{"drug_id": drugID, "quantity": bson.M{"$gt": 0}, "expiry_date": bson.M{"$gt": now}},
		options.Find().SetSort(bson.D{{Key: "expiry_date", Value: 1}, {Key: "received_at", Value: 1}, {Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	batches := []models.Batch{}
	if err := cur.All(ctx, &batches); err != nil {
		return nil, err
	}
	return batches, nil
}

// DeductBatch takes qty units from a batch, but only if that many are still there.
// It returns false (and changes nothing) when the batch has less than qty, so stock can never go negative.
func (r *SaleRepository) DeductBatch(ctx context.Context, batchID bson.ObjectID, qty int) (bool, error) {
	res, err := r.batches.UpdateOne(ctx,
		bson.M{"_id": batchID, "quantity": bson.M{"$gte": qty}},
		bson.M{"$inc": bson.M{"quantity": -qty}})
	if err != nil {
		return false, err
	}
	return res.MatchedCount == 1, nil
}

// NextInvoiceSeq returns the next invoice number. Call it inside the sale transaction: if the
// sale is rolled back the number is rolled back too, so invoice numbers have no gaps.
func (r *SaleRepository) NextInvoiceSeq(ctx context.Context) (int64, error) {
	var c models.Counter
	err := r.counters.FindOneAndUpdate(ctx, bson.M{"_id": "invoice"}, bson.M{"$inc": bson.M{"seq": 1}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&c)
	return c.Seq, err
}

func (r *SaleRepository) InsertSale(ctx context.Context, s *models.Sale) error {
	res, err := r.sales.InsertOne(ctx, s)
	if err != nil {
		return err
	}
	s.ID = res.InsertedID.(bson.ObjectID)
	return nil
}

func (r *SaleRepository) PrescriptionExists(ctx context.Context, id bson.ObjectID) (bool, error) {
	n, err := r.prescriptions.CountDocuments(ctx, bson.M{"_id": id}, options.Count().SetLimit(1))
	return n > 0, err
}

// SaleFilter narrows the sales list. Empty fields are ignored.
type SaleFilter struct {
	From      *time.Time // created_at >= From
	To        *time.Time // created_at < To
	CashierID *bson.ObjectID
}

func (r *SaleRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.Sale, error) {
	var s models.Sale
	if err := r.sales.FindOne(ctx, bson.M{"_id": id}).Decode(&s); err != nil {
		return nil, notFoundOr(err)
	}
	return &s, nil
}

// FindBatchesByIDs loads several batches in one query, keyed by id.
func (r *SaleRepository) FindBatchesByIDs(ctx context.Context, ids []bson.ObjectID) (map[bson.ObjectID]models.Batch, error) {
	cur, err := r.batches.Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	var list []models.Batch
	if err := cur.All(ctx, &list); err != nil {
		return nil, err
	}
	out := make(map[bson.ObjectID]models.Batch, len(list))
	for _, b := range list {
		out[b.ID] = b
	}
	return out, nil
}

// List returns one page of sales, newest first, with the cashier name and units sold, plus the total count.
func (r *SaleRepository) List(ctx context.Context, f SaleFilter, skip, limit int64) ([]models.SaleSummary, int64, error) {
	match := bson.M{}
	if f.From != nil || f.To != nil {
		rng := bson.M{}
		if f.From != nil {
			rng["$gte"] = *f.From
		}
		if f.To != nil {
			rng["$lt"] = *f.To
		}
		match["created_at"] = rng
	}
	if f.CashierID != nil {
		match["cashier_id"] = *f.CashierID
	}

	pipeline := bson.A{
		bson.M{"$match": match},
		bson.M{"$sort": bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}},
		bson.M{"$facet": bson.M{
			"items": bson.A{
				bson.M{"$skip": skip},
				bson.M{"$limit": limit},
				bson.M{"$lookup": bson.M{"from": models.ColUsers, "localField": "cashier_id", "foreignField": "_id", "as": "u"}},
				bson.M{"$addFields": bson.M{
					"cashier_name": bson.M{"$ifNull": bson.A{bson.M{"$first": "$u.name"}, ""}},
					"units":        bson.M{"$sum": "$items.quantity"},
				}},
				bson.M{"$project": bson.M{"items": 0, "u": 0}},
			},
			"total": bson.A{bson.M{"$count": "n"}},
		}},
	}
	cur, err := r.sales.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, 0, err
	}
	var out []struct {
		Items []models.SaleSummary `bson:"items"`
		Total []struct {
			N int64 `bson:"n"`
		} `bson:"total"`
	}
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	rows, total := []models.SaleSummary{}, int64(0)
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
