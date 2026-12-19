package handler

import (
	"errors"
	"log"
	"strconv"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

type DrugHandler struct {
	drugs *service.DrugService
}

func NewDrugHandler(drugs *service.DrugService) *DrugHandler {
	return &DrugHandler{drugs: drugs}
}

type createDrugRequest struct {
	Name              string `json:"name"`
	GenericName       string `json:"generic_name"`
	Category          string `json:"category"`
	Unit              string `json:"unit"`
	ReorderLevel      int    `json:"reorder_level"`
	DefaultSupplierID string `json:"default_supplier_id"`
}

type updateDrugRequest struct {
	Name              *string `json:"name"`
	GenericName       *string `json:"generic_name"`
	Category          *string `json:"category"`
	Unit              *string `json:"unit"`
	ReorderLevel      *int    `json:"reorder_level"`
	DefaultSupplierID *string `json:"default_supplier_id"` // "" clears it
}

// Create: POST /drugs
func (h *DrugHandler) Create(c *gin.Context) {
	var req createDrugRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	d, err := h.drugs.Create(c.Request.Context(), service.CreateDrugInput{
		Name: req.Name, GenericName: req.GenericName, Category: req.Category, Unit: req.Unit,
		ReorderLevel: req.ReorderLevel, DefaultSupplierID: req.DefaultSupplierID,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	Created(c, gin.H{"drug": d})
}

// List: GET /drugs?q=para&category=Analgesic&active=true&page=1&limit=20
func (h *DrugHandler) List(c *gin.Context) {
	in := service.ListDrugsInput{Query: c.Query("q"), Category: c.Query("category")}

	if v := c.Query("active"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			BadRequest(c, "active must be true or false")
			return
		}
		in.Active = &b
	}
	var ok bool
	if in.Page, ok = intQuery(c, "page"); !ok {
		return
	}
	if in.Limit, ok = intQuery(c, "limit"); !ok {
		return
	}

	page, err := h.drugs.List(c.Request.Context(), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, page)
}

// Get: GET /drugs/:id
func (h *DrugHandler) Get(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	d, err := h.drugs.Get(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"drug": d})
}

// Update: PUT /drugs/:id (only the fields you send are changed)
func (h *DrugHandler) Update(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	var req updateDrugRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	d, err := h.drugs.Update(c.Request.Context(), id, service.UpdateDrugInput{
		Name: req.Name, GenericName: req.GenericName, Category: req.Category, Unit: req.Unit,
		ReorderLevel: req.ReorderLevel, DefaultSupplierID: req.DefaultSupplierID,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"drug": d})
}

// SetStatus: PATCH /drugs/:id/status with {"active": true|false}
func (h *DrugHandler) SetStatus(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	var req statusRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Active == nil {
		BadRequest(c, `"active" (true or false) is required`)
		return
	}
	d, err := h.drugs.SetActive(c.Request.Context(), id, *req.Active)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"drug": d})
}

// intQuery reads an optional whole-number query parameter. On a bad value it answers 400.
func intQuery(c *gin.Context, name string) (int, bool) {
	v := c.Query(name)
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		BadRequest(c, name+" must be a whole number")
		return 0, false
	}
	return n, true
}

func (h *DrugHandler) fail(c *gin.Context, err error) {
	var verr *service.ValidationError
	switch {
	case errors.As(err, &verr):
		BadRequest(c, verr.Message)
	case errors.Is(err, service.ErrDrugNameTaken):
		Conflict(c, err.Error())
	case errors.Is(err, repository.ErrNotFound):
		NotFound(c, "drug not found")
	default:
		log.Printf("drugs: %v", err)
		Internal(c, "something went wrong")
	}
}
