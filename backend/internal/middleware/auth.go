package middleware

import (
	"errors"
	"log"
	"strings"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/handler"
	"pharmacy/internal/service"
)

// Authenticate requires a valid "Authorization: Bearer <token>" header and
// stores the current user on the request.
func Authenticate(auth *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		token, found := strings.CutPrefix(header, "Bearer ")
		if !found || strings.TrimSpace(token) == "" {
			handler.Unauthorized(c, "missing bearer token")
			return
		}
		user, err := auth.Authenticate(c.Request.Context(), strings.TrimSpace(token))
		if errors.Is(err, service.ErrInvalidToken) {
			handler.Unauthorized(c, err.Error())
			return
		}
		if err != nil {
			log.Printf("authenticate: %v", err)
			handler.Internal(c, "could not verify token")
			return
		}
		handler.SetCurrentUser(c, user)
		c.Next()
	}
}
