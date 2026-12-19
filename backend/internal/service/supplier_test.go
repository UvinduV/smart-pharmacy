package service

import (
	"strings"
	"testing"
)

func TestValidOptionalPhone(t *testing.T) {
	for _, in := range []string{"", "  ", "0112345678", "+94 77 123 4567", "(011) 234-5678"} {
		if _, err := validOptionalPhone(in); err != nil {
			t.Errorf("%q should pass: %v", in, err)
		}
	}
	for _, in := range []string{"abc", "123", "12345678901234567890123", "011-234-567x"} {
		if _, err := validOptionalPhone(in); err == nil {
			t.Errorf("%q should fail", in)
		}
	}
}

func TestValidOptionalEmail(t *testing.T) {
	if got, err := validOptionalEmail(""); err != nil || got != "" {
		t.Errorf("blank should pass, got %q, %v", got, err)
	}
	if got, err := validOptionalEmail(" Sales@Test.com "); err != nil || got != "sales@test.com" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := validOptionalEmail("nope"); err == nil {
		t.Error("bad email should fail")
	}
}

func TestValidOptionalAddress(t *testing.T) {
	if _, err := validOptionalAddress(strings.Repeat("a", 300)); err != nil {
		t.Error("300 characters should pass")
	}
	if _, err := validOptionalAddress(strings.Repeat("a", 301)); err == nil {
		t.Error("301 characters should fail")
	}
}

func TestNormalizePaging(t *testing.T) {
	cases := []struct{ page, limit, wantPage, wantLimit int }{
		{0, 0, 1, 20}, {-3, -1, 1, 20}, {2, 50, 2, 50}, {1, 9999, 1, 100},
	}
	for _, c := range cases {
		p, l := normalizePaging(c.page, c.limit)
		if p != c.wantPage || l != c.wantLimit {
			t.Errorf("normalizePaging(%d,%d) = %d,%d; want %d,%d", c.page, c.limit, p, l, c.wantPage, c.wantLimit)
		}
	}
}
