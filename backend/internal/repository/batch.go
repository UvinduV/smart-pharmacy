package repository

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"pharmacy/internal/models"
)

// BatchFilter narrows the batches of one drug.
type BatchFilter struct {
	InStock        bool // only batches with quantity > 0
	ExcludeExpired bool // only batches that have not expired yet
}

type BatchRepository struct {
	col *mongo.Collection
}

func NewBatchRepository(db *mongo.Database) *BatchRepository {
	return &BatchRepository{col: db.Collection(models.ColBatches)}
}

// Insert saves a new batch. The unique (drug_id, batch_no) index turns a repeat into ErrDuplicate.
func (r *BatchRepository) Insert(ctx context.Context, b *models.Batch) error {
	res, err := r.col.InsertOne(ctx, b)
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicate
	}
	if err != nil {
		return err
	}
	b.ID = res.InsertedID.(bson.ObjectID)
	return nil
}

func (r *BatchRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.Batch, error) {
	var b models.Batch
	if err := r.col.FindOne(ctx, bson.M{"_id": id}).Decode(&b); err != nil {
		return nil, notFoundOr(err)
	}
	return &b, nil
}

// ListByDrug returns the batches of a drug, earliest expiry first (the order sales use).
func (r *BatchRepository) ListByDrug(ctx context.Context, drugID bson.ObjectID, f BatchFilter, now time.Time) ([]models.Batch, error) {
	filter := bson.M{"drug_id": drugID}
	if f.InStock {
		filter["quantity"] = bson.M{"$gt": 0}
	}
	if f.ExcludeExpired {
		filter["expiry_date"] = bson.M{"$gt": now}
	}
	cur, err := r.col.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "expiry_date", Value: 1}}))
	if err != nil {
		return nil, err
	}
	batches := []models.Batch{}
	if err := cur.All(ctx, &batches); err != nil {
		return nil, err
	}
	return batches, nil
}
