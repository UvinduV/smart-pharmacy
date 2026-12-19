package service

import (
	"strings"
	"testing"
)

func TestValidEmail(t *testing.T) {
	good := map[string]string{
		"admin@pharmacy.test": "admin@pharmacy.test",
		"  Mixed@Case.COM  ":  "mixed@case.com",
	}
	for in, want := range good {
		got, err := validEmail(in)
		if err != nil || got != want {
			t.Errorf("validEmail(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "nope", "a@", "@b.com", "Name <a@b.com>", "a b@c.com"} {
		if _, err := validEmail(in); err == nil {
			t.Errorf("validEmail(%q) should fail", in)
		}
	}
}

func TestValidPassword(t *testing.T) {
	if validPassword("short") == nil {
		t.Error("7 or fewer characters should fail")
	}
	if validPassword("12345678") != nil {
		t.Error("8 characters should pass")
	}
	if validPassword(strings.Repeat("a", 72)) != nil {
		t.Error("72 characters should pass")
	}
	if validPassword(strings.Repeat("a", 73)) == nil {
		t.Error("73 characters should fail (bcrypt limit)")
	}
}

func TestValidName(t *testing.T) {
	if got, err := validName("  Ann  "); err != nil || got != "Ann" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := validName("   "); err == nil {
		t.Error("blank name should fail")
	}
	if _, err := validName(strings.Repeat("x", 101)); err == nil {
		t.Error("101 characters should fail")
	}
}
