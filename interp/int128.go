package interp

import (
	"math/big"
	"math/bits"
	"strings"

	"tinygo.org/x/go-llvm"
)

// uint128 is the value of an i128 literal.
type uint128 struct {
	lo, hi uint64
}

// isUnsupportedInt reports whether t is an integer type wider than 64 bits
// that interp cannot represent. Only i128 is supported above 64 bits.
func isUnsupportedInt(t llvm.Type) bool {
	return t.TypeKind() == llvm.IntegerTypeKind && t.IntTypeWidth() > 64 && t.IntTypeWidth() != 128
}

// constUint128 reads an i128 constant. The C API only returns 64-bit values,
// so this parses the printed constant, which looks like "i128 -5".
func constUint128(c llvm.Value) uint128 {
	s := c.String()
	n, ok := new(big.Int).SetString(s[strings.LastIndexByte(s, ' ')+1:], 10)
	if !ok {
		panic("interp: cannot parse i128 constant: " + s)
	}
	if n.Sign() < 0 {
		n.Add(n, new(big.Int).Lsh(big.NewInt(1), 128))
	}
	var mask big.Int
	mask.SetUint64(^uint64(0))
	lo := new(big.Int).And(n, &mask).Uint64()
	hi := new(big.Int).Rsh(n, 64).Uint64()
	return uint128{lo, hi}
}

func (n uint128) big() *big.Int {
	b := new(big.Int).SetUint64(n.hi)
	b.Lsh(b, 64)
	return b.Or(b, new(big.Int).SetUint64(n.lo))
}

func (n uint128) String() string {
	return n.big().String()
}

func (n uint128) toLLVMValue(t llvm.Type) llvm.Value {
	return llvm.ConstIntFromString(t, n.String(), 10)
}

// putBytes writes n to buf, which must have 16 elements, in the target byte
// order.
func (n uint128) putBytes(r *runner, buf []uint64) {
	var b [16]byte
	if r.byteOrder.Uint16([]byte{1, 0}) == 1 {
		r.byteOrder.PutUint64(b[:8], n.lo)
		r.byteOrder.PutUint64(b[8:], n.hi)
	} else {
		r.byteOrder.PutUint64(b[:8], n.hi)
		r.byteOrder.PutUint64(b[8:], n.lo)
	}
	for i, c := range b {
		buf[i] = uint64(c)
	}
}

// uint128FromBytes reads a 16-byte integer in the target byte order.
func uint128FromBytes(r *runner, b []byte) uint128 {
	if r.byteOrder.Uint16([]byte{1, 0}) == 1 {
		return uint128{r.byteOrder.Uint64(b[:8]), r.byteOrder.Uint64(b[8:])}
	}
	return uint128{r.byteOrder.Uint64(b[8:]), r.byteOrder.Uint64(b[:8])}
}

// uint128Operand returns the value of an i128 operand.
func uint128Operand(r *runner, v value) (uint128, error) {
	switch v := v.(type) {
	case literalValue:
		if n, ok := v.value.(uint128); ok {
			return n, nil
		}
	case rawValue:
		if len(v.buf) == 16 {
			b, err := v.bytes()
			if err != nil {
				return uint128{}, err
			}
			return uint128FromBytes(r, b), nil
		}
	}
	n, err := v.Uint(r)
	return uint128{lo: n}, err
}

func (n uint128) add(m uint128) uint128 {
	lo, c := bits.Add64(n.lo, m.lo, 0)
	return uint128{lo, n.hi + m.hi + c}
}

func (n uint128) sub(m uint128) uint128 {
	lo, b := bits.Sub64(n.lo, m.lo, 0)
	return uint128{lo, n.hi - m.hi - b}
}

func (n uint128) mul(m uint128) uint128 {
	hi, lo := bits.Mul64(n.lo, m.lo)
	return uint128{lo, hi + n.lo*m.hi + n.hi*m.lo}
}

func (n uint128) shl(s uint) uint128 {
	switch {
	case s == 0:
		return n
	case s >= 64:
		return uint128{0, n.lo << (s - 64)}
	default:
		return uint128{n.lo << s, n.hi<<s | n.lo>>(64-s)}
	}
}

func (n uint128) lshr(s uint) uint128 {
	switch {
	case s == 0:
		return n
	case s >= 64:
		return uint128{n.hi >> (s - 64), 0}
	default:
		return uint128{n.lo>>s | n.hi<<(64-s), n.hi >> s}
	}
}

