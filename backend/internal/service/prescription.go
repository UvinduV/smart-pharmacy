package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
)

const maxPrescriptionItems = 30

var ErrPrescriptionNotPending = errors.New("this prescription is not pending (it was already dispensed or cancelled)")

// InteractionChecker finds dangerous drug combinations. The AI service will implement it in the
// integration part; until then NoInteractionChecker is used and no warnings are produced.
type InteractionChecker interface {
	// Check receives lowercase generic drug names and returns the warnings, most severe first.
	Check(ctx context.Context, genericNames []string) ([]models.Warning, error)
}

// NoInteractionChecker is the placeholder: it never finds a warning.
type NoInteractionChecker struct{}

func (NoInteractionChecker) Check(context.Context, []string) ([]models.Warning, error) {
	return nil, nil
}

type PrescriptionService struct {
	rx       *repository.PrescriptionRepository
	patients *repository.PatientRepository
	drugs    *repository.DrugRepository
	users    *repository.UserRepository
	checker  InteractionChecker
}

func NewPrescriptionService(rx *repository.PrescriptionRepository, patients *repository.PatientRepository,
	drugs *repository.DrugRepository, users *repository.UserRepository, checker InteractionChecker) *PrescriptionService {
	return &PrescriptionService{rx: rx, patients: patients, drugs: drugs, users: users, checker: checker}
}

type PrescriptionItemInput struct {
	DrugID    string
	Dose      string // for example "500 mg"
	Frequency string // for example "3 times a day"
	Duration  string // for example "5 days"
}

type CreatePrescriptionInput struct {
	PatientID  string
	DoctorName string
	Items      []PrescriptionItemInput
}

type ListPrescriptionsInput struct {
	Status    string
	PatientID string
	Page      int
	Limit     int
}

type PrescriptionPage struct {
	Prescriptions []models.PrescriptionSummary `json:"prescriptions"`
	Page          int                          `json:"page"`
	Limit         int                          `json:"limit"`
	Total         int64                        `json:"total"`
}

// Create saves a new pending prescription, runs the interaction check and stores its warnings.
func (s *PrescriptionService) Create(ctx context.Context, actor *models.User, in CreatePrescriptionInput) (*models.PrescriptionView, error) {
	patientID, err := bson.ObjectIDFromHex(in.PatientID)
	if err != nil {
		return nil, &ValidationError{"patient_id is not a valid id"}
	}
	patient, err := s.patients.FindByID(ctx, patientID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, &ValidationError{"patient_id does not match any patient"}
	}
	if err != nil {
		return nil, err
	}
	doctor, err := validText("doctor_name", in.DoctorName, 100)
	if err != nil {
		return nil, err
	}
	if len(in.Items) == 0 || len(in.Items) > maxPrescriptionItems {
		return nil, &ValidationError{fmt.Sprintf("a prescription needs 1 to %d drugs", maxPrescriptionItems)}
	}

	items := make([]models.PrescriptionItem, 0, len(in.Items))
	ids := make([]bson.ObjectID, 0, len(in.Items))
	seen := map[bson.ObjectID]bool{}
	for i, line := range in.Items {
		item, err := validPrescriptionLine(line)
		if err != nil {
			return nil, itemError(i, err)
		}
		if seen[item.DrugID] {
			return nil, itemError(i, &ValidationError{"this drug is already on the prescription"})
		}
		seen[item.DrugID] = true
		ids = append(ids, item.DrugID)
		items = append(items, item)
	}
	drugs, err := s.drugs.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	generics := make([]string, len(items))
	for i, it := range items {
		d, ok := drugs[it.DrugID]
		if !ok {
			return nil, itemError(i, &ValidationError{"drug_id does not match any drug"})
		}
		if !d.Active {
			return nil, itemError(i, &ValidationError{d.Name + " is deactivated"})
		}
		generics[i] = d.GenericName
	}

	// The interaction check. For now it finds nothing; the integration part connects the AI service
	// and must decide how to behave when that service is down (the prescription must still be possible).
	warnings, err := s.checker.Check(ctx, generics)
	if err != nil {
		return nil, fmt.Errorf("interaction check: %w", err)
	}
	if warnings == nil {
		warnings = []models.Warning{}
	}

	rx := &models.Prescription{
		PatientID: patientID, DoctorName: doctor, Items: items, Warnings: warnings,
		Status: models.RxPending, CreatedBy: actor.ID, CreatedAt: time.Now().UTC(),
	}
	if err := s.rx.Insert(ctx, rx); err != nil {
		return nil, err
	}
	return buildPrescriptionView(rx, patient, actor.Name, drugs), nil
}

