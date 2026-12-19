package middleware

import (
	"slices"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/handler"
	"pharmacy/internal/models"
)

// RequireRole allows the request only if the logged-in user has one of the
// given roles. It must run after Authenticate.
//
//	r.POST("/drugs", middleware.Authenticate(auth), middleware.RequireRole(models.RoleAdmin, models.RolePharmacist), h.Create)
func RequireRole(roles ...models.Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		user := handler.CurrentUser(c)
		if user == nil {
			handler.Unauthorized(c, "login required")
			return
		}
		if !slices.Contains(roles, user.Role) {
			handler.Forbidden(c, "you do not have permission to do this")
			return
		}
		c.Next()
	}
}
