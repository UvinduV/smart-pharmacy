package handler

import (
	"errors"
	"log"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

type PrescriptionHandler struct {
	rx *service.PrescriptionService
}

func NewPrescriptionHandler(rx *service.PrescriptionService) *PrescriptionHandler {
	return &PrescriptionHandler{rx: rx}
}

type createPrescriptionRequest struct {
	PatientID  string `json:"patient_id"`
	DoctorName string `json:"doctor_name"`
	Items      []struct {
		DrugID    string `json:"drug_id"`
		Dose      string `json:"dose"`
		Frequency string `json:"frequency"`
		Duration  string `json:"duration"`
	} `json:"items"`
}

// Create: POST /prescriptions
func (h *PrescriptionHandler) Create(c *gin.Context) {
	var req createPrescriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	in := service.CreatePrescriptionInput{PatientID: req.PatientID, DoctorName: req.DoctorName}
	for _, it := range req.Items {
		in.Items = append(in.Items, service.PrescriptionItemInput{DrugID: it.DrugID, Dose: it.Dose, Frequency: it.Frequency, Duration: it.Duration})
	}
	rx, err := h.rx.Create(c.Request.Context(), CurrentUser(c), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	Created(c, gin.H{"prescription": rx})
}

// List: GET /prescriptions?status=pending&patient_id=...&page=1&limit=20
func (h *PrescriptionHandler) List(c *gin.Context) {
	page, ok := intQuery(c, "page")
	if !ok {
		return
	}
	limit, ok := intQuery(c, "limit")
	if !ok {
		return
	}
	out, err := h.rx.List(c.Request.Context(), service.ListPrescriptionsInput{
		Status: c.Query("status"), PatientID: c.Query("patient_id"), Page: page, Limit: limit,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, out)
}

// Get: GET /prescriptions/:id
func (h *PrescriptionHandler) Get(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	rx, err := h.rx.Get(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"prescription": rx})
}

// Cancel: POST /prescriptions/:id/cancel
func (h *PrescriptionHandler) Cancel(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	rx, err := h.rx.Cancel(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"prescription": rx})
}

func (h *PrescriptionHandler) fail(c *gin.Context, err error) {
	var verr *service.ValidationError
	switch {
	case errors.As(err, &verr):
		BadRequest(c, verr.Message)
	case errors.Is(err, service.ErrPrescriptionNotPending):
		Conflict(c, err.Error())
	case errors.Is(err, repository.ErrNotFound):
		NotFound(c, "prescription not found")
	default:
		log.Printf("prescriptions: %v", err)
		Internal(c, "something went wrong")
	}
}
