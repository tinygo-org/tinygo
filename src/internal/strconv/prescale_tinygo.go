package strconv

// prescale stores the mantissa of 10**p as hi<<64 - lo, rounded up.
func prescale(pre *scaler, e, p, lp int) {
	hi, lo, exact := pow10Mant(p)
	if !exact {
		hi, lo = hi+1, ^lo
	} else if lo != 0 {
		hi, lo = hi+1, -lo
	}
	pre.pmHi = hi
	pre.pmLo = lo
	pre.s = -(e + lp + 3)
}
