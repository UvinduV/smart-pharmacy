package handler

import (
	"errors"
	"log"
	"strconv"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

type BatchHandler struct {
	batches *service.BatchService
}

func NewBatchHandler(batches *service.BatchService) *BatchHandler {
	return &BatchHandler{batches: batches}
}

// Prices are whole numbers in cents (for example 350 means 3.50).
type createBatchRequest struct {
	DrugID     string `json:"drug_id"`
	BatchNo    string `json:"batch_no"`
	Quantity   int    `json:"quantity"`
	CostPrice  int64  `json:"cost_price"`
	SellPrice  int64  `json:"sell_price"`
	ExpiryDate string `json:"expiry_date"` // YYYY-MM-DD
	SupplierID string `json:"supplier_id"`
}

// Create: POST /batches
func (h *BatchHandler) Create(c *gin.Context) {
	var req createBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body (prices are whole numbers in cents)")
		return
	}
	b, err := h.batches.Create(c.Request.Context(), service.CreateBatchInput{
		DrugID: req.DrugID, BatchNo: req.BatchNo, Quantity: req.Quantity,
		CostPrice: req.CostPrice, SellPrice: req.SellPrice,
		ExpiryDate: req.ExpiryDate, SupplierID: req.SupplierID,
	})
	if err != nil {
		h.fail(c, err, "")
		return
	}
	Created(c, gin.H{"batch": b})
}

// Get: GET /batches/:id
func (h *BatchHandler) Get(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	b, err := h.batches.Get(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err, "batch not found")
		return
	}
	OK(c, gin.H{"batch": b})
}

// ListByDrug: GET /drugs/:id/batches?in_stock=true&exclude_expired=true
func (h *BatchHandler) ListByDrug(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	var f repository.BatchFilter
	for name, target := range map[string]*bool{"in_stock": &f.InStock, "exclude_expired": &f.ExcludeExpired} {
		if v := c.Query(name); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				BadRequest(c, name+" must be true or false")
				return
			}
			*target = b
		}
	}
	batches, err := h.batches.ListByDrug(c.Request.Context(), id, f)
	if err != nil {
		h.fail(c, err, "drug not found")
		return
	}
	OK(c, gin.H{"batches": batches})
}

// fail maps service errors to HTTP responses. notFoundMsg says what was missing on a 404.
func (h *BatchHandler) fail(c *gin.Context, err error, notFoundMsg string) {
	var verr *service.ValidationError
	switch {
	case errors.As(err, &verr):
		BadRequest(c, verr.Message)
	case errors.Is(err, service.ErrBatchExists):
		Conflict(c, err.Error())
	case errors.Is(err, repository.ErrNotFound):
		NotFound(c, notFoundMsg)
	default:
		log.Printf("batches: %v", err)
		Internal(c, "something went wrong")
	}
}
