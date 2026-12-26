package repository

import (
	"context"
	"errors"
	"regexp"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"pharmacy/internal/models"
)

// DrugFilter narrows a drug list. Empty fields are ignored.
type DrugFilter struct {
	Query    string // matches part of the name or generic name, any case
	Category string
	Active   *bool
}

type DrugRepository struct {
	col       *mongo.Collection
	suppliers *mongo.Collection
}

func NewDrugRepository(db *mongo.Database) *DrugRepository {
	return &DrugRepository{col: db.Collection(models.ColDrugs), suppliers: db.Collection(models.ColSuppliers)}
}

func (r *DrugRepository) Insert(ctx context.Context, d *models.Drug) error {
	res, err := r.col.InsertOne(ctx, d)
	if err != nil {
		return err
	}
	d.ID = res.InsertedID.(bson.ObjectID)
	return nil
}

func (r *DrugRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.Drug, error) {
	var d models.Drug
	if err := r.col.FindOne(ctx, bson.M{"_id": id}).Decode(&d); err != nil {
		return nil, notFoundOr(err)
	}
	return &d, nil
}

// FindByIDs loads several drugs in one query and returns them keyed by id. Unknown ids are simply missing.
func (r *DrugRepository) FindByIDs(ctx context.Context, ids []bson.ObjectID) (map[bson.ObjectID]models.Drug, error) {
	cur, err := r.col.Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	var list []models.Drug
	if err := cur.All(ctx, &list); err != nil {
		return nil, err
	}
	out := make(map[bson.ObjectID]models.Drug, len(list))
	for _, d := range list {
		out[d.ID] = d
	}
	return out, nil
}

// List returns one page of drugs (sorted by name) and the total number that match.
func (r *DrugRepository) List(ctx context.Context, f DrugFilter, skip, limit int64) ([]models.Drug, int64, error) {
	filter := bson.M{}
	if f.Query != "" {
		// Contains-match, so typing "para" finds "Paracetamol" (a text index only matches whole words).
		re := bson.Regex{Pattern: regexp.QuoteMeta(f.Query), Options: "i"}
		filter["$or"] = bson.A{bson.M{"name": re}, bson.M{"generic_name": re}}
	}
	if f.Category != "" {
		filter["category"] = f.Category
	}
	if f.Active != nil {
		filter["active"] = *f.Active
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
	drugs := []models.Drug{}
	if err := cur.All(ctx, &drugs); err != nil {
		return nil, 0, err
	}
	return drugs, total, nil
}

// Update applies a full update document ($set / $unset) and returns the new drug.
func (r *DrugRepository) Update(ctx context.Context, id bson.ObjectID, update bson.M) (*models.Drug, error) {
	var d models.Drug
	err := r.col.FindOneAndUpdate(ctx, bson.M{"_id": id}, update,
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&d)
	if err != nil {
		return nil, notFoundOr(err)
	}
	return &d, nil
}

// NameTaken reports whether another drug already has this name (any case).
func (r *DrugRepository) NameTaken(ctx context.Context, name string, exclude *bson.ObjectID) (bool, error) {
	filter := bson.M{"name": bson.Regex{Pattern: "^" + regexp.QuoteMeta(name) + "$", Options: "i"}}
	if exclude != nil {
		filter["_id"] = bson.M{"$ne": *exclude}
	}
	n, err := r.col.CountDocuments(ctx, filter, options.Count().SetLimit(1))
	return n > 0, err
}

func (r *DrugRepository) SupplierExists(ctx context.Context, id bson.ObjectID) (bool, error) {
	n, err := r.suppliers.CountDocuments(ctx, bson.M{"_id": id}, options.Count().SetLimit(1))
	return n > 0, err
}

func notFoundOr(err error) error {
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ErrNotFound
	}
	return err
}
