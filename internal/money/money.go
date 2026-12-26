// Package money represents amounts as whole minor units (kobo), never floats.
//
// The number one mistake in payment code is storing money as a float: 0.1 + 0.2
// is not 0.3 on a computer, and a fraction of a kobo lost on every transaction
// adds up. So an amount here is an int64 count of the smallest unit:
//
//	1 naira = 100 kobo, so Kobo(50000) is ₦500.00.
package money

import (
	"fmt"
	"strconv"
	"strings"
)

// Kobo is an amount in the smallest currency unit. 100 kobo = ₦1.
type Kobo int64

// Naira builds a Kobo amount from a whole-naira value. Naira(500) == Kobo(50000).
func Naira(n int64) Kobo { return Kobo(n * 100) }

// String renders the amount the way a person reads it: ₦1,000.00.
func (k Kobo) String() string {
	neg := k < 0
	if neg {
		k = -k
	}
	naira := int64(k) / 100
	kobo := int64(k) % 100
	out := fmt.Sprintf("₦%s.%02d", group(naira), kobo)
	if neg {
		out = "-" + out
	}
	return out
}

// group inserts thousands separators: 1000000 -> "1,000,000".
func group(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}