// Get returns one prescription with the patient, drug and pharmacist names filled in.
func (s *PrescriptionService) Get(ctx context.Context, id bson.ObjectID) (*models.PrescriptionView, error) {
	rx, err := s.rx.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	patient, err := s.patients.FindByID(ctx, rx.PatientID)
	if errors.Is(err, repository.ErrNotFound) {
		patient = &models.Patient{ID: rx.PatientID}
	} else if err != nil {
		return nil, err
	}
	creator := ""
	if u, err := s.users.FindByID(ctx, rx.CreatedBy); err == nil {
		creator = u.Name
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	ids := make([]bson.ObjectID, len(rx.Items))
	for i, it := range rx.Items {
		ids[i] = it.DrugID
	}
	drugs, err := s.drugs.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	return buildPrescriptionView(rx, patient, creator, drugs), nil
}

func (s *PrescriptionService) List(ctx context.Context, in ListPrescriptionsInput) (*PrescriptionPage, error) {
	var f repository.PrescriptionFilter
	if in.Status != "" {
		st := models.PrescriptionStatus(in.Status)
		if st != models.RxPending && st != models.RxDispensed && st != models.RxCancelled {
			return nil, &ValidationError{"status must be pending, dispensed or cancelled"}
		}
		f.Status = st
	}
	if in.PatientID != "" {
		id, err := bson.ObjectIDFromHex(in.PatientID)
		if err != nil {
			return nil, &ValidationError{"patient_id is not a valid id"}
		}
		f.PatientID = &id
	}
	page, limit := normalizePaging(in.Page, in.Limit)
	rows, total, err := s.rx.List(ctx, f, int64(page-1)*int64(limit), int64(limit))
	if err != nil {
		return nil, err
	}
	return &PrescriptionPage{Prescriptions: rows, Page: page, Limit: limit, Total: total}, nil
}

// Cancel stops a pending prescription from being dispensed. A dispensed or already cancelled one cannot be cancelled.
func (s *PrescriptionService) Cancel(ctx context.Context, id bson.ObjectID) (*models.PrescriptionView, error) {
	if _, err := s.rx.FindByID(ctx, id); err != nil {
		return nil, err
	}
	ok, err := s.rx.Cancel(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrPrescriptionNotPending
	}
	return s.Get(ctx, id)
}

// ---------- helpers ----------

func validPrescriptionLine(in PrescriptionItemInput) (models.PrescriptionItem, error) {
	drugID, err := bson.ObjectIDFromHex(in.DrugID)
	if err != nil {
		return models.PrescriptionItem{}, &ValidationError{"drug_id is not a valid id"}
	}
	dose, err := validText("dose", in.Dose, 50)
	if err != nil {
		return models.PrescriptionItem{}, err
	}
	freq, err := validText("frequency", in.Frequency, 50)
	if err != nil {
		return models.PrescriptionItem{}, err
	}
	dur, err := validText("duration", in.Duration, 50)
	if err != nil {
		return models.PrescriptionItem{}, err
	}
	return models.PrescriptionItem{DrugID: drugID, Dose: dose, Frequency: freq, Duration: dur}, nil
}

func buildPrescriptionView(rx *models.Prescription, patient *models.Patient, creatorName string, drugs map[bson.ObjectID]models.Drug) *models.PrescriptionView {
	items := make([]models.PrescriptionItemView, len(rx.Items))
	for i, it := range rx.Items {
		d := drugs[it.DrugID]
		items[i] = models.PrescriptionItemView{
			DrugID: it.DrugID, DrugName: d.Name, GenericName: d.GenericName,
			Dose: it.Dose, Frequency: it.Frequency, Duration: it.Duration,
		}
	}
	warnings := rx.Warnings
	if warnings == nil {
		warnings = []models.Warning{}
	}
	return &models.PrescriptionView{
		ID:          rx.ID,
		Patient:     models.PrescriptionPatient{ID: patient.ID, Name: patient.Name, Phone: patient.Phone},
		DoctorName:  strings.TrimSpace(rx.DoctorName),
		Items:       items,
		Warnings:    warnings,
		Status:      rx.Status,
		CreatedBy:   models.SaleCashier{ID: rx.CreatedBy, Name: creatorName},
		CreatedAt:   rx.CreatedAt,
		DispensedAt: rx.DispensedAt,
	}
}
