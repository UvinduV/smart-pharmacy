package handler

import (
	"errors"
	"log"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/models"
	"pharmacy/internal/repository"
	"pharmacy/internal/service"
)

type UserHandler struct {
	users *service.UserService
}

func NewUserHandler(users *service.UserService) *UserHandler {
	return &UserHandler{users: users}
}

type createUserRequest struct {
	Name     string      `json:"name"`
	Email    string      `json:"email"`
	Password string      `json:"password"`
	Role     models.Role `json:"role"`
}

type updateUserRequest struct {
	Name     *string      `json:"name"`
	Email    *string      `json:"email"`
	Role     *models.Role `json:"role"`
	Password *string      `json:"password"`
}

type statusRequest struct {
	Active *bool `json:"active"`
}

// Create: POST /users
func (h *UserHandler) Create(c *gin.Context) {
	var req createUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	u, err := h.users.Create(c.Request.Context(), service.CreateUserInput{
		Name: req.Name, Email: req.Email, Password: req.Password, Role: req.Role,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	Created(c, gin.H{"user": u})
}

// List: GET /users
func (h *UserHandler) List(c *gin.Context) {
	users, err := h.users.List(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"users": users})
}

// Get: GET /users/:id
func (h *UserHandler) Get(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	u, err := h.users.Get(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"user": u})
}

// Update: PUT /users/:id (only the fields you send are changed)
func (h *UserHandler) Update(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	var req updateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	u, err := h.users.Update(c.Request.Context(), CurrentUser(c), id, service.UpdateUserInput{
		Name: req.Name, Email: req.Email, Role: req.Role, Password: req.Password,
	})
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"user": u})
}

// SetStatus: PATCH /users/:id/status with {"active": true|false}
func (h *UserHandler) SetStatus(c *gin.Context) {
	id, ok := idParam(c, "id")
	if !ok {
		return
	}
	var req statusRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Active == nil {
		BadRequest(c, `"active" (true or false) is required`)
		return
	}
	u, err := h.users.SetActive(c.Request.Context(), CurrentUser(c), id, *req.Active)
	if err != nil {
		h.fail(c, err)
		return
	}
	OK(c, gin.H{"user": u})
}

// fail maps service errors to HTTP responses.
func (h *UserHandler) fail(c *gin.Context, err error) {
	var verr *service.ValidationError
	switch {
	case errors.As(err, &verr):
		BadRequest(c, verr.Message)
	case errors.Is(err, service.ErrEmailTaken):
		Conflict(c, err.Error())
	case errors.Is(err, service.ErrSelfChange):
		Forbidden(c, err.Error())
	case errors.Is(err, repository.ErrNotFound):
		NotFound(c, "user not found")
	default:
		log.Printf("users: %v", err)
		Internal(c, "something went wrong")
	}
}
