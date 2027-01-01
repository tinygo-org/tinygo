package strconv

// Pow10Pair returns the TinyGo and upstream mantissas of 10**p.
func Pow10Pair(p int) (got, want [2]uint64) {
	var a, b scaler
	prescale(&a, 0, p, log2Pow10(p))
	prescaleGo(&b, 0, p, log2Pow10(p))
	return [2]uint64{a.pmHi, a.pmLo}, [2]uint64{b.pmHi, b.pmLo}
}
