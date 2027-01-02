package main

var other [16]byte

func mergeInLoop() int {
	buf := make([]byte, 16)
	sum := 0
	for i := 0; i < 8; i++ {
		p := buf
		if i&1 == 0 {
			p = other[:]
		}
		sum += int(p[i])
	}
	return sum
}

func mergeInNestedLoop() int {
	buf := make([]byte, 16)
	buf[3] = 7
	sum := 0
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			p := buf
			if (i+j)&1 == 0 {
				p = other[:]
			}
			sum += int(p[3])
		}
	}
	return sum
}

func keptAcrossIterations() int {
	var prev []byte
	sum := 0
	for i := 0; i < 4; i++ {
		buf := make([]byte, 16) // OUT: escapes at allocs-loops.go:35
		buf[0] = byte(i)
		if prev != nil {
			sum += int(prev[0])
		}
		prev = buf
	}
	return sum
}

func keptInInnerLoop() int {
	sum := 0
	for i := 0; i < 3; i++ {
		var prev *[16]byte
		for j := 0; j < 3; j++ {
			b := new([16]byte) // OUT: escapes at allocs-loops.go:51
			b[0] = byte(j + 1)
			if prev != nil {
				sum += int(prev[0])
			}
			prev = b
		}
	}
	return sum
}

func keptInGotoLoop() int {
	var prev *[16]byte
	sum := 0
	i := 0
again:
	b := new([16]byte) // OUT: escapes at allocs-loops.go:65
	b[0] = byte(i + 1)
	if prev != nil {
		sum += int(prev[0])
	}
	prev = b
	i++
	if i < 5 {
		goto again
	}
	return sum
}

func swappedInLoop() int {
	a, b := new([16]byte), new([16]byte)
	a[0], b[0] = 1, 2
	for i := 0; i < 6; i++ {
		c := new([16]byte) // OUT: escapes at allocs-loops.go:83
		c[0] = byte(10 + i)
		a, b = b, a
		b = c
	}
	return int(a[0]) + int(b[0])
}

func keptInArray() int {
	var keep [2]*[16]byte
	sum := 0
	for i := 0; i < 6; i++ {
		b := new([16]byte) // OUT: escapes at allocs-loops.go:100
		b[0] = byte(i + 1)
		keep[i&1] = b
		if other := keep[(i+1)&1]; other != nil {
			sum += int(other[0])
		}
	}
	return sum
}

func allocAndRead(i int) int {
	b := new([16]byte)
	b[0] = byte(i)
	return int(b[0])
}

func calleeAllocsInLoop() int {
	sum := 0
	for i := 0; i < 8; i++ {
		sum += allocAndRead(i)
	}
	return sum
}

type uint128 struct{ hi, lo uint64 }

func (u *uint128) halves() [2]*uint64 {
	return [2]*uint64{&u.hi, &u.lo}
}

type addr struct {
	addr uint128
	z    int
}

func (a addr) v6(i uint8) uint8 {
	return uint8(*(a.addr.halves()[(i/8)%2]) >> ((7 - i%8) * 8))
}

func pickedByIndex() int {
	arr := [4]*[16]byte{new([16]byte), new([16]byte), new([16]byte), new([16]byte)}
	arr[0][0], arr[1][0], arr[2][0], arr[3][0] = 1, 2, 3, 4
	sum := 0
	for i := 0; i < 8; i++ {
		sum += int(arr[i&3][0])
	}
	return sum
}

var globalPick *[16]byte

func pickRecursive(a, b *[16]byte, n int) *[16]byte {
	var x *[16]byte
	if n&1 == 0 {
		sink++
		x = a
	} else {
		sink--
		x = b
	}
	if n > 0 {
		globalPick = pickRecursive(x, nil, n-1)
	}
	return x
}

func passToPickRecursive() {
	p := new([16]byte) // OUT: escapes at allocs-loops.go:150
	p[0] = 42
	pickRecursive(nil, p, 1)
}

var sink int

func pickNested(a, b *[16]byte, rows [][]bool) *[16]byte {
	p := a
	for _, row := range rows {
		q := p
		for _, set := range row {
			if set {
				q = b
			}
		}
		p = q
	}
	return p
}

func keepPickedSecond(rows [][]bool) int {
	b := new([16]byte) // OUT: escapes at allocs-loops.go:191
	b[0] = 42
	kept := pickNested(&other, b, rows)
	read := pickNested(b, &other, rows)
	globalPick = kept
	return int(read[1])
}

func keepPickedFirst(rows [][]bool) int {
	b := new([16]byte) // OUT: escapes at allocs-loops.go:200
	b[0] = 42
	read := pickNested(b, &other, rows)
	kept := pickNested(&other, b, rows)
	globalPick = kept
	return int(read[1])
}

