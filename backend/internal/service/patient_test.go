package service

import "testing"

func TestNormalizePhone(t *testing.T) {
	cases := map[string]string{
		"0771234567":      "0771234567",
		" 077 123-4567 ":  "0771234567",
		"(011) 234.5678":  "0112345678",
		"+94 77 123 4567": "+94771234567",
		"":                "",
	}
	for in, want := range cases {
		if got := normalizePhone(in); got != want {
			t.Errorf("normalizePhone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidPatientPhone(t *testing.T) {
	for in, want := range map[string]string{"077 123 4567": "0771234567", "+94771234567": "+94771234567", "1234567": "1234567"} {
		if got, err := validPatientPhone(in); err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "123456", "1234567890123456", "07712a4567", "++94771234567", "94+771234567", "abc"} {
		if _, err := validPatientPhone(in); err == nil {
			t.Errorf("%q should fail", in)
		}
	}
	// the same number written two ways must give the same stored value (so the unique index catches it)
	a, _ := validPatientPhone("077 123 4567")
	b, _ := validPatientPhone("(077)123-4567")
	if a != b {
		t.Errorf("same number stored two ways: %q vs %q", a, b)
	}
}

func TestValidAge(t *testing.T) {
	ok, bad := []int{0, 1, 65, 130}, []int{-1, 131, 1000}
	for _, a := range ok {
		if validAge(&a) != nil {
			t.Errorf("%d should pass", a)
		}
	}
	for _, a := range bad {
		if validAge(&a) == nil {
			t.Errorf("%d should fail", a)
		}
	}
	if validAge(nil) != nil {
		t.Error("no age is allowed")
	}
}
