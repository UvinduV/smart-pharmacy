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

// BatchUseView is a batch used by a sale item, with the batch number for the invoice and audits.
type BatchUseView struct {
	BatchID    bson.ObjectID `json:"batch_id"`
	BatchNo    string        `json:"batch_no"`
	ExpiryDate time.Time     `json:"expiry_date"`
	Quantity   int           `json:"quantity"`
}

type SaleItemView struct {
	DrugID    bson.ObjectID  `json:"drug_id"`
	DrugName  string         `json:"drug_name"`
	Unit      string         `json:"unit"`
	Quantity  int            `json:"quantity"`
	UnitPrice int64          `json:"unit_price"` // cents
	LineTotal int64          `json:"line_total"` // cents
	Batches   []BatchUseView `json:"batches"`
}

type SaleCashier struct {
	ID   bson.ObjectID `json:"id"`
	Name string        `json:"name"`
}

// SaleView is a sale with names filled in. It is what the invoice shows.
type SaleView struct {
	ID             bson.ObjectID  `json:"id"`
	InvoiceNo      string         `json:"invoice_no"`
	CreatedAt      time.Time      `json:"created_at"`
	Cashier        SaleCashier    `json:"cashier"`
	Items          []SaleItemView `json:"items"`
	Total          int64          `json:"total"` // cents
	PrescriptionID *bson.ObjectID `json:"prescription_id,omitempty"`
}

// SaleSummary is one row of the sales list (no items).
type SaleSummary struct {
	ID             bson.ObjectID  `bson:"_id" json:"id"`
	InvoiceNo      string         `bson:"invoice_no" json:"invoice_no"`
	CashierID      bson.ObjectID  `bson:"cashier_id" json:"cashier_id"`
	CashierName    string         `bson:"cashier_name" json:"cashier_name"`
	Units          int            `bson:"units" json:"units"` // total units sold
	Total          int64          `bson:"total" json:"total"` // cents
	PrescriptionID *bson.ObjectID `bson:"prescription_id,omitempty" json:"prescription_id,omitempty"`
	CreatedAt      time.Time      `bson:"created_at" json:"created_at"`
}
