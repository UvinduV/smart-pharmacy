package service

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
)

var ErrPatientPhoneTaken = errors.New("a patient with this phone number already exists")

// 7 to 15 digits, with an optional leading + (the international limit is 15 digits).
var patientPhonePattern = regexp.MustCompile(`^\+?[0-9]{7,15}$`)

const maxAge = 130

type PatientService struct {
	patients *repository.PatientRepository
}

func NewPatientService(patients *repository.PatientRepository) *PatientService {
	return &PatientService{patients: patients}
}

type CreatePatientInput struct {
	Name  string
	Phone string
	Age   *int
}

// UpdatePatientInput changes only what is set. To change the age, set SetAge: Age nil removes it.
type UpdatePatientInput struct {
	Name   *string
	Phone  *string
	SetAge bool
	Age    *int
}

type PatientPage struct {
	Patients []models.Patient `json:"patients"`
	Page     int              `json:"page"`
	Limit    int              `json:"limit"`
	Total    int64            `json:"total"`
}

func (s *PatientService) Create(ctx context.Context, in CreatePatientInput) (*models.Patient, error) {
	name, err := validName(in.Name)
	if err != nil {
		return nil, err
	}
	phone, err := validPatientPhone(in.Phone)
	if err != nil {
		return nil, err
	}
	if err := validAge(in.Age); err != nil {
		return nil, err
	}
	p := &models.Patient{Name: name, Phone: phone, Age: in.Age}
	if err := s.patients.Insert(ctx, p); errors.Is(err, repository.ErrDuplicate) {
		return nil, ErrPatientPhoneTaken
	} else if err != nil {
		return nil, err
	}
	return p, nil
}

func (s *PatientService) Get(ctx context.Context, id bson.ObjectID) (*models.Patient, error) {
	return s.patients.FindByID(ctx, id)
}

func (s *PatientService) List(ctx context.Context, query string, page, limit int) (*PatientPage, error) {
	query = strings.TrimSpace(query)
	if len(query) > 100 {
		return nil, &ValidationError{"search text is too long (max 100 characters)"}
	}
	page, limit = normalizePaging(page, limit)
	rows, total, err := s.patients.List(ctx, query, normalizePhone(query), int64(page-1)*int64(limit), int64(limit))
	if err != nil {
		return nil, err
	}
	return &PatientPage{Patients: rows, Page: page, Limit: limit, Total: total}, nil
}

func (s *PatientService) Update(ctx context.Context, id bson.ObjectID, in UpdatePatientInput) (*models.Patient, error) {
	set, unset := bson.M{}, bson.M{}
	if in.Name != nil {
		name, err := validName(*in.Name)
		if err != nil {
			return nil, err
		}
		set["name"] = name
	}
	if in.Phone != nil {
		phone, err := validPatientPhone(*in.Phone)
		if err != nil {
			return nil, err
		}
		set["phone"] = phone
	}
	if in.SetAge {
		if in.Age == nil {
			unset["age"] = ""
		} else {
			if err := validAge(in.Age); err != nil {
				return nil, err
			}
			set["age"] = *in.Age
		}
	}
	if len(set) == 0 && len(unset) == 0 {
		return nil, &ValidationError{"nothing to update"}
	}
	update := bson.M{}
	if len(set) > 0 {
		update["$set"] = set
	}
	if len(unset) > 0 {
		update["$unset"] = unset
	}
	p, err := s.patients.Update(ctx, id, update)
	if errors.Is(err, repository.ErrDuplicate) {
		return nil, ErrPatientPhoneTaken
	}
	return p, err
}

// ---------- validation ----------

// normalizePhone removes spaces, dashes, dots and brackets, so "077 123-4567" and "0771234567"
// are the same number (and cannot be registered twice).
func normalizePhone(v string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '-', '.', '(', ')':
			return -1
		}
		return r
	}, strings.TrimSpace(v))
}

func validPatientPhone(v string) (string, error) {
	p := normalizePhone(v)
	if !patientPhonePattern.MatchString(p) {
		return "", &ValidationError{"phone must be 7 to 15 digits (a leading + is allowed)"}
	}
	return p, nil
}

func validAge(a *int) error {
	if a != nil && (*a < 0 || *a > maxAge) {
		return &ValidationError{"age must be between 0 and 130"}
	}
	return nil
}
