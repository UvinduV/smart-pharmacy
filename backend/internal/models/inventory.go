package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Supplier struct {
	ID      bson.ObjectID `bson:"_id,omitempty" json:"id"`
	Name    string        `bson:"name" json:"name"`
	Phone   string        `bson:"phone" json:"phone"`
	Email   string        `bson:"email" json:"email"`
	Address string        `bson:"address" json:"address"`
}

type Drug struct {
	ID                bson.ObjectID  `bson:"_id,omitempty" json:"id"`
	Name              string         `bson:"name" json:"name"`
	GenericName       string         `bson:"generic_name" json:"generic_name"` // lowercase, used by interactions
	Category          string         `bson:"category" json:"category"`
	Unit              string         `bson:"unit" json:"unit"` // tablet, bottle, strip...
	ReorderLevel      int            `bson:"reorder_level" json:"reorder_level"`
	DefaultSupplierID *bson.ObjectID `bson:"default_supplier_id,omitempty" json:"default_supplier_id,omitempty"`
	Active            bool           `bson:"active" json:"active"`
	CreatedAt         time.Time      `bson:"created_at" json:"created_at"`
}

// Batch is one delivery of a drug. Stock and expiry are tracked per batch.
type Batch struct {
	ID              bson.ObjectID `bson:"_id,omitempty" json:"id"`
	DrugID          bson.ObjectID `bson:"drug_id" json:"drug_id"`
	BatchNo         string        `bson:"batch_no" json:"batch_no"`
	InitialQuantity int           `bson:"initial_quantity" json:"initial_quantity"`
	Quantity        int           `bson:"quantity" json:"quantity"`     // remaining stock
	CostPrice       int64         `bson:"cost_price" json:"cost_price"` // cents per unit
	SellPrice       int64         `bson:"sell_price" json:"sell_price"` // cents per unit
	ExpiryDate      time.Time     `bson:"expiry_date" json:"expiry_date"`
	SupplierID      bson.ObjectID `bson:"supplier_id" json:"supplier_id"`
	ReceivedAt      time.Time     `bson:"received_at" json:"received_at"`
}

type POStatus string

const (
	POOrdered  POStatus = "ordered"
	POReceived POStatus = "received"
)

type POItem struct {
	DrugID     bson.ObjectID `bson:"drug_id" json:"drug_id"`
	Quantity   int           `bson:"quantity" json:"quantity"`
	CostPrice  int64         `bson:"cost_price" json:"cost_price"`
	SellPrice  int64         `bson:"sell_price" json:"sell_price"`
	BatchNo    string        `bson:"batch_no" json:"batch_no"`
	ExpiryDate time.Time     `bson:"expiry_date" json:"expiry_date"`
}

type PurchaseOrder struct {
	ID         bson.ObjectID `bson:"_id,omitempty" json:"id"`
	SupplierID bson.ObjectID `bson:"supplier_id" json:"supplier_id"`
	Status     POStatus      `bson:"status" json:"status"`
	Items      []POItem      `bson:"items" json:"items"`
	CreatedBy  bson.ObjectID `bson:"created_by" json:"created_by"`
	CreatedAt  time.Time     `bson:"created_at" json:"created_at"`
	ReceivedAt *time.Time    `bson:"received_at,omitempty" json:"received_at,omitempty"`
}
