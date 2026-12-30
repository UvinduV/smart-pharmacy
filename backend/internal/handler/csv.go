package handler

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// writeCSV sends a CSV file download. It starts with a UTF-8 marker so Excel shows non-English
// drug names correctly.
func writeCSV(c *gin.Context, filename string, header []string, rows [][]string) {
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Status(http.StatusOK)
	_, _ = c.Writer.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(c.Writer)
	_ = w.Write(header)
	_ = w.WriteAll(rows) // WriteAll flushes
}

// csvText makes free text safe to put in a CSV. A cell that starts with = + - @ (or a tab or
// carriage return) can be run as a formula when the file is opened in Excel, so it gets a ' in front.
func csvText(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// money formats cents as a plain decimal amount: 123450 -> "1234.50".
func money(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

func itoa(n int) string { return strconv.Itoa(n) }

// wantsCSV reads ?format=. It answers 400 for anything but json or csv.
func wantsCSV(c *gin.Context) (csv bool, ok bool) {
	switch c.Query("format") {
	case "", "json":
		return false, true
	case "csv":
		return true, true
	}
	BadRequest(c, "format must be json or csv")
	return false, false
}
