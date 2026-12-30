package handler

import (
	"errors"
	"log"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/service"
)

type ReportHandler struct {
	reports *service.ReportService
}

func NewReportHandler(reports *service.ReportService) *ReportHandler {
	return &ReportHandler{reports: reports}
}

// DailySales: GET /reports/sales/daily?from=2026-12-01&to=2026-12-31&tz=Asia/Colombo&format=csv
func (h *ReportHandler) DailySales(c *gin.Context) {
	asCSV, ok := wantsCSV(c)
	if !ok {
		return
	}
	rep, err := h.reports.DailySales(c.Request.Context(), c.Query("from"), c.Query("to"), c.Query("tz"))
	if err != nil {
		h.fail(c, err)
		return
	}
	if !asCSV {
		OK(c, rep)
		return
	}
	rows := make([][]string, 0, len(rep.Days)+1)
	for _, d := range rep.Days {
		rows = append(rows, []string{d.Date, itoa(d.Sales), itoa(d.Units), money(d.Revenue)})
	}
	rows = append(rows, []string{"TOTAL", itoa(rep.Totals.Sales), itoa(rep.Totals.Units), money(rep.Totals.Revenue)})
	writeCSV(c, "sales-daily_"+rep.From+"_to_"+rep.To+".csv", []string{"date", "sales", "units", "revenue"}, rows)
}

// LowStock: GET /reports/low-stock?format=csv
func (h *ReportHandler) LowStock(c *gin.Context) {
	asCSV, ok := wantsCSV(c)
	if !ok {
		return
	}
	rep, err := h.reports.LowStock(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	if !asCSV {
		OK(c, rep)
		return
	}
	rows := make([][]string, len(rep.Items))
	for i, it := range rep.Items {
		rows[i] = []string{csvText(it.Name), csvText(it.GenericName), csvText(it.Category), csvText(it.Unit),
			itoa(it.Available), itoa(it.ReorderLevel), itoa(it.Shortfall), itoa(it.Expired)}
	}
	writeCSV(c, "low-stock_"+rep.GeneratedAt.Format("2006-01-02")+".csv",
		[]string{"drug", "generic_name", "category", "unit", "available", "reorder_level", "shortfall", "expired_units"}, rows)
}

// Expired: GET /reports/expired?format=csv
func (h *ReportHandler) Expired(c *gin.Context) {
	asCSV, ok := wantsCSV(c)
	if !ok {
		return
	}
	rep, err := h.reports.Expired(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	if !asCSV {
		OK(c, rep)
		return
	}
	rows := make([][]string, 0, len(rep.Items)+1)
	for _, a := range rep.Items {
		rows = append(rows, []string{csvText(a.DrugName), csvText(a.BatchNo), itoa(a.Quantity),
			a.ExpiryDate.Format("2006-01-02"), itoa(-a.DaysLeft), money(a.CostPrice), money(a.Value)})
	}
	rows = append(rows, []string{"TOTAL", "", itoa(rep.TotalUnits), "", "", "", money(rep.TotalValue)})
	writeCSV(c, "expired-stock_"+rep.GeneratedAt.Format("2006-01-02")+".csv",
		[]string{"drug", "batch_no", "quantity", "expired_on", "days_expired", "cost_price", "value"}, rows)
}

func (h *ReportHandler) fail(c *gin.Context, err error) {
	var verr *service.ValidationError
	if errors.As(err, &verr) {
		BadRequest(c, verr.Message)
		return
	}
	log.Printf("reports: %v", err)
	Internal(c, "something went wrong")
}
