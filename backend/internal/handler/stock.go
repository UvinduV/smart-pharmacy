package handler

import (
	"errors"
	"log"
	"strconv"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/service"
)

type StockHandler struct {
	stock *service.StockService
}

func NewStockHandler(stock *service.StockService) *StockHandler {
	return &StockHandler{stock: stock}
}

// List: GET /stock?q=&category=&active=&page=&limit=
func (h *StockHandler) List(c *gin.Context) { h.list(c, false) }

// Low: GET /stock/low (drugs at or below their reorder level, emptiest first)
func (h *StockHandler) Low(c *gin.Context) { h.list(c, true) }

func (h *StockHandler) list(c *gin.Context, lowOnly bool) {
	in := service.ListStockInput{Query: c.Query("q"), Category: c.Query("category"), LowOnly: lowOnly}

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

	out, err := h.stock.List(c.Request.Context(), in)
	var verr *service.ValidationError
	switch {
	case errors.As(err, &verr):
		BadRequest(c, verr.Message)
	case err != nil:
		log.Printf("stock: %v", err)
		Internal(c, "something went wrong")
	default:
		OK(c, out)
	}
}
