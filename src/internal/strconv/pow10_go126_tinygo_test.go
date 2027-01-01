package strconv

// Pow10Pair returns the TinyGo and upstream mantissas of 10**p.
func Pow10Pair(p int) (got, want [2]uint64) {
	a, _, _ := pow10(p)
	b, _, _ := pow10Go(p)
	return [2]uint64{a.Hi, a.Lo}, [2]uint64{b.Hi, b.Lo}
}
