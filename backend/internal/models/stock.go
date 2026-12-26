package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// StockItem is the stock position of one drug. It is calculated from batches, not stored.
type StockItem struct {
	DrugID        bson.ObjectID `bson:"_id" json:"drug_id"`
	Name          string        `bson:"name" json:"name"`
	GenericName   string        `bson:"generic_name" json:"generic_name"`
	Category      string        `bson:"category" json:"category"`
	Unit          string        `bson:"unit" json:"unit"`
	Active        bool          `bson:"active" json:"active"`
	ReorderLevel  int           `bson:"reorder_level" json:"reorder_level"`
	Available     int           `bson:"available" json:"available"`           // units in batches that have not expired
	Expired       int           `bson:"expired" json:"expired"`               // units left in expired batches (cannot be sold)
	BatchCount    int           `bson:"batch_count" json:"batch_count"`       // sellable batches with stock
	NearestExpiry *time.Time    `bson:"nearest_expiry" json:"nearest_expiry"` // earliest expiry among sellable batches
	Low           bool          `bson:"low" json:"low"`                       // available <= reorder_level
}
