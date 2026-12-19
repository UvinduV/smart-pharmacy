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

var ErrSupplierNameTaken = errors.New("a supplier with this name already exists")

// Digits, spaces, + - ( ), 7 to 20 characters.
var phonePattern = regexp.MustCompile(`^[0-9+\-() ]{7,20}$`)

type SupplierService struct {
	suppliers *repository.SupplierRepository
}

func NewSupplierService(suppliers *repository.SupplierRepository) *SupplierService {
	return &SupplierService{suppliers: suppliers}
}

type SupplierInput struct {
	Name    string
	Phone   string
	Email   string
	Address string
}

// UpdateSupplierInput changes only the fields that are not nil. An empty string clears phone, email or address.
type UpdateSupplierInput struct {
	Name    *string
	Phone   *string
	Email   *string
	Address *string
}

type SupplierPage struct {
	Suppliers []models.Supplier `json:"suppliers"`
	Page      int               `json:"page"`
	Limit     int               `json:"limit"`
	Total     int64             `json:"total"`
}

func (s *SupplierService) Create(ctx context.Context, in SupplierInput) (*models.Supplier, error) {
	name, err := validText("name", in.Name, 150)
	if err != nil {
		return nil, err
	}
	phone, err := validOptionalPhone(in.Phone)
	if err != nil {
		return nil, err
	}
	email, err := validOptionalEmail(in.Email)
	if err != nil {
		return nil, err
	}
	address, err := validOptionalAddress(in.Address)
	if err != nil {
		return nil, err
	}
	if err := s.checkNameFree(ctx, name, nil); err != nil {
		return nil, err
	}

	sup := &models.Supplier{Name: name, Phone: phone, Email: email, Address: address}
	if err := s.suppliers.Insert(ctx, sup); err != nil {
		return nil, err
	}
	return sup, nil
}

func (s *SupplierService) Get(ctx context.Context, id bson.ObjectID) (*models.Supplier, error) {
	return s.suppliers.FindByID(ctx, id)
}

func (s *SupplierService) List(ctx context.Context, query string, page, limit int) (*SupplierPage, error) {
	if len(query) > 100 {
		return nil, &ValidationError{"search text is too long (max 100 characters)"}
	}
	page, limit = normalizePaging(page, limit)
	list, total, err := s.suppliers.List(ctx, strings.TrimSpace(query), int64(page-1)*int64(limit), int64(limit))
	if err != nil {
		return nil, err
	}
	return &SupplierPage{Suppliers: list, Page: page, Limit: limit, Total: total}, nil
}

func (s *SupplierService) Update(ctx context.Context, id bson.ObjectID, in UpdateSupplierInput) (*models.Supplier, error) {
	set := bson.M{}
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
	if in.Phone != nil {
		v, err := validOptionalPhone(*in.Phone)
		if err != nil {
			return nil, err
		}
		set["phone"] = v
	}
	if in.Email != nil {
		v, err := validOptionalEmail(*in.Email)
		if err != nil {
			return nil, err
		}
		set["email"] = v
	}
	if in.Address != nil {
		v, err := validOptionalAddress(*in.Address)
		if err != nil {
			return nil, err
		}
		set["address"] = v
	}
	if len(set) == 0 {
		return nil, &ValidationError{"nothing to update"}
	}
	return s.suppliers.UpdateFields(ctx, id, set)
}

func (s *SupplierService) checkNameFree(ctx context.Context, name string, exclude *bson.ObjectID) error {
	taken, err := s.suppliers.NameTaken(ctx, name, exclude)
	if err != nil {
		return err
	}
	if taken {
		return ErrSupplierNameTaken
	}
	return nil
}

// ---------- validation (blank is allowed for these) ----------

func validOptionalPhone(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v != "" && !phonePattern.MatchString(v) {
		return "", &ValidationError{"phone must be 7 to 20 characters: digits, spaces, + - ( )"}
	}
	return v, nil
}

func validOptionalEmail(v string) (string, error) {
	if strings.TrimSpace(v) == "" {
		return "", nil
	}
	return validEmail(v)
}

func validOptionalAddress(v string) (string, error) {
	v = strings.TrimSpace(v)
	if len(v) > 300 {
		return "", &ValidationError{"address is too long (max 300 characters)"}
	}
	return v, nil
}
