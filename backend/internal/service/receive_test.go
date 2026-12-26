package service

import (
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"pharmacy/internal/models"
)

func TestApplyReceiveOverrides(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	future := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	drugA, drugB := bson.NewObjectID(), bson.NewObjectID()
	drugs := map[bson.ObjectID]models.Drug{drugA: {Name: "Alpha"}, drugB: {Name: "Beta"}}

	complete := models.POItem{DrugID: drugA, Quantity: 5, BatchNo: "A-1", ExpiryDate: &future}
	bare := models.POItem{DrugID: drugB, Quantity: 7}

	t.Run("complete order needs no overrides", func(t *testing.T) {
		out, err := applyReceiveOverrides([]models.POItem{complete}, nil, drugs, now)
		if err != nil || out[0].BatchNo != "A-1" {
			t.Fatalf("%+v, %v", out, err)
		}
	})

	t.Run("missing batch number is refused and names the drug", func(t *testing.T) {
		_, err := applyReceiveOverrides([]models.POItem{bare}, nil, drugs, now)
		if err == nil || !strings.Contains(err.Error(), "Beta") || !strings.Contains(err.Error(), "batch_no") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("missing expiry date is refused", func(t *testing.T) {
		in := []models.POItem{{DrugID: drugB, Quantity: 1, BatchNo: "B-1"}}
		if _, err := applyReceiveOverrides(in, nil, drugs, now); err == nil || !strings.Contains(err.Error(), "expiry_date") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("overrides fill the gaps and do not change the input", func(t *testing.T) {
		in := []models.POItem{complete, bare}
		ov := []ReceiveItemInput{{DrugID: drugB.Hex(), BatchNo: " B-9 ", ExpiryDate: "2027-05-05"}}
		out, err := applyReceiveOverrides(in, ov, drugs, now)
		if err != nil || out[1].BatchNo != "B-9" || out[1].ExpiryDate == nil || out[1].ExpiryDate.Year() != 2027 {
			t.Fatalf("%+v, %v", out, err)
		}
		if in[1].BatchNo != "" || in[1].ExpiryDate != nil {
			t.Error("the original order lines were modified")
		}
	})

	t.Run("an override replaces a saved value", func(t *testing.T) {
		ov := []ReceiveItemInput{{DrugID: drugA.Hex(), BatchNo: "A-2"}}
		out, err := applyReceiveOverrides([]models.POItem{complete}, ov, drugs, now)
		if err != nil || out[0].BatchNo != "A-2" {
			t.Fatalf("%+v, %v", out, err)
		}
	})

	t.Run("bad overrides", func(t *testing.T) {
		bad := map[string][]ReceiveItemInput{
			"drug not on the order": {{DrugID: bson.NewObjectID().Hex(), BatchNo: "X"}},
			"invalid drug id":       {{DrugID: "zzz"}},
			"same drug twice":       {{DrugID: drugA.Hex(), BatchNo: "1"}, {DrugID: drugA.Hex(), BatchNo: "2"}},
			"past expiry":           {{DrugID: drugA.Hex(), ExpiryDate: "2020-01-01"}},
			"unreadable expiry":     {{DrugID: drugA.Hex(), ExpiryDate: "soon"}},
			"batch number too long": {{DrugID: drugA.Hex(), BatchNo: strings.Repeat("x", 51)}},
		}
		for name, ov := range bad {
			if _, err := applyReceiveOverrides([]models.POItem{complete}, ov, drugs, now); err == nil {
				t.Errorf("%s should fail", name)
			}
		}
	})

	t.Run("an expiry date that has already passed on the order is refused", func(t *testing.T) {
		past := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		in := []models.POItem{{DrugID: drugA, Quantity: 1, BatchNo: "A-1", ExpiryDate: &past}}
		if _, err := applyReceiveOverrides(in, nil, drugs, now); err == nil {
			t.Fatal("expected an error")
		}
	})
}
