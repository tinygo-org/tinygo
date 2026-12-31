package runtime

import (
	"internal/abi"
	"unsafe"
)

type stringer interface {
	String() string
}

//go:attribute writes-console-only
//go:noinline
func printstring(s string) {
	for i := 0; i < len(s); i++ {
		putchar(s[i])
	}
}

//go:attribute writes-console-only
func printuint8(n uint8) {
	if TargetBits >= 32 {
		printuint32(uint32(n))
	} else {
		prevdigits := n / 10
		if prevdigits != 0 {
			printuint8(prevdigits)
		}
		putchar(byte((n % 10) + '0'))
	}
}

//go:attribute writes-console-only
func printint8(n int8) {
	if TargetBits >= 32 {
		printint32(int32(n))
	} else {
		if n < 0 {
			putchar('-')
			n = -n
		}
		printuint8(uint8(n))
	}
}

//go:attribute writes-console-only
func printuintptr(n uintptr) {
	switch unsafe.Sizeof(n) {
	case 2:
		printuint16(uint16(n))
	case 4:
		printuint32(uint32(n))
	case 8:
		printuint64(uint64(n))
	}
}

//go:attribute writes-console-only
func printuint16(n uint16) {
	printuint32(uint32(n))
}

//go:attribute writes-console-only
func printint16(n int16) {
	printint32(int32(n))
}

//go:attribute writes-console-only
func printuint32(n uint32) {
	printuint64(uint64(n))
}

//go:attribute writes-console-only
func printint32(n int32) {
	// Print integer in signed big-endian base-10 notation, for humans to
	// read.
	if n < 0 {
		putchar('-')
		n = -n
	}
	printuint32(uint32(n))
}

//go:attribute writes-console-only
//go:nopanic index
func printuint64(n uint64) {
	digits := [20]byte{} // enough to hold (2^64)-1
	// Fill in all 10 digits.
	firstdigit := uint(19) // digit index that isn't zero (by default, the last to handle '0' correctly)
	for i := 19; i >= 0; i-- {
		digit := byte(n%10 + '0')
		digits[i] = digit
		if digit != '0' {
			firstdigit = uint(i)
		}
		n /= 10
	}
	// Print digits without the leading zeroes.
	for i := firstdigit; i < 20; i++ {
		putchar(digits[i])
	}
}

//go:attribute writes-console-only
func printint64(n int64) {
	if n < 0 {
		putchar('-')
		n = -n
	}
	printuint64(uint64(n))
}

// printfloat32 prints v in the same format as printfloat64. It uses integers, so
// that it needs no float64 routines and all digits are correct.
//
//go:attribute writes-console-only
func printfloat32(v float32) {
	switch {
	case v != v:
		printstring("NaN")
		return
	case v+v == v && v > 0:
		printstring("+Inf")
		return
	case v+v == v && v < 0:
		printstring("-Inf")
		return
	}

	const n = 7 // digits printed
	var buf [n + 7]byte
	bits := *(*uint32)(unsafe.Pointer(&v))
	buf[0] = '+'
	if bits>>31 != 0 {
		buf[0] = '-'
	}

	// The value is x * 2**k * 10**e.
	x := uint64(bits & (1<<23 - 1))
	k := int(bits >> 23 & 0xff)
	e := 0
	if k != 0 {
		x |= 1 << 23
	} else {
		k = 1 // subnormal
	}
	k -= 127 + 23

	var digits uint32
	if x != 0 {
		// Bring k to zero, and keep x large so that it stays precise.
		for ; k > 0; k-- {
			if x >= 1<<63 {
				x /= 10
				e++
			}
			x <<= 1
		}
		for ; k < 0; k++ {
			for x < 1<<60 {
				x *= 10
				e--
			}
			x >>= 1
		}

		// Reduce x to n+1 digits, and round to n digits.
		for x < 1e7 {
			x *= 10
			e--
		}
		for x >= 1e8 {
			x /= 10
			e++
		}
		digits = (uint32(x) + 5) / 10
		e += n
		if digits >= 1e7 {
			digits /= 10
			e++
		}
	}

	// format +d.dddd+edd
	for i := n + 1; i >= 2; i-- {
		buf[i] = byte(digits%10) + '0'
		digits /= 10
	}
	buf[1] = buf[2]
	buf[2] = '.'

	buf[n+2] = 'e'
	buf[n+3] = '+'
	if e < 0 {
		e = -e
		buf[n+3] = '-'
	}

	buf[n+4] = byte(e/100) + '0'
	buf[n+5] = byte(e/10)%10 + '0'
	buf[n+6] = byte(e%10) + '0'
	for _, c := range buf {
		putchar(c)
	}
}

