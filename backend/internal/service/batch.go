package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
)

var ErrBatchExists = errors.New("this drug already has a batch with this batch number")

const (
	maxQuantity = 1_000_000
	maxPrice    = 100_000_000_00 // 100 million, in cents
	dateLayout  = "2006-01-02"
)

type BatchService struct {
	batches *repository.BatchRepository
	drugs   *repository.DrugRepository
}

func NewBatchService(batches *repository.BatchRepository, drugs *repository.DrugRepository) *BatchService {
	return &BatchService{batches: batches, drugs: drugs}
}

type CreateBatchInput struct {
	DrugID     string
	BatchNo    string
	Quantity   int
	CostPrice  int64  // cents per unit
	SellPrice  int64  // cents per unit
	ExpiryDate string // YYYY-MM-DD
	SupplierID string
}

func (s *BatchService) Create(ctx context.Context, in CreateBatchInput) (*models.Batch, error) {
	drugID, err := bson.ObjectIDFromHex(in.DrugID)
	if err != nil {
		return nil, &ValidationError{"drug_id is not a valid id"}
	}
	supplierID, err := bson.ObjectIDFromHex(in.SupplierID)
	if err != nil {
		return nil, &ValidationError{"supplier_id is not a valid id"}
	}
	batchNo, err := validText("batch_no", in.BatchNo, 50)
	if err != nil {
		return nil, err
	}
	if in.Quantity < 1 || in.Quantity > maxQuantity {
		return nil, &ValidationError{"quantity must be between 1 and 1000000"}
	}
	if in.CostPrice < 0 || in.CostPrice > maxPrice {
		return nil, &ValidationError{"cost_price must be 0 or more (in cents)"}
	}
	if in.SellPrice < 1 || in.SellPrice > maxPrice {
		return nil, &ValidationError{"sell_price must be more than 0 (in cents)"}
	}
	now := time.Now().UTC()
	expiry, err := validExpiry(in.ExpiryDate, now)
	if err != nil {
		return nil, err
	}

	drug, err := s.drugs.FindByID(ctx, drugID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, &ValidationError{"drug_id does not match any drug"}
	}
	if err != nil {
		return nil, err
	}
	if !drug.Active {
		return nil, &ValidationError{"this drug is deactivated; reactivate it before adding stock"}
	}
	ok, err := s.drugs.SupplierExists(ctx, supplierID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &ValidationError{"supplier_id does not match any supplier"}
	}

	b := &models.Batch{
		DrugID: drugID, BatchNo: batchNo,
		InitialQuantity: in.Quantity, Quantity: in.Quantity,
		CostPrice: in.CostPrice, SellPrice: in.SellPrice,
		ExpiryDate: expiry, SupplierID: supplierID, ReceivedAt: now,
	}
	if err := s.batches.Insert(ctx, b); errors.Is(err, repository.ErrDuplicate) {
		return nil, ErrBatchExists
	} else if err != nil {
		return nil, err
	}
	return b, nil
}

func (s *BatchService) Get(ctx context.Context, id bson.ObjectID) (*models.Batch, error) {
	return s.batches.FindByID(ctx, id)
}

// ListByDrug returns the batches of one drug, earliest expiry first.
func (s *BatchService) ListByDrug(ctx context.Context, drugID bson.ObjectID, f repository.BatchFilter) ([]models.Batch, error) {
	if _, err := s.drugs.FindByID(ctx, drugID); err != nil {
		return nil, err // ErrNotFound becomes a 404 "drug not found"
	}
	return s.batches.ListByDrug(ctx, drugID, f, time.Now().UTC())
}

// validExpiry parses YYYY-MM-DD and requires a date after today.
func validExpiry(v string, now time.Time) (time.Time, error) {
	t, err := time.Parse(dateLayout, strings.TrimSpace(v))
	if err != nil {
		return time.Time{}, &ValidationError{"expiry_date must be a date like 2027-06-30"}
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if !t.After(today) {
		return time.Time{}, &ValidationError{"expiry_date must be after today"}
	}
	return t, nil
}
