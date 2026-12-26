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

// POItem is one line of a purchase order. batch_no and expiry_date are usually
// known only when the goods arrive, so they are optional here and can be given when receiving.
type POItem struct {
	DrugID     bson.ObjectID `bson:"drug_id" json:"drug_id"`
	Quantity   int           `bson:"quantity" json:"quantity"`
	CostPrice  int64         `bson:"cost_price" json:"cost_price"` // cents per unit
	SellPrice  int64         `bson:"sell_price" json:"sell_price"` // cents per unit, used for the new batch
	BatchNo    string        `bson:"batch_no,omitempty" json:"batch_no,omitempty"`
	ExpiryDate *time.Time    `bson:"expiry_date,omitempty" json:"expiry_date,omitempty"`
}

type PurchaseOrder struct {
	ID         bson.ObjectID `bson:"_id,omitempty" json:"id"`
	SupplierID bson.ObjectID `bson:"supplier_id" json:"supplier_id"`
	Status     POStatus      `bson:"status" json:"status"`
	Items      []POItem      `bson:"items" json:"items"`
	TotalCost  int64         `bson:"total_cost" json:"total_cost"` // sum of quantity x cost_price, in cents
	CreatedBy  bson.ObjectID `bson:"created_by" json:"created_by"`
	CreatedAt  time.Time     `bson:"created_at" json:"created_at"`
	ReceivedAt *time.Time    `bson:"received_at,omitempty" json:"received_at,omitempty"`
}

// POItemView is a purchase order line with the drug name filled in, for display.
type POItemView struct {
	POItem
	DrugName string `json:"drug_name"`
}

// PurchaseOrderView is one purchase order with names filled in.
type PurchaseOrderView struct {
	ID           bson.ObjectID `json:"id"`
	SupplierID   bson.ObjectID `json:"supplier_id"`
	SupplierName string        `json:"supplier_name"`
	Status       POStatus      `json:"status"`
	Items        []POItemView  `json:"items"`
	TotalCost    int64         `json:"total_cost"`
	CreatedBy    bson.ObjectID `json:"created_by"`
	CreatedAt    time.Time     `bson:"created_at" json:"created_at"`
	ReceivedAt   *time.Time    `json:"received_at,omitempty"`
}

// PurchaseOrderSummary is one row of the order list (no items).
type PurchaseOrderSummary struct {
	ID           bson.ObjectID `bson:"_id" json:"id"`
	SupplierID   bson.ObjectID `bson:"supplier_id" json:"supplier_id"`
	SupplierName string        `bson:"supplier_name" json:"supplier_name"`
	Status       POStatus      `bson:"status" json:"status"`
	ItemCount    int           `bson:"item_count" json:"item_count"`
	TotalCost    int64         `bson:"total_cost" json:"total_cost"`
	CreatedBy    bson.ObjectID `bson:"created_by" json:"created_by"`
	CreatedAt    time.Time     `bson:"created_at" json:"created_at"`
	ReceivedAt   *time.Time    `bson:"received_at" json:"received_at,omitempty"`
}

// BatchReceipt says what receiving a purchase order did for one item.
type BatchReceipt struct {
	BatchID       bson.ObjectID `json:"batch_id"`
	DrugID        bson.ObjectID `json:"drug_id"`
	DrugName      string        `json:"drug_name"`
	BatchNo       string        `json:"batch_no"`
	QuantityAdded int           `json:"quantity_added"`
	Merged        bool          `json:"merged"` // true when the batch already existed and the stock was added to it
}