// printfloat64() was copied from the relevant source in the original Go
// implementation. It is copyright by the Go authors, licensed under the same
// BSD 3-clause license. See https://golang.org/LICENSE for details.
//
// Source:
// https://github.com/golang/go/blob/master/src/runtime/print.go
//
//go:attribute writes-console-only
func printfloat64(v float64) {
	switch {
	case v != v:
		printstring("NaN")
		return
	case v+v == v && v > 0:
		printstring("+Inf")
		return
	case v+v == v && v < 0:
		printstring("-Inf")
		return
	}

	const n = 7 // digits printed
	var buf [n + 7]byte
	buf[0] = '+'
	e := 0 // exp
	if v == 0 {
		if 1/v < 0 {
			buf[0] = '-'
		}
	} else {
		if v < 0 {
			v = -v
			buf[0] = '-'
		}

		// normalize
		for v >= 10 {
			e++
			v /= 10
		}
		for v < 1 {
			e--
			v *= 10
		}

		// round
		h := 5.0
		for i := 0; i < n; i++ {
			h /= 10
		}
		v += h
		if v >= 10 {
			e++
			v /= 10
		}
	}

	// format +d.dddd+edd
	for i := 0; i < n; i++ {
		s := int(v)
		buf[i+2] = byte(s + '0')
		v -= float64(s)
		v *= 10
	}
	buf[1] = buf[2]
	buf[2] = '.'

	buf[n+2] = 'e'
	buf[n+3] = '+'
	if e < 0 {
		e = -e
		buf[n+3] = '-'
	}

	buf[n+4] = byte(e/100) + '0'
	buf[n+5] = byte(e/10)%10 + '0'
	buf[n+6] = byte(e%10) + '0'
	for _, c := range buf {
		putchar(c)
	}
}

//go:attribute writes-console-only
func printcomplex64(c complex64) {
	putchar('(')
	printfloat32(real(c))
	printfloat32(imag(c))
	printstring("i)")
}

//go:attribute writes-console-only
func printcomplex128(c complex128) {
	putchar('(')
	printfloat64(real(c))
	printfloat64(imag(c))
	printstring("i)")
}

//go:attribute writes-console-only
func printspace() {
	putchar(' ')
}

//go:attribute writes-console-only
func printnl() {
	putchar('\n')
}

// printitf prints a value held in an interface. It runs on the panic path, so
// it must not allocate.
//
// It has no //go:attribute writes-console-only because it calls Error and
// String methods.
//
//go:noheap
func printitf(msg any) {
	switch msg := msg.(type) {
	case bool:
		printbool(msg)
	case int:
		switch unsafe.Sizeof(msg) {
		case 8:
			printint64(int64(msg))
		case 4:
			printint32(int32(msg))
		}
	case int8:
		printint8(msg)
	case int16:
		printint16(msg)
	case int32:
		printint32(msg)
	case int64:
		printint64(msg)
	case uint:
		switch unsafe.Sizeof(msg) {
		case 8:
			printuint64(uint64(msg))
		case 4:
			printuint32(uint32(msg))
		}
	case uint8:
		printuint8(msg)
	case uint16:
		printuint16(msg)
	case uint32:
		printuint32(msg)
	case uint64:
		printuint64(msg)
	case uintptr:
		printuintptr(msg)
	case float32:
		printfloat32(msg)
	case float64:
		printfloat64(msg)
	case complex64:
		printcomplex64(msg)
	case complex128:
		printcomplex128(msg)
	case string:
		printstring(msg)
	case error:
		printstring(msg.Error())
	case stringer:
		printstring(msg.String())
	default:
		// cast to underlying type
		typecode, value := abi.DecomposeInterface(msg)
		putchar('(')
		printuintptr(uintptr(typecode))
		putchar(':')
		printptr(uintptr(value))
		putchar(')')
	}
}

//go:attribute writes-console-only
func printmap(m *hashmap) {
	printstring("map[")
	if m == nil {
		printstring("nil")
	} else {
		switch unsafe.Sizeof(m.count) {
		case 8:
			printuint64(uint64(m.count))
		case 4:
			printuint32(uint32(m.count))
		case 2:
			printuint16(uint16(m.count))
		}
	}
	putchar(']')
}

//go:attribute writes-console-only
func printptr(ptr uintptr) {
	if ptr == 0 {
		printstring("nil")
		return
	}
	putchar('0')
	putchar('x')
	for i := 0; i < int(unsafe.Sizeof(ptr))*2; i++ {
		nibble := byte(ptr >> (unsafe.Sizeof(ptr)*8 - 4))
		if nibble < 10 {
			putchar(nibble + '0')
		} else {
			putchar(nibble - 10 + 'a')
		}
		ptr <<= 4
	}
}

//go:attribute writes-console-only
func printbool(b bool) {
	if b {
		printstring("true")
	} else {
		printstring("false")
	}
}

//go:attribute writes-console-only
func printslice(ptr, len_, cap_ uintptr) {
	putchar('[')
	printuintptr(len_)
	putchar('/')
	printuintptr(cap_)
	putchar(']')
	printptr(ptr)
}
