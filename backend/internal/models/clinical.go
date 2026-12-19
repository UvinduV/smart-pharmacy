package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Patient struct {
	ID    bson.ObjectID `bson:"_id,omitempty" json:"id"`
	Name  string        `bson:"name" json:"name"`
	Phone string        `bson:"phone" json:"phone"` // unique
	Age   *int          `bson:"age,omitempty" json:"age,omitempty"`
}

type Severity string

const (
	SeverityMild     Severity = "mild"
	SeverityModerate Severity = "moderate"
	SeveritySevere   Severity = "severe"
)

// Interaction is one risky drug pair. drug_a and drug_b are lowercase generic
// names stored in alphabetical order, so each pair exists once.
type Interaction struct {
	ID          bson.ObjectID `bson:"_id,omitempty" json:"id"`
	DrugA       string        `bson:"drug_a" json:"drug_a"`
	DrugB       string        `bson:"drug_b" json:"drug_b"`
	Severity    Severity      `bson:"severity" json:"severity"`
	Description string        `bson:"description" json:"description"`
}

type PrescriptionStatus string

const (
	RxPending   PrescriptionStatus = "pending"
	RxDispensed PrescriptionStatus = "dispensed"
	RxCancelled PrescriptionStatus = "cancelled"
)

type PrescriptionItem struct {
	DrugID    bson.ObjectID `bson:"drug_id" json:"drug_id"`
	Dose      string        `bson:"dose" json:"dose"`
	Frequency string        `bson:"frequency" json:"frequency"`
	Duration  string        `bson:"duration" json:"duration"`
}

// Warning is a stored interaction warning found when the prescription was created.
type Warning struct {
	DrugA       string   `bson:"drug_a" json:"drug_a"`
	DrugB       string   `bson:"drug_b" json:"drug_b"`
	Severity    Severity `bson:"severity" json:"severity"`
	Description string   `bson:"description" json:"description"`
}

type Prescription struct {
	ID         bson.ObjectID      `bson:"_id,omitempty" json:"id"`
	PatientID  bson.ObjectID      `bson:"patient_id" json:"patient_id"`
	DoctorName string             `bson:"doctor_name" json:"doctor_name"`
	Items      []PrescriptionItem `bson:"items" json:"items"`
	Warnings   []Warning          `bson:"warnings" json:"warnings"`
	Status     PrescriptionStatus `bson:"status" json:"status"`
	CreatedBy  bson.ObjectID      `bson:"created_by" json:"created_by"`
	CreatedAt  time.Time          `bson:"created_at" json:"created_at"`
}
