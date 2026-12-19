package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// BatchUse records how many units one sale line took from one batch.
// A single cart line can span several batches (earliest expiry first).
type BatchUse struct {
	BatchID  bson.ObjectID `bson:"batch_id" json:"batch_id"`
	Quantity int           `bson:"quantity" json:"quantity"`
}

type SaleItem struct {
	DrugID    bson.ObjectID `bson:"drug_id" json:"drug_id"`
	Quantity  int           `bson:"quantity" json:"quantity"`
	UnitPrice int64         `bson:"unit_price" json:"unit_price"` // cents
	Batches   []BatchUse    `bson:"batches" json:"batches"`
}

type Sale struct {
	ID             bson.ObjectID  `bson:"_id,omitempty" json:"id"`
	InvoiceNo      string         `bson:"invoice_no" json:"invoice_no"` // unique
	CashierID      bson.ObjectID  `bson:"cashier_id" json:"cashier_id"`
	Items          []SaleItem     `bson:"items" json:"items"`
	Total          int64          `bson:"total" json:"total"` // cents
	PrescriptionID *bson.ObjectID `bson:"prescription_id,omitempty" json:"prescription_id,omitempty"`
	CreatedAt      time.Time      `bson:"created_at" json:"created_at"`
}

// Counter generates sequential numbers (for example _id "invoice").
type Counter struct {
	ID  string `bson:"_id" json:"id"`
	Seq int64  `bson:"seq" json:"seq"`
}
