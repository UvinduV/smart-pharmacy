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

// ExpiryAlert is one batch that has expired or is about to. Only batches that still have stock are listed.
type ExpiryAlert struct {
	BatchID     bson.ObjectID `bson:"_id" json:"batch_id"`
	BatchNo     string        `bson:"batch_no" json:"batch_no"`
	DrugID      bson.ObjectID `bson:"drug_id" json:"drug_id"`
	DrugName    string        `bson:"drug_name" json:"drug_name"`
	GenericName string        `bson:"generic_name" json:"generic_name"`
	Unit        string        `bson:"unit" json:"unit"`
	Quantity    int           `bson:"quantity" json:"quantity"`
	CostPrice   int64         `bson:"cost_price" json:"cost_price"` // cents per unit
	ExpiryDate  time.Time     `bson:"expiry_date" json:"expiry_date"`
	// Filled in by the service, not stored:
	DaysLeft int   `bson:"-" json:"days_left"` // calendar days until the expiry date; 0 or less means expired
	Value    int64 `bson:"-" json:"value"`     // quantity x cost_price, in cents
}

// AlertTotals covers every matching batch, not only the page that was returned.
type AlertTotals struct {
	Total      int   `json:"total"`
	TotalUnits int   `json:"total_units"`
	TotalValue int64 `json:"total_value"` // cents, at cost price
}
