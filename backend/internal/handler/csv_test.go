package handler

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMoney(t *testing.T) {
	cases := map[int64]string{0: "0.00", 5: "0.05", 50: "0.50", 100: "1.00", 123450: "1234.50", 99999999: "999999.99", -250: "-2.50"}
	for cents, want := range cases {
		if got := money(cents); got != want {
			t.Errorf("money(%d) = %q, want %q", cents, got, want)
		}
	}
}

func TestCSVTextBlocksFormulas(t *testing.T) {
	cases := map[string]string{
		"Paracetamol":       "Paracetamol",
		"":                  "",
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")",
		"+94771234567":      "'+94771234567",
		"-5":                "'-5",
		"@SUM(A1)":          "'@SUM(A1)",
		"\tcmd":             "'\tcmd",
		"500mg = good":      "500mg = good", // only the first character matters
	}
	for in, want := range cases {
		if got := csvText(in); got != want {
			t.Errorf("csvText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWriteCSV(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/x", nil)

	writeCSV(c, "report.csv", []string{"drug", "note"}, [][]string{
		{"Amoxicillin 500mg", `says "hi", and, a comma`},
		{"Paracetamol", "line one\nline two"},
	})

	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Errorf("content type %q", ct)
	}
	if cd := w.Header().Get("Content-Disposition"); cd != `attachment; filename="report.csv"` {
		t.Errorf("content disposition %q", cd)
	}
	body := w.Body.String()
	if !strings.HasPrefix(body, "\xEF\xBB\xBF") {
		t.Error("the file must start with the UTF-8 marker so Excel reads it correctly")
	}
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\xEF\xBB\xBF"))).ReadAll()
	if err != nil {
		t.Fatalf("not valid CSV: %v", err)
	}
	if len(records) != 3 || records[0][0] != "drug" || records[1][1] != `says "hi", and, a comma` || records[2][1] != "line one\nline two" {
		t.Errorf("records did not survive a round trip: %q", records)
	}
}

func TestWantsCSV(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := map[string]struct{ csv, ok bool }{
		"": {false, true}, "json": {false, true}, "csv": {true, true}, "xml": {false, false}, "CSV": {false, false},
	}
	for format, want := range cases {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/x?format="+format, nil)
		gotCSV, gotOK := wantsCSV(c)
		if gotCSV != want.csv || gotOK != want.ok {
			t.Errorf("format=%q: got csv=%v ok=%v, want csv=%v ok=%v", format, gotCSV, gotOK, want.csv, want.ok)
		}
		if !want.ok && w.Code != http.StatusBadRequest {
			t.Errorf("format=%q: want a 400 answer, got %d", format, w.Code)
		}
	}
}
