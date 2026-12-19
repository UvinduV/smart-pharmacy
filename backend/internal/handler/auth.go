package handler

import (
	"errors"
	"log"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/service"
)

type AuthHandler struct {
	auth *service.AuthService
}

func NewAuthHandler(auth *service.AuthService) *AuthHandler {
	return &AuthHandler{auth: auth}
}

type loginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// Login: POST /auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "email and password are required")
		return
	}
	token, user, err := h.auth.Login(c.Request.Context(), req.Email, req.Password)
	if errors.Is(err, service.ErrInvalidCredentials) {
		Unauthorized(c, err.Error())
		return
	}
	if err != nil {
		log.Printf("login: %v", err)
		Internal(c, "could not log in")
		return
	}
	OK(c, gin.H{"token": token, "user": user})
}

// Me: GET /auth/me (needs the Authenticate middleware)
func (h *AuthHandler) Me(c *gin.Context) {
	OK(c, gin.H{"user": CurrentUser(c)})
}
