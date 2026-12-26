package service

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestValidPrescriptionLine(t *testing.T) {
	drug := bson.NewObjectID().Hex()
	good := PrescriptionItemInput{DrugID: drug, Dose: " 500 mg ", Frequency: "3 times a day", Duration: "5 days"}

	item, err := validPrescriptionLine(good)
	if err != nil || item.Dose != "500 mg" || item.Frequency != "3 times a day" || item.Duration != "5 days" || item.DrugID.Hex() != drug {
		t.Fatalf("%+v, %v", item, err)
	}

	bad := map[string]func(*PrescriptionItemInput){
		"bad drug id":       func(i *PrescriptionItemInput) { i.DrugID = "zzz" },
		"missing dose":      func(i *PrescriptionItemInput) { i.Dose = "  " },
		"missing frequency": func(i *PrescriptionItemInput) { i.Frequency = "" },
		"missing duration":  func(i *PrescriptionItemInput) { i.Duration = "" },
		"dose too long":     func(i *PrescriptionItemInput) { i.Dose = strings.Repeat("x", 51) },
	}
	for name, mutate := range bad {
		in := good
		mutate(&in)
		if _, err := validPrescriptionLine(in); err == nil {
			t.Errorf("%s should fail", name)
		}
	}
}