func (n uint128) ashr(s uint) uint128 {
	sign := uint64(int64(n.hi) >> 63)
	switch {
	case s == 0:
		return n
	case s >= 64:
		return uint128{uint64(int64(n.hi) >> (s - 64)), sign}
	default:
		return uint128{n.lo>>s | n.hi<<(64-s), uint64(int64(n.hi) >> s)}
	}
}

func (n uint128) ult(m uint128) bool {
	return n.hi < m.hi || (n.hi == m.hi && n.lo < m.lo)
}

func (n uint128) slt(m uint128) bool {
	if n.hi != m.hi {
		return int64(n.hi) < int64(m.hi)
	}
	return n.lo < m.lo
}

// interpretBinOp128 evaluates an i128 binary operation. It returns false for
// operations that must run at run time.
func interpretBinOp128(r *runner, opcode llvm.Opcode, lhs, rhs value) (uint128, bool, error) {
	a, err := uint128Operand(r, lhs)
	if err != nil {
		return uint128{}, false, err
	}
	b, err := uint128Operand(r, rhs)
	if err != nil {
		return uint128{}, false, err
	}
	switch opcode {
	case llvm.Add:
		return a.add(b), true, nil
	case llvm.Sub:
		return a.sub(b), true, nil
	case llvm.Mul:
		return a.mul(b), true, nil
	case llvm.And:
		return uint128{a.lo & b.lo, a.hi & b.hi}, true, nil
	case llvm.Or:
		return uint128{a.lo | b.lo, a.hi | b.hi}, true, nil
	case llvm.Xor:
		return uint128{a.lo ^ b.lo, a.hi ^ b.hi}, true, nil
	case llvm.Shl, llvm.LShr, llvm.AShr:
		if b.hi != 0 || b.lo >= 128 {
			// The result is poison, leave it for run time.
			return uint128{}, false, nil
		}
		s := uint(b.lo)
		switch opcode {
		case llvm.Shl:
			return a.shl(s), true, nil
		case llvm.LShr:
			return a.lshr(s), true, nil
		default:
			return a.ashr(s), true, nil
		}
	default:
		return uint128{}, false, nil
	}
}

// interpretICmp128 evaluates an ordered comparison of two i128 values.
func interpretICmp128(r *runner, lhs, rhs value, predicate llvm.IntPredicate) (bool, error) {
	a, err := uint128Operand(r, lhs)
	if err != nil {
		return false, err
	}
	b, err := uint128Operand(r, rhs)
	if err != nil {
		return false, err
	}
	switch predicate {
	case llvm.IntUGT:
		return b.ult(a), nil
	case llvm.IntUGE:
		return !a.ult(b), nil
	case llvm.IntULT:
		return a.ult(b), nil
	case llvm.IntULE:
		return !b.ult(a), nil
	case llvm.IntSGT:
		return b.slt(a), nil
	case llvm.IntSGE:
		return !a.slt(b), nil
	case llvm.IntSLT:
		return a.slt(b), nil
	case llvm.IntSLE:
		return !b.slt(a), nil
	default:
		panic("interp: unsupported icmp")
	}
}

// interpretOverflow evaluates llvm.uadd.with.overflow or
// llvm.usub.with.overflow, which return a {iN, i1} struct.
func interpretOverflow(r *runner, resultType llvm.Type, sub bool, lhs, rhs value) (value, bool, error) {
	width := resultType.StructElementTypes()[0].IntTypeWidth()
	a, err := uint128Operand(r, lhs)
	if err != nil {
		return nil, false, err
	}
	b, err := uint128Operand(r, rhs)
	if err != nil {
		return nil, false, err
	}
	var sum uint128
	var overflow bool
	switch width {
	case 8, 16, 32, 64:
		mask := ^uint64(0) >> (64 - width)
		var v uint64
		if sub {
			v = (a.lo - b.lo) & mask
			overflow = b.lo > a.lo
		} else {
			v = (a.lo + b.lo) & mask
			overflow = v < a.lo
		}
		sum = uint128{lo: v}
	case 128:
		if sub {
			sum = a.sub(b)
			overflow = a.ult(b)
		} else {
			sum = a.add(b)
			overflow = sum.ult(a)
		}
	default:
		return nil, false, nil
	}
	raw := newRawValue(uint32(r.targetData.TypeAllocSize(resultType)))
	copy(raw.buf, makeLiteralInt(sum.lo, width).asRawValue(r).buf)
	if width == 128 {
		sum.putBytes(r, raw.buf[:16])
	}
	if overflow {
		raw.buf[r.targetData.ElementOffset(resultType, 1)] = 1
	}
	return raw, true, nil
}
