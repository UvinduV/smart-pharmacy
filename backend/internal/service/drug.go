package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
)

var ErrDrugNameTaken = errors.New("a drug with this name already exists")

const (
	defaultLimit = 20
	maxLimit     = 100
)

type DrugService struct {
	drugs *repository.DrugRepository
}

func NewDrugService(drugs *repository.DrugRepository) *DrugService {
	return &DrugService{drugs: drugs}
}

type CreateDrugInput struct {
	Name              string
	GenericName       string
	Category          string
	Unit              string
	ReorderLevel      int
	DefaultSupplierID string // optional, hex id
}

// UpdateDrugInput changes only the fields that are not nil.
// DefaultSupplierID: nil = keep, "" = clear, otherwise a supplier id.
type UpdateDrugInput struct {
	Name              *string
	GenericName       *string
	Category          *string
	Unit              *string
	ReorderLevel      *int
	DefaultSupplierID *string
}

type ListDrugsInput struct {
	Query    string
	Category string
	Active   *bool
	Page     int
	Limit    int
}

type DrugPage struct {
	Drugs []models.Drug `json:"drugs"`
	Page  int           `json:"page"`
	Limit int           `json:"limit"`
	Total int64         `json:"total"`
}

func (s *DrugService) Create(ctx context.Context, in CreateDrugInput) (*models.Drug, error) {
	name, err := validText("name", in.Name, 150)
	if err != nil {
		return nil, err
	}
	generic, err := validGeneric(in.GenericName)
	if err != nil {
		return nil, err
	}
	category, err := validText("category", in.Category, 60)
	if err != nil {
		return nil, err
	}
	unit, err := validText("unit", in.Unit, 30)
	if err != nil {
		return nil, err
	}
	if err := validReorder(in.ReorderLevel); err != nil {
		return nil, err
	}
	if err := s.checkNameFree(ctx, name, nil); err != nil {
		return nil, err
	}

	d := &models.Drug{
		Name: name, GenericName: generic, Category: category, Unit: unit,
		ReorderLevel: in.ReorderLevel, Active: true, CreatedAt: time.Now().UTC(),
	}
	if in.DefaultSupplierID != "" {
		sid, err := s.supplierID(ctx, in.DefaultSupplierID)
		if err != nil {
			return nil, err
		}
		d.DefaultSupplierID = &sid
	}
	if err := s.drugs.Insert(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

func (s *DrugService) Get(ctx context.Context, id bson.ObjectID) (*models.Drug, error) {
	return s.drugs.FindByID(ctx, id)
}

func (s *DrugService) List(ctx context.Context, in ListDrugsInput) (*DrugPage, error) {
	if len(in.Query) > 100 {
		return nil, &ValidationError{"search text is too long (max 100 characters)"}
	}
	if in.Page < 1 {
		in.Page = 1
	}
	if in.Limit < 1 {
		in.Limit = defaultLimit
	}
	if in.Limit > maxLimit {
		in.Limit = maxLimit
	}
	drugs, total, err := s.drugs.List(ctx,
		repository.DrugFilter{Query: strings.TrimSpace(in.Query), Category: strings.TrimSpace(in.Category), Active: in.Active},
		int64(in.Page-1)*int64(in.Limit), int64(in.Limit))
	if err != nil {
		return nil, err
	}
	return &DrugPage{Drugs: drugs, Page: in.Page, Limit: in.Limit, Total: total}, nil
}

func (s *DrugService) Update(ctx context.Context, id bson.ObjectID, in UpdateDrugInput) (*models.Drug, error) {
	set, unset := bson.M{}, bson.M{}

	if in.Name != nil {
		name, err := validText("name", *in.Name, 150)
		if err != nil {
			return nil, err
		}
		if err := s.checkNameFree(ctx, name, &id); err != nil {
			return nil, err
		}
		set["name"] = name
	}
	if in.GenericName != nil {
		g, err := validGeneric(*in.GenericName)
		if err != nil {
			return nil, err
		}
		set["generic_name"] = g
	}
	if in.Category != nil {
		v, err := validText("category", *in.Category, 60)
		if err != nil {
			return nil, err
		}
		set["category"] = v
	}
	if in.Unit != nil {
		v, err := validText("unit", *in.Unit, 30)
		if err != nil {
			return nil, err
		}
		set["unit"] = v
	}
	if in.ReorderLevel != nil {
		if err := validReorder(*in.ReorderLevel); err != nil {
			return nil, err
		}
		set["reorder_level"] = *in.ReorderLevel
	}
	if in.DefaultSupplierID != nil {
		if *in.DefaultSupplierID == "" {
			unset["default_supplier_id"] = ""
		} else {
			sid, err := s.supplierID(ctx, *in.DefaultSupplierID)
			if err != nil {
				return nil, err
			}
			set["default_supplier_id"] = sid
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
	return s.drugs.Update(ctx, id, update)
}

// SetActive deactivates (or reactivates) a drug. Drugs are never deleted, so old sales stay valid.
func (s *DrugService) SetActive(ctx context.Context, id bson.ObjectID, active bool) (*models.Drug, error) {
	return s.drugs.Update(ctx, id, bson.M{"$set": bson.M{"active": active}})
}

func (s *DrugService) checkNameFree(ctx context.Context, name string, exclude *bson.ObjectID) error {
	taken, err := s.drugs.NameTaken(ctx, name, exclude)
	if err != nil {
		return err
	}
	if taken {
		return ErrDrugNameTaken
	}
	return nil
}

func (s *DrugService) supplierID(ctx context.Context, hex string) (bson.ObjectID, error) {
	id, err := bson.ObjectIDFromHex(hex)
	if err != nil {
		return id, &ValidationError{"default_supplier_id is not a valid id"}
	}
	ok, err := s.drugs.SupplierExists(ctx, id)
	if err != nil {
		return id, err
	}
	if !ok {
		return id, &ValidationError{"default_supplier_id does not match any supplier"}
	}
	return id, nil
}

// ---------- validation ----------

func validText(field, v string, max int) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > max {
		return "", &ValidationError{field + " is required (max " + strconv.Itoa(max) + " characters)"}
	}
	return v, nil
}

// validGeneric returns the generic name lowercased, because interactions match on it.
func validGeneric(v string) (string, error) {
	v, err := validText("generic_name", v, 100)
	return strings.ToLower(v), err
}

func validReorder(n int) error {
	if n < 0 || n > 1_000_000 {
		return &ValidationError{"reorder_level must be between 0 and 1000000"}
	}
	return nil
}
