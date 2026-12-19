package service

import (
	"errors"
	"strings"
	"testing"
)

func TestValidText(t *testing.T) {
	if got, err := validText("name", "  Panadol  ", 10); err != nil || got != "Panadol" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, in := range []string{"", "   ", strings.Repeat("x", 11)} {
		_, err := validText("name", in, 10)
		var verr *ValidationError
		if !errors.As(err, &verr) {
			t.Errorf("validText(%q) should give a ValidationError, got %v", in, err)
		}
	}
	if _, err := validText("unit", "", 30); err == nil || !strings.Contains(err.Error(), "unit") || !strings.Contains(err.Error(), "30") {
		t.Errorf("message should name the field and the limit, got %v", err)
	}
}

func TestValidGenericIsLowercase(t *testing.T) {
	got, err := validGeneric("  Paracetamol ")
	if err != nil || got != "paracetamol" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := validGeneric(" "); err == nil {
		t.Error("blank generic name should fail")
	}
}

func TestValidReorder(t *testing.T) {
	for _, n := range []int{0, 1, 1_000_000} {
		if validReorder(n) != nil {
			t.Errorf("%d should pass", n)
		}
	}
	for _, n := range []int{-1, 1_000_001} {
		if validReorder(n) == nil {
			t.Errorf("%d should fail", n)
		}
	}
}
