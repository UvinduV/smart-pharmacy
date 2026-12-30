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

// ---------- reports ----------

// DaySales is one day of the sales report.
type DaySales struct {
	Date    string `bson:"_id" json:"date"` // YYYY-MM-DD in the report's time zone
	Sales   int    `bson:"sales" json:"sales"`
	Units   int    `bson:"units" json:"units"`
	Revenue int64  `bson:"revenue" json:"revenue"` // cents
}

type SalesTotals struct {
	Sales       int   `json:"sales"`
	Units       int   `json:"units"`
	Revenue     int64 `json:"revenue"`      // cents
	AverageSale int64 `json:"average_sale"` // cents, revenue / sales (0 when there were no sales)
}

type DailySalesReport struct {
	From     string      `json:"from"`
	To       string      `json:"to"`
	TimeZone string      `json:"time_zone"`
	Days     []DaySales  `json:"days"` // every day in the range, including days with no sales
	Totals   SalesTotals `json:"totals"`
}

// LowStockRow is one drug at or below its reorder level.
type LowStockRow struct {
	DrugID       bson.ObjectID `json:"drug_id"`
	Name         string        `json:"name"`
	GenericName  string        `json:"generic_name"`
	Category     string        `json:"category"`
	Unit         string        `json:"unit"`
	Available    int           `json:"available"`
	Expired      int           `json:"expired"` // units stuck in expired batches, not counted as available
	ReorderLevel int           `json:"reorder_level"`
	Shortfall    int           `json:"shortfall"` // reorder_level - available (0 when exactly at the level)
}

type LowStockReport struct {
	GeneratedAt time.Time     `json:"generated_at"`
	Total       int           `json:"total"`
	Items       []LowStockRow `json:"items"`
}

type ExpiredReport struct {
	GeneratedAt time.Time     `json:"generated_at"`
	Items       []ExpiryAlert `json:"items"`
	AlertTotals
}

// Dashboard is the owner's overview: the cards, the sales trend and the short lists.
type Dashboard struct {
	GeneratedAt time.Time         `json:"generated_at"`
	TimeZone    string            `json:"time_zone"`
	Today       DaySales          `json:"today"`
	Week        SalesTotals       `json:"last_7_days"`
	SalesTrend  []DaySales        `json:"sales_trend"` // last 7 days, oldest first, today last
	LowStock    DashboardLowStock `json:"low_stock"`
	Expiring    DashboardExpiry   `json:"expiring_30_days"`
	Expired     DashboardExpiry   `json:"expired"`
}

type DashboardLowStock struct {
	Total int           `json:"total"`
	Items []LowStockRow `json:"items"` // the emptiest few
}

type DashboardExpiry struct {
	AlertTotals
	Items []ExpiryAlert `json:"items"` // the first few (earliest expiry first)
}
