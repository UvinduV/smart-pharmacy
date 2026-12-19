package handler

import (
	"github.com/gin-gonic/gin"

	"pharmacy/internal/models"
)

const userKey = "currentUser"

// SetCurrentUser stores the logged-in user on the request (called by the auth middleware).
func SetCurrentUser(c *gin.Context, u *models.User) { c.Set(userKey, u) }

// CurrentUser returns the logged-in user, or nil on a public route.
func CurrentUser(c *gin.Context) *models.User {
	if v, ok := c.Get(userKey); ok {
		if u, ok := v.(*models.User); ok {
			return u
		}
	}
	return nil
}