// appendRune is like the append builtin. The runtime package is not compiled
// in this test.
func appendRune(buf []rune, r rune) []rune {
	if len(buf) == cap(buf) {
		grown := make([]rune, len(buf), 2*cap(buf)+1) // OUT: size is not constant
		copy(grown, buf)
		buf = grown
	}
	buf = buf[:len(buf)+1]
	buf[len(buf)-1] = r
	return buf
}

func appendAll(buf []rune, s []uint16) []rune {
	for _, c := range s {
		buf = appendRune(buf, rune(c))
	}
	return buf
}

func appendInCallee(s []uint16) int {
	buf := make([]rune, 0, 64)
	return len(appendAll(buf, s))
}

func appendedInCalleeStored(s []uint16) {
	buf := make([]rune, 0, 16) // OUT: escapes at allocs-loops.go:231
	globalRunes = appendAll(buf, s)
}

func appendedInCalleeKeptInLoop(s []uint16) int {
	var out [8][]rune
	for i := range out {
		buf := make([]rune, 0, 16) // OUT: escapes at allocs-loops.go:238
		out[i] = appendAll(buf, s)
	}
	return len(out[len(s)&7])
}

func appendedInCalleeMergedInLoop(s []uint16) int {
	var cur []rune
	for range 6 {
		next := make([]rune, 0, 16) // OUT: escapes at allocs-loops.go:246
		next = appendAll(next, s)
		if len(cur) > len(next) {
			next = cur
		}
		cur = next
	}
	return len(cur)
}

var globalRunes []rune

var mergeConds [32]bool

func stepSlice(b []byte) []byte { return b[1:] }

// The analysis reaches each merge on two paths, so it takes exponential time
// unless the results for the merges are reused.
func manyMergesBeforeLoop() int {
	buf := make([]byte, 64)
	b := buf
	if mergeConds[0] {
		b = stepSlice(b)
	}
	if mergeConds[1] {
		b = stepSlice(b)
	}
	if mergeConds[2] {
		b = stepSlice(b)
	}
	if mergeConds[3] {
		b = stepSlice(b)
	}
	if mergeConds[4] {
		b = stepSlice(b)
	}
	if mergeConds[5] {
		b = stepSlice(b)
	}
	if mergeConds[6] {
		b = stepSlice(b)
	}
	if mergeConds[7] {
		b = stepSlice(b)
	}
	if mergeConds[8] {
		b = stepSlice(b)
	}
	if mergeConds[9] {
		b = stepSlice(b)
	}
	if mergeConds[10] {
		b = stepSlice(b)
	}
	if mergeConds[11] {
		b = stepSlice(b)
	}
	if mergeConds[12] {
		b = stepSlice(b)
	}
	if mergeConds[13] {
		b = stepSlice(b)
	}
	if mergeConds[14] {
		b = stepSlice(b)
	}
	if mergeConds[15] {
		b = stepSlice(b)
	}
	if mergeConds[16] {
		b = stepSlice(b)
	}
	if mergeConds[17] {
		b = stepSlice(b)
	}
	if mergeConds[18] {
		b = stepSlice(b)
	}
	if mergeConds[19] {
		b = stepSlice(b)
	}
	if mergeConds[20] {
		b = stepSlice(b)
	}
	if mergeConds[21] {
		b = stepSlice(b)
	}
	if mergeConds[22] {
		b = stepSlice(b)
	}
	if mergeConds[23] {
		b = stepSlice(b)
	}
	if mergeConds[24] {
		b = stepSlice(b)
	}
	if mergeConds[25] {
		b = stepSlice(b)
	}
	if mergeConds[26] {
		b = stepSlice(b)
	}
	if mergeConds[27] {
		b = stepSlice(b)
	}
	if mergeConds[28] {
		b = stepSlice(b)
	}
	if mergeConds[29] {
		b = stepSlice(b)
	}
	if mergeConds[30] {
		b = stepSlice(b)
	}
	if mergeConds[31] {
		b = stepSlice(b)
	}
	sum := 0
	for len(b) > 0 {
		sum += int(b[0])
		b = b[1:]
	}
	return sum
}

// backward is like slices.Backward. Other packages are not compiled in this
// test.
func backward(s []uint16) func(func(int, uint16) bool) {
	return func(yield func(int, uint16) bool) { // OUT: escapes at allocs-loops.go:374
		for i := len(s) - 1; i >= 0; i-- {
			if !yield(i, s[i]) {
				return
			}
		}
	}
}

// The iterator has two callers, so LLVM does not inline it unless the compiler
// marks the calls.
func lastIndexBackward(s []uint16, c uint16) int {
	for i, v := range backward(s) {
		if v == c {
			return i
		}
	}
	return -1
}

func sumBackward(s []uint16) int {
	n := 0
	for _, v := range backward(s) {
		n = n*31 + int(v)
	}
	return n
}

func main() {}
