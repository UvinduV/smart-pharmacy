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
	// DispensedAt is set when a sale is made against the prescription.
	DispensedAt *time.Time `bson:"dispensed_at,omitempty" json:"dispensed_at,omitempty"`
}

type PrescriptionPatient struct {
	ID    bson.ObjectID `json:"id"`
	Name  string        `json:"name"`
	Phone string        `json:"phone"`
}

type PrescriptionItemView struct {
	DrugID      bson.ObjectID `json:"drug_id"`
	DrugName    string        `json:"drug_name"`
	GenericName string        `json:"generic_name"`
	Dose        string        `json:"dose"`
	Frequency   string        `json:"frequency"`
	Duration    string        `json:"duration"`
}

// PrescriptionView is a prescription with names filled in.
type PrescriptionView struct {
	ID          bson.ObjectID          `json:"id"`
	Patient     PrescriptionPatient    `json:"patient"`
	DoctorName  string                 `json:"doctor_name"`
	Items       []PrescriptionItemView `json:"items"`
	Warnings    []Warning              `json:"warnings"`
	Status      PrescriptionStatus     `json:"status"`
	CreatedBy   SaleCashier            `json:"created_by"` // id and name of the pharmacist
	CreatedAt   time.Time              `json:"created_at"`
	DispensedAt *time.Time             `json:"dispensed_at,omitempty"`
}

// PrescriptionSummary is one row of the prescription list (no items).
type PrescriptionSummary struct {
	ID           bson.ObjectID      `bson:"_id" json:"id"`
	PatientID    bson.ObjectID      `bson:"patient_id" json:"patient_id"`
	PatientName  string             `bson:"patient_name" json:"patient_name"`
	DoctorName   string             `bson:"doctor_name" json:"doctor_name"`
	ItemCount    int                `bson:"item_count" json:"item_count"`
	WarningCount int                `bson:"warning_count" json:"warning_count"`
	HasSevere    bool               `bson:"has_severe" json:"has_severe"` // at least one severe interaction warning
	Status       PrescriptionStatus `bson:"status" json:"status"`
	CreatedAt    time.Time          `bson:"created_at" json:"created_at"`
}
