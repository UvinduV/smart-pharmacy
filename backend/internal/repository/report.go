package repository

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"pharmacy/internal/models"
)

type ReportRepository struct {
	sales *mongo.Collection
}

func NewReportRepository(db *mongo.Database) *ReportRepository {
	return &ReportRepository{sales: db.Collection(models.ColSales)}
}

// DailySales groups the sales made in [start, end) by calendar day in the given IANA time zone
// (for example "UTC" or "Asia/Colombo"). Days with no sales are not returned; the service fills them in.
func (r *ReportRepository) DailySales(ctx context.Context, start, end time.Time, timeZone string) ([]models.DaySales, error) {
	pipeline := bson.A{
		bson.M{"$match": bson.M{"created_at": bson.M{"$gte": start, "$lt": end}}},
		bson.M{"$group": bson.M{
			"_id":     bson.M{"$dateToString": bson.M{"format": "%Y-%m-%d", "date": "$created_at", "timezone": timeZone}},
			"sales":   bson.M{"$sum": 1},
			"units":   bson.M{"$sum": bson.M{"$sum": "$items.quantity"}},
			"revenue": bson.M{"$sum": "$total"},
		}},
		bson.M{"$sort": bson.M{"_id": 1}},
	}
	cur, err := r.sales.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	var days []models.DaySales
	if err := cur.All(ctx, &days); err != nil {
		return nil, err
	}
	return days, nil
}
