package money

import "testing"

func TestString(t *testing.T) {
	cases := []struct {
		in   Kobo
		want string
	}{
		{0, "₦0.00"},
		{5, "₦0.05"},
		{50000, "₦500.00"},
		{100000, "₦1,000.00"},
		{100000000, "₦1,000,000.00"},
		{-50000, "-₦500.00"},
	}
	for _, tc := range cases {
		if got := tc.in.String(); got != tc.want {
			t.Errorf("Kobo(%d).String() = %q, want %q", int64(tc.in), got, tc.want)
		}
	}
}

func TestNaira(t *testing.T) {
	if got := Naira(500); got != 50000 {
		t.Errorf("Naira(500) = %d, want 50000", int64(got))
	}
}
