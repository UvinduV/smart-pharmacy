package handler

import (
	"errors"
	"log"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

type PurchaseOrderHandler struct {
	orders *service.PurchaseOrderService
}

func NewPurchaseOrderHandler(orders *service.PurchaseOrderService) *PurchaseOrderHandler {
	return &PurchaseOrderHandler{orders: orders}
}

// Prices are whole numbers in cents. batch_no and expiry_date are optional here.
type orderItemRequest struct {
	DrugID     string `json:"drug_id"`
	Quantity   int    `json:"quantity"`
	CostPrice  int64  `json:"cost_price"`
	SellPrice  int64  `json:"sell_price"`
	BatchNo    string `json:"batch_no"`
	ExpiryDate string `json:"expiry_date"` // YYYY-MM-DD
}

type createOrderRequest struct {
	SupplierID string             `json:"supplier_id"`
	Items      []orderItemRequest `json:"items"`
}

// Create: POST /purchase-orders
func (h *PurchaseOrderHandler) Create(c *gin.Context) {
	var req createOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body (prices are whole numbers in cents)")
		return
	}
	in := service.CreateOrderInput{SupplierID: req.SupplierID}
	for _, it := range req.Items {
		in.Items = append(in.Items, service.OrderItemInput{
			DrugID: it.DrugID, Quantity: it.Quantity, CostPrice: it.CostPrice,
			SellPrice: it.SellPrice, BatchNo: it.BatchNo, ExpiryDate: it.ExpiryDate,
		})
	}
	po, err := h.orders.Create(c.Request.Context(), CurrentUser(c), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	Created(c, gin.H{"order": po})
}

// List: GET /purchase-orders?status=ordered&supplier_id=...&page=1&limit=20
func (h *PurchaseOrderHandler) List(c *gin.Context) {
	page, ok := intQuery(c, "page")
	if !ok {
		return
	}
	limit, ok := intQuery(c, "limit")
	if !ok {
		return
	}
	out, err := h.orders.List(c.Request.Context(), service.ListOrdersInput{
		Status: c.Query("status"), SupplierID: c.Query("supplier_id"), Page: page, Limit: limit,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, out)
}

// Get: GET /purchase-orders/:id
func (h *PurchaseOrderHandler) Get(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	po, err := h.orders.Get(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"order": po})
}

func (h *PurchaseOrderHandler) fail(c *gin.Context, err error) {
	var verr *service.ValidationError
	switch {
	case errors.As(err, &verr):
		BadRequest(c, verr.Message)
	case errors.Is(err, repository.ErrNotFound):
		NotFound(c, "purchase order not found")
	default:
		log.Printf("purchase orders: %v", err)
		Internal(c, "something went wrong")
	}
}
