package mathbits

import (
	"math/bits"
	"runtime/volatile"
)

var inputs = [...]uint64{0, 1, 2, 0xffffffff, 0x100000000, 0x123456789abcdef0, 0x7fffffffffffffff, 0x8000000000000000, 0xfffffffffffffffe, 0xffffffffffffffff}

// load hides the inputs from the optimizer so the code generator is tested.
func load(i int) uint64 {
	return volatile.LoadUint64(&inputs[i])
}

//go:noinline
func Test() {
	for i := range inputs {
		for j := range inputs {
			x, y := load(i), load(j)
			hi, lo := bits.Mul64(x, y)
			println("mul64", x, y, hi, lo)
			for c := uint64(0); c < 2; c++ {
				s, co := bits.Add64(x, y, c)
				d, bo := bits.Sub64(x, y, c)
				println("addsub64", x, y, c, s, co, d, bo)
				checkUint(uint(x), uint(y), uint(c))
			}
		}
	}
}

// checkUint compares the uint forms against a reference built from uint64.
func checkUint(x, y, c uint) {
	hi, lo := bits.Mul(x, y)
	s, co := bits.Add(x, y, c)
	d, bo := bits.Sub(x, y, c)
	var whi, wlo, ws, wco, wd, wbo uint
	if bits.UintSize == 32 {
		p := uint64(x) * uint64(y)
		whi, wlo = uint(p>>32), uint(p)
		sum := uint64(x) + uint64(y) + uint64(c)
		ws, wco = uint(sum), uint(sum>>32)
		diff := uint64(x) - uint64(y) - uint64(c)
		wd, wbo = uint(diff), uint(diff>>63)
	} else {
		h, l := bits.Mul64(uint64(x), uint64(y))
		whi, wlo = uint(h), uint(l)
		s64, c64 := bits.Add64(uint64(x), uint64(y), uint64(c))
		ws, wco = uint(s64), uint(c64)
		d64, b64 := bits.Sub64(uint64(x), uint64(y), uint64(c))
		wd, wbo = uint(d64), uint(b64)
	}
	if hi != whi || lo != wlo || s != ws || co != wco || d != wd || bo != wbo {
		println("uint mismatch", x, y, c)
	}
}
