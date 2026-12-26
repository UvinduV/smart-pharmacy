package service

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"pharmacy/internal/models"
)

func batch(qty int, price int64) models.Batch {
	return models.Batch{ID: bson.NewObjectID(), Quantity: qty, SellPrice: price}
}

func TestAllocate(t *testing.T) {
	a, b, c := batch(5, 100), batch(10, 100), batch(3, 100)

	t.Run("takes from the first batch only when it covers the quantity", func(t *testing.T) {
		got, short := allocate([]models.Batch{a, b}, 4)
		if short != 0 || len(got) != 1 || got[0].Take != 4 || got[0].Batch.ID != a.ID {
			t.Fatalf("%+v short=%d", got, short)
		}
	})
	t.Run("spills into the next batch, in order", func(t *testing.T) {
		got, short := allocate([]models.Batch{a, b, c}, 8)
		if short != 0 || len(got) != 2 || got[0].Take != 5 || got[1].Take != 3 || got[1].Batch.ID != b.ID {
			t.Fatalf("%+v short=%d", got, short)
		}
	})
	t.Run("exact total", func(t *testing.T) {
		got, short := allocate([]models.Batch{a, b, c}, 18)
		if short != 0 || len(got) != 3 || got[2].Take != 3 {
			t.Fatalf("%+v short=%d", got, short)
		}
	})
	t.Run("reports how many units are missing", func(t *testing.T) {
		_, short := allocate([]models.Batch{a, b}, 20)
		if short != 5 {
			t.Fatalf("short = %d, want 5", short)
		}
	})
	t.Run("no batches", func(t *testing.T) {
		got, short := allocate(nil, 3)
		if len(got) != 0 || short != 3 {
			t.Fatalf("%+v short=%d", got, short)
		}
	})
	t.Run("skips empty batches", func(t *testing.T) {
		got, short := allocate([]models.Batch{batch(0, 100), b}, 2)
		if short != 0 || len(got) != 1 || got[0].Batch.ID != b.ID {
			t.Fatalf("%+v short=%d", got, short)
		}
	})
}

func TestSaleItemsGroupByPrice(t *testing.T) {
	drug := bson.NewObjectID()
	a, b, c := batch(5, 100), batch(4, 120), batch(2, 100)
	items := saleItems(drug, []allocation{{a, 5}, {b, 4}, {c, 2}})

	if len(items) != 2 {
		t.Fatalf("want 2 items (price 100 and price 120), got %d: %+v", len(items), items)
	}
	if items[0].UnitPrice != 100 || items[0].Quantity != 7 || len(items[0].Batches) != 2 {
		t.Errorf("price-100 item wrong: %+v", items[0])
	}
	if items[1].UnitPrice != 120 || items[1].Quantity != 4 || len(items[1].Batches) != 1 {
		t.Errorf("price-120 item wrong: %+v", items[1])
	}
	if items[0].DrugID != drug {
		t.Error("drug id missing")
	}
}

func TestMergeSaleLines(t *testing.T) {
	x, y := bson.NewObjectID(), bson.NewObjectID()

	lines, err := mergeSaleLines([]SaleLineInput{{x.Hex(), 2}, {y.Hex(), 1}, {x.Hex(), 3}})
	if err != nil || len(lines) != 2 || lines[0].drugID != x || lines[0].quantity != 5 || lines[1].quantity != 1 {
		t.Fatalf("%+v, %v", lines, err)
	}

	bad := map[string][]SaleLineInput{
		"empty cart":  {},
		"bad drug id": {{"zzz", 1}},
		"quantity 0":  {{x.Hex(), 0}},
		"negative":    {{x.Hex(), -2}},
		"too big":     {{x.Hex(), maxQuantity + 1}},
		"sum too big": {{x.Hex(), maxQuantity}, {x.Hex(), 1}},
	}
	for name, in := range bad {
		if _, err := mergeSaleLines(in); err == nil {
			t.Errorf("%s should fail", name)
		}
	}
}
