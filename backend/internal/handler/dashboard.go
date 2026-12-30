package handler

import (
	"errors"
	"log"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/service"
)

type DashboardHandler struct {
	dashboard *service.DashboardService
}

func NewDashboardHandler(d *service.DashboardService) *DashboardHandler {
	return &DashboardHandler{dashboard: d}
}

// Get: GET /dashboard?tz=Asia/Colombo
func (h *DashboardHandler) Get(c *gin.Context) {
	d, err := h.dashboard.Get(c.Request.Context(), c.Query("tz"))
	if err != nil {
		var ve *service.ValidationError
		if errors.As(err, &ve) {
			BadRequest(c, ve.Message)
			return
		}
		log.Printf("dashboard: %v", err)
		Internal(c, "something went wrong")
		return
	}
	OK(c, d)
}
