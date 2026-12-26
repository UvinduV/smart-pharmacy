package service

import (
	"context"
	"strings"
	"time"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
)

type StockService struct {
	stock *repository.StockRepository
}

func NewStockService(stock *repository.StockRepository) *StockService {
	return &StockService{stock: stock}
}

type ListStockInput struct {
	Query    string
	Category string
	Active   *bool // nil = active drugs only
	LowOnly  bool
	Page     int
	Limit    int
}

type StockPage struct {
	Stock []models.StockItem `json:"stock"`
	Page  int                `json:"page"`
	Limit int                `json:"limit"`
	Total int64              `json:"total"`
}

func (s *StockService) List(ctx context.Context, in ListStockInput) (*StockPage, error) {
	if len(in.Query) > 100 {
		return nil, &ValidationError{"search text is too long (max 100 characters)"}
	}
	if in.Active == nil {
		active := true // deactivated drugs are hidden unless asked for
		in.Active = &active
	}
	in.Page, in.Limit = normalizePaging(in.Page, in.Limit)

	items, total, err := s.stock.List(ctx,
		repository.StockFilter{Query: strings.TrimSpace(in.Query), Category: strings.TrimSpace(in.Category), Active: in.Active, LowOnly: in.LowOnly},
		time.Now().UTC(), int64(in.Page-1)*int64(in.Limit), int64(in.Limit))
	if err != nil {
		return nil, err
	}
	return &StockPage{Stock: items, Page: in.Page, Limit: in.Limit, Total: total}, nil
}
