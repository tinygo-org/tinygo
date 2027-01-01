package strconv_test

import (
	"internal/strconv"
	"testing"
)

func TestPow10TinyGo(t *testing.T) {
	for p := -348; p <= 347; p++ {
		if got, want := strconv.Pow10Pair(p); got != want {
			t.Errorf("mantissa of 1e%d = %#x, want %#x", p, got, want)
		}
	}
}
