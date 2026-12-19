package repository

import (
	"context"
	"regexp"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"pharmacy/internal/models"
)

type SupplierRepository struct {
	col *mongo.Collection
}

func NewSupplierRepository(db *mongo.Database) *SupplierRepository {
	return &SupplierRepository{col: db.Collection(models.ColSuppliers)}
}

func (r *SupplierRepository) Insert(ctx context.Context, s *models.Supplier) error {
	res, err := r.col.InsertOne(ctx, s)
	if err != nil {
		return err
	}
	s.ID = res.InsertedID.(bson.ObjectID)
	return nil
}

func (r *SupplierRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.Supplier, error) {
	var s models.Supplier
	if err := r.col.FindOne(ctx, bson.M{"_id": id}).Decode(&s); err != nil {
		return nil, notFoundOr(err)
	}
	return &s, nil
}

// List returns one page of suppliers (sorted by name) and the total that match.
// query matches part of the name, any case.
func (r *SupplierRepository) List(ctx context.Context, query string, skip, limit int64) ([]models.Supplier, int64, error) {
	filter := bson.M{}
	if query != "" {
		filter["name"] = bson.Regex{Pattern: regexp.QuoteMeta(query), Options: "i"}
	}
	total, err := r.col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := r.col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "name", Value: 1}}).SetSkip(skip).SetLimit(limit))
	if err != nil {
		return nil, 0, err
	}
	suppliers := []models.Supplier{}
	if err := cur.All(ctx, &suppliers); err != nil {
		return nil, 0, err
	}
	return suppliers, total, nil
}

func (r *SupplierRepository) UpdateFields(ctx context.Context, id bson.ObjectID, set bson.M) (*models.Supplier, error) {
	var s models.Supplier
	err := r.col.FindOneAndUpdate(ctx, bson.M{"_id": id}, bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&s)
	if err != nil {
		return nil, notFoundOr(err)
	}
	return &s, nil
}

// NameTaken reports whether another supplier already has this name (any case).
func (r *SupplierRepository) NameTaken(ctx context.Context, name string, exclude *bson.ObjectID) (bool, error) {
	filter := bson.M{"name": bson.Regex{Pattern: "^" + regexp.QuoteMeta(name) + "$", Options: "i"}}
	if exclude != nil {
		filter["_id"] = bson.M{"$ne": *exclude}
	}
	n, err := r.col.CountDocuments(ctx, filter, options.Count().SetLimit(1))
	return n > 0, err
}
