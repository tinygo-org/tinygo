package strconv

func pow10(e int) (mant uint128, exp int, ok bool) {
	if e < pow10Min || e > pow10Max {
		return
	}
	hi, lo, _ := pow10Mant(e)
	return uint128{hi, lo}, 1 + mulLog2_10(e), true
}
