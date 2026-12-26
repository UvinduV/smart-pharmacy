package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

type PatientHandler struct {
	patients *service.PatientService
}

func NewPatientHandler(patients *service.PatientService) *PatientHandler {
	return &PatientHandler{patients: patients}
}

type createPatientRequest struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Age   *int   `json:"age"`
}

// Create: POST /patients
func (h *PatientHandler) Create(c *gin.Context) {
	var req createPatientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	p, err := h.patients.Create(c.Request.Context(), service.CreatePatientInput{Name: req.Name, Phone: req.Phone, Age: req.Age})
	if err != nil {
		h.fail(c, err)
		return
	}
	Created(c, gin.H{"patient": p})
}

// List: GET /patients?q=nimal&page=1&limit=20 (q matches part of the name or the phone number)
func (h *PatientHandler) List(c *gin.Context) {
	page, ok := intQuery(c, "page")
	if !ok {
		return
	}
	limit, ok := intQuery(c, "limit")
	if !ok {
		return
	}
	out, err := h.patients.List(c.Request.Context(), c.Query("q"), page, limit)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, out)
}

// Get: GET /patients/:id
func (h *PatientHandler) Get(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	p, err := h.patients.Get(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"patient": p})
}

type updatePatientRequest struct {
	Name  *string         `json:"name"`
	Phone *string         `json:"phone"`
	Age   json.RawMessage `json:"age"` // absent = keep, null = remove, number = set
}

// Update: PUT /patients/:id (only the fields you send are changed; "age": null removes the age)
func (h *PatientHandler) Update(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	var req updatePatientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	in := service.UpdatePatientInput{Name: req.Name, Phone: req.Phone}
	if req.Age != nil {
		in.SetAge = true
		if !bytes.Equal(bytes.TrimSpace(req.Age), []byte("null")) {
			var age int
			if err := json.Unmarshal(req.Age, &age); err != nil {
				BadRequest(c, "age must be a whole number or null")
				return
			}
			in.Age = &age
		}
	}
	p, err := h.patients.Update(c.Request.Context(), id, in)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"patient": p})
}

func (h *PatientHandler) fail(c *gin.Context, err error) {
	var verr *service.ValidationError
	switch {
	case errors.As(err, &verr):
		BadRequest(c, verr.Message)
	case errors.Is(err, service.ErrPatientPhoneTaken):
		Conflict(c, err.Error())
	case errors.Is(err, repository.ErrNotFound):
		NotFound(c, "patient not found")
	default:
		log.Printf("patients: %v", err)
		Internal(c, "something went wrong")
	}
}
