package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

type SaleHandler struct {
	sales *service.SaleService
}

func NewSaleHandler(sales *service.SaleService) *SaleHandler {
	return &SaleHandler{sales: sales}
}

type createSaleRequest struct {
	Items []struct {
		DrugID   string `json:"drug_id"`
		Quantity int    `json:"quantity"`
	} `json:"items"`
	PrescriptionID string `json:"prescription_id"` // optional
}

// Create: POST /sales
func (h *SaleHandler) Create(c *gin.Context) {
	var req createSaleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	in := service.CreateSaleInput{PrescriptionID: req.PrescriptionID}
	for _, it := range req.Items {
		in.Items = append(in.Items, service.SaleLineInput{DrugID: it.DrugID, Quantity: it.Quantity})
	}
	sale, err := h.sales.Create(c.Request.Context(), CurrentUser(c), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	Created(c, gin.H{"sale": sale})
}

// List: GET /sales?from=2026-12-01&to=2026-12-31&cashier_id=...&page=1&limit=20
func (h *SaleHandler) List(c *gin.Context) {
	page, ok := intQuery(c, "page")
	if !ok {
		return
	}
	limit, ok := intQuery(c, "limit")
	if !ok {
		return
	}
	out, err := h.sales.List(c.Request.Context(), CurrentUser(c), service.ListSalesInput{
		From: c.Query("from"), To: c.Query("to"), CashierID: c.Query("cashier_id"), Page: page, Limit: limit,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, out)
}

// Get: GET /sales/:id (the invoice)
func (h *SaleHandler) Get(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	sale, err := h.sales.Get(c.Request.Context(), CurrentUser(c), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"sale": sale})
}

func (h *SaleHandler) fail(c *gin.Context, err error) {
	var verr *service.ValidationError
	var short *service.InsufficientStockError
	switch {
	case errors.As(err, &verr):
		BadRequest(c, verr.Message)
	case errors.As(err, &short):
		Fail(c, http.StatusConflict, "insufficient_stock", short.Error())
	case errors.Is(err, service.ErrPrescriptionNotPending):
		Conflict(c, err.Error())
	case errors.Is(err, service.ErrStockChanged):
		Fail(c, http.StatusConflict, "stock_changed", err.Error())
	case errors.Is(err, repository.ErrNotFound):
		NotFound(c, "sale not found")
	default:
		log.Printf("sales: %v", err)
		Internal(c, "something went wrong")
	}
}
