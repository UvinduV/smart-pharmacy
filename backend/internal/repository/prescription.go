package repository

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"pharmacy/internal/models"
)

// PrescriptionFilter narrows the prescription list. Empty fields are ignored.
type PrescriptionFilter struct {
	Status    models.PrescriptionStatus
	PatientID *bson.ObjectID
}

type PrescriptionRepository struct {
	col *mongo.Collection
}

func NewPrescriptionRepository(db *mongo.Database) *PrescriptionRepository {
	return &PrescriptionRepository{col: db.Collection(models.ColPrescriptions)}
}

func (r *PrescriptionRepository) Insert(ctx context.Context, p *models.Prescription) error {
	res, err := r.col.InsertOne(ctx, p)
	if err != nil {
		return err
	}
	p.ID = res.InsertedID.(bson.ObjectID)
	return nil
}

func (r *PrescriptionRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.Prescription, error) {
	var p models.Prescription
	if err := r.col.FindOne(ctx, bson.M{"_id": id}).Decode(&p); err != nil {
		return nil, notFoundOr(err)
	}
	return &p, nil
}

// Cancel moves a prescription from pending to cancelled. It returns false (and changes nothing)
// if the prescription is not pending any more.
func (r *PrescriptionRepository) Cancel(ctx context.Context, id bson.ObjectID) (bool, error) {
	res, err := r.col.UpdateOne(ctx,
		bson.M{"_id": id, "status": models.RxPending},
		bson.M{"$set": bson.M{"status": models.RxCancelled}})
	if err != nil {
		return false, err
	}
	return res.MatchedCount == 1, nil
}

// List returns one page of prescriptions, newest first, with the patient name, and the total.
func (r *PrescriptionRepository) List(ctx context.Context, f PrescriptionFilter, skip, limit int64) ([]models.PrescriptionSummary, int64, error) {
	match := bson.M{}
	if f.Status != "" {
		match["status"] = f.Status
	}
	if f.PatientID != nil {
		match["patient_id"] = *f.PatientID
	}
	pipeline := bson.A{
		bson.M{"$match": match},
		bson.M{"$sort": bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}},
		bson.M{"$facet": bson.M{
			"items": bson.A{
				bson.M{"$skip": skip},
				bson.M{"$limit": limit},
				bson.M{"$lookup": bson.M{"from": models.ColPatients, "localField": "patient_id", "foreignField": "_id", "as": "p"}},
				bson.M{"$addFields": bson.M{
					"patient_name":  bson.M{"$ifNull": bson.A{bson.M{"$first": "$p.name"}, ""}},
					"item_count":    bson.M{"$size": "$items"},
					"warning_count": bson.M{"$size": bson.M{"$ifNull": bson.A{"$warnings", bson.A{}}}},
					"has_severe":    bson.M{"$in": bson.A{string(models.SeveritySevere), bson.M{"$ifNull": bson.A{"$warnings.severity", bson.A{}}}}},
				}},
				bson.M{"$project": bson.M{"items": 0, "warnings": 0, "p": 0}},
			},
			"total": bson.A{bson.M{"$count": "n"}},
		}},
	}
	cur, err := r.col.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, 0, err
	}
	var out []struct {
		Items []models.PrescriptionSummary `bson:"items"`
		Total []struct {
			N int64 `bson:"n"`
		} `bson:"total"`
	}
	if err := cur.All(ctx, &out); err != nil {
		return nil, 0, err
	}
	rows, total := []models.PrescriptionSummary{}, int64(0)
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

// MarkDispensed moves a prescription from pending to dispensed. Call it inside the sale
// transaction. It returns false if the prescription is not pending, so one prescription can
// never be dispensed twice, even by two sales at the same moment.
func (r *SaleRepository) MarkDispensed(ctx context.Context, id bson.ObjectID, at time.Time) (bool, error) {
	res, err := r.prescriptions.UpdateOne(ctx,
		bson.M{"_id": id, "status": models.RxPending},
		bson.M{"$set": bson.M{"status": models.RxDispensed, "dispensed_at": at}})
	if err != nil {
		return false, err
	}
	return res.MatchedCount == 1, nil
}

// PrescriptionStatus returns the status of a prescription, or ErrNotFound.
func (r *SaleRepository) PrescriptionStatus(ctx context.Context, id bson.ObjectID) (models.PrescriptionStatus, error) {
	var p struct {
		Status models.PrescriptionStatus `bson:"status"`
	}
	err := r.prescriptions.FindOne(ctx, bson.M{"_id": id}, options.FindOne().SetProjection(bson.M{"status": 1})).Decode(&p)
	if err != nil {
		return "", notFoundOr(err)
	}
	return p.Status, nil
}
