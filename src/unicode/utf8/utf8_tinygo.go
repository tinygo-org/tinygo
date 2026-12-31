package utf8

// ptrSize also handles a 2-byte uintptr (AVR). The upstream formula,
// renamed to ptrSizeGo, only tells 4 from 8.
const ptrSize = 1 << (^uintptr(0)>>15&1 + ^uintptr(0)>>31&1 + ^uintptr(0)>>63&1)

func word[T string | []byte](s T) uintptr {
	if ptrSize == 2 {
		return uintptr(s[0]) | uintptr(s[1])<<8
	}
	return wordGo(s)
}
