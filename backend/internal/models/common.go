// Package models holds the Go structs for every MongoDB collection.
//
// Rules: money is stored as int64 cents, ids are bson.ObjectID, times are UTC.
package models

// Collection names, so they are never typed as raw strings elsewhere.
const (
	ColUsers          = "users"
	ColDrugs          = "drugs"
	ColBatches        = "batches"
	ColSuppliers      = "suppliers"
	ColPurchaseOrders = "purchase_orders"
	ColSales          = "sales"
	ColPatients       = "patients"
	ColPrescriptions  = "prescriptions"
	ColInteractions   = "interactions"
	ColCounters       = "counters"
)
