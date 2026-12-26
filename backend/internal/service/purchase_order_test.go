package service

import (
	"strings"
	"testing"
	"time"
)

const goodDrugID = "6b262db583e33ba0f4c1ee6d"

func TestValidOrderLine(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	good := OrderItemInput{DrugID: goodDrugID, Quantity: 10, CostPrice: 100, SellPrice: 150}

	item, err := validOrderLine(good, now)
	if err != nil || item.Quantity != 10 || item.BatchNo != "" || item.ExpiryDate != nil {
		t.Fatalf("plain line: %+v, %v", item, err)
	}

	withExtras := good
	withExtras.BatchNo, withExtras.ExpiryDate = "  B-1 ", "2027-06-30"
	item, err = validOrderLine(withExtras, now)
	if err != nil || item.BatchNo != "B-1" || item.ExpiryDate == nil || item.ExpiryDate.Year() != 2027 {
		t.Fatalf("line with batch and expiry: %+v, %v", item, err)
	}

	bad := map[string]func(*OrderItemInput){
		"bad drug id":       func(i *OrderItemInput) { i.DrugID = "zzz" },
		"quantity 0":        func(i *OrderItemInput) { i.Quantity = 0 },
		"quantity too big":  func(i *OrderItemInput) { i.Quantity = maxQuantity + 1 },
		"negative cost":     func(i *OrderItemInput) { i.CostPrice = -1 },
		"sell price 0":      func(i *OrderItemInput) { i.SellPrice = 0 },
		"batch no too long": func(i *OrderItemInput) { i.BatchNo = strings.Repeat("x", 51) },
		"expired":           func(i *OrderItemInput) { i.ExpiryDate = "2026-12-19" },
		"bad date":          func(i *OrderItemInput) { i.ExpiryDate = "soon" },
	}
	for name, mutate := range bad {
		in := good
		mutate(&in)
		if _, err := validOrderLine(in, now); err == nil {
			t.Errorf("%s should fail", name)
		}
	}
}

func TestItemErrorAddsLineNumber(t *testing.T) {
	err := itemError(1, &ValidationError{"quantity must be between 1 and 1000000"})
	if err.Error() != "item 2: quantity must be between 1 and 1000000" {
		t.Errorf("got %q", err.Error())
	}
}
