package handler

import (
	"errors"
	"log"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/service"
)

type AlertHandler struct {
	alerts *service.AlertService
}

func NewAlertHandler(alerts *service.AlertService) *AlertHandler {
	return &AlertHandler{alerts: alerts}
}

// Expiring: GET /alerts/expiry?days=30&page=1&limit=20 (days: 1 to 365, default 30; the usual tabs are 30, 60 and 90)
func (h *AlertHandler) Expiring(c *gin.Context) {
	days, ok := intQuery(c, "days")
	if !ok {
		return
	}
	page, ok := intQuery(c, "page")
	if !ok {
		return
	}
	limit, ok := intQuery(c, "limit")
	if !ok {
		return
	}
	out, err := h.alerts.Expiring(c.Request.Context(), days, page, limit)
	h.reply(c, out, err)
}

// Expired: GET /alerts/expired
func (h *AlertHandler) Expired(c *gin.Context) {
	page, ok := intQuery(c, "page")
	if !ok {
		return
	}
	limit, ok := intQuery(c, "limit")
	if !ok {
		return
	}
	out, err := h.alerts.Expired(c.Request.Context(), page, limit)
	h.reply(c, out, err)
}

func (h *AlertHandler) reply(c *gin.Context, out *service.AlertPage, err error) {
	var verr *service.ValidationError
	switch {
	case errors.As(err, &verr):
		BadRequest(c, verr.Message)
	case err != nil:
		log.Printf("alerts: %v", err)
		Internal(c, "something went wrong")
	default:
		OK(c, out)
	}
}
