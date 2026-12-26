package repository

import (
	"context"
	"regexp"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"pharmacy/internal/models"
)

type PatientRepository struct {
	col *mongo.Collection
}

func NewPatientRepository(db *mongo.Database) *PatientRepository {
	return &PatientRepository{col: db.Collection(models.ColPatients)}
}

// Insert saves a patient. The unique phone index turns a repeat into ErrDuplicate.
func (r *PatientRepository) Insert(ctx context.Context, p *models.Patient) error {
	res, err := r.col.InsertOne(ctx, p)
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicate
	}
	if err != nil {
		return err
	}
	p.ID = res.InsertedID.(bson.ObjectID)
	return nil
}

func (r *PatientRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.Patient, error) {
	var p models.Patient
	if err := r.col.FindOne(ctx, bson.M{"_id": id}).Decode(&p); err != nil {
		return nil, notFoundOr(err)
	}
	return &p, nil
}

// List returns one page of patients sorted by name, and the total that match.
// query matches part of the name (any case) or part of the phone number.
func (r *PatientRepository) List(ctx context.Context, nameQuery, phoneQuery string, skip, limit int64) ([]models.Patient, int64, error) {
	filter := bson.M{}
	if nameQuery != "" {
		or := bson.A{bson.M{"name": bson.Regex{Pattern: regexp.QuoteMeta(nameQuery), Options: "i"}}}
		if phoneQuery != "" {
			or = append(or, bson.M{"phone": bson.Regex{Pattern: regexp.QuoteMeta(phoneQuery)}})
		}
		filter["$or"] = or
	}
	total, err := r.col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cur, err := r.col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "name", Value: 1}, {Key: "_id", Value: 1}}).SetSkip(skip).SetLimit(limit))
	if err != nil {
		return nil, 0, err
	}
	patients := []models.Patient{}
	if err := cur.All(ctx, &patients); err != nil {
		return nil, 0, err
	}
	return patients, total, nil
}

// Update applies a full update document ($set / $unset) and returns the new patient.
func (r *PatientRepository) Update(ctx context.Context, id bson.ObjectID, update bson.M) (*models.Patient, error) {
	var p models.Patient
	err := r.col.FindOneAndUpdate(ctx, bson.M{"_id": id}, update,
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&p)
	if mongo.IsDuplicateKeyError(err) {
		return nil, ErrDuplicate
	}
	if err != nil {
		return nil, notFoundOr(err)
	}
	return &p, nil
}
