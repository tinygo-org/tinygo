package builder

// Goroutine stacks on wasm with asyncify have no guard below them. The checks
// go in after linking, because only then are the frame sizes known.

import (
	"bytes"
	"errors"
	"os"
)

var errWasmDecode = errors.New("wasm: cannot decode")

var errWasmStackCheckNames = errors.New("wasm: no __stack_pointer, tinygo_stack_limit or tinygo_stack_overflow in the name section")

// wasmStackCheck adds the stack checks to the wasm module at path.
func wasmStackCheck(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, err := wasmStackCheckBytes(data)
	if err != nil || out == nil {
		return err
	}
	return os.WriteFile(path, out, 0o666)
}

type wasmReader struct {
	b   []byte
	p   int
	err error
}

func (r *wasmReader) byte() byte {
	if r.p >= len(r.b) {
		r.err = errWasmDecode
		return 0
	}
	c := r.b[r.p]
	r.p++
	return c
}

// leb reads an unsigned LEB128 number of up to 64 bits.
func (r *wasmReader) leb() uint64 {
	var v uint64
	for shift := 0; shift < 70; shift += 7 {
		c := r.byte()
		v |= uint64(c&0x7f) << shift
		if c&0x80 == 0 {
			return v
		}
	}
	r.err = errWasmDecode
	return 0
}

// sleb reads a signed LEB128 number of up to 64 bits.
func (r *wasmReader) sleb() int64 {
	var v int64
	for shift := 0; shift < 70; {
		c := r.byte()
		v |= int64(c&0x7f) << shift
		shift += 7
		if c&0x80 == 0 {
			if shift < 64 && c&0x40 != 0 {
				v |= -1 << shift
			}
			return v
		}
	}
	r.err = errWasmDecode
	return 0
}

func (r *wasmReader) bytes(n int) []byte {
	if n < 0 || r.p+n > len(r.b) {
		r.err = errWasmDecode
		return nil
	}
	b := r.b[r.p : r.p+n]
	r.p += n
	return b
}

func appendLEB(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

func appendSLEB(b []byte, v int64) []byte {
	for {
		c := byte(v & 0x7f)
		v >>= 7
		if (v == 0 && c&0x40 == 0) || (v == -1 && c&0x40 != 0) {
			return append(b, c)
		}
		b = append(b, c|0x80)
	}
}

// wasmFrameAlloc is a global.get SP, i32.const size, i32.sub sequence. after is
// the offset past the local.set L, or local.tee L and global.set SP, that follows.
type wasmFrameAlloc struct {
	at    int // offset in the body of the global.get
	sub   int // offset of the i32.sub
	after int
	local uint64
	size  int64
}

// checkOffset returns where the check for the frame goes: after the frame
// address is in a local, or else before the frame is computed.
func (a wasmFrameAlloc) checkOffset() int {
	if a.after != 0 {
		return a.after
	}
	return a.at
}

// wasmFrameAllocs returns the stack frames that a function body allocates. It
// returns false for a body with instructions it does not know.
// https://webassembly.github.io/spec/core/binary/instructions.html
func wasmFrameAllocs(body []byte, sp uint64) ([]wasmFrameAlloc, bool) {
	r := &wasmReader{b: body}
	for n := r.leb(); n > 0 && r.err == nil; n-- {
		r.leb()
		r.byte()
	}
	type inst struct {
		op  byte
		at  int
		imm int64
	}
	var prev [2]inst // the two instructions before this one, oldest first
	var allocs []wasmFrameAlloc
	for r.p < len(body) && r.err == nil {
		at := r.p
		op := r.byte()
		var imm int64
		switch {
		case op == 0x00 || op == 0x01 || op == 0x05 || op == 0x0b || op == 0x0f || op == 0x1a || op == 0x1b || op == 0xd1:
		case op >= 0x45 && op <= 0xc4:
		case op == 0x02 || op == 0x03 || op == 0x04:
			if c := r.byte(); c != 0x40 && (c < 0x6f || c > 0x7f) {
				r.p--
				r.sleb()
			}
		case op == 0x0c || op == 0x0d || op == 0x25 || op == 0x26 || op == 0xd2:
			r.leb()
		case op == 0x0e:
			for n := r.leb(); n > 0 && r.err == nil; n-- {
				r.leb()
			}
			r.leb()
		case op == 0x10 || op == 0x12:
			r.leb()
		case op == 0x11 || op == 0x13:
			r.leb()
			r.leb()
		case op == 0x1c:
			for n := r.leb(); n > 0 && r.err == nil; n-- {
				r.byte()
			}
		case op >= 0x20 && op <= 0x24:
			imm = int64(r.leb())
		case op >= 0x28 && op <= 0x3e:
			if align := r.leb(); align&0x40 != 0 {
				r.leb()
			}
			r.leb()
		case op == 0x3f || op == 0x40:
			r.leb()
		case op == 0x41 || op == 0x42:
			imm = r.sleb()
		case op == 0x43:
			r.bytes(4)
		case op == 0x44:
			r.bytes(8)
		case op == 0xd0:
			r.sleb()
		case op == 0xfc:
			switch sub := r.leb(); {
			case sub <= 7:
			case sub == 9 || sub == 11 || sub == 13 || sub == 15 || sub == 16 || sub == 17:
				r.leb()
			case sub == 8 || sub == 10 || sub == 12 || sub == 14:
				r.leb()
				r.leb()
			default:
				return nil, false
			}
		default:
			// SIMD, atomics and exceptions are not decoded.
			return nil, false
		}
		if n := len(allocs); n != 0 && allocs[n-1].after == 0 {
			last := &allocs[n-1]
			if op == 0x21 && prev[1].op == 0x6b && prev[1].at == last.sub {
				last.after, last.local = r.p, uint64(imm)
			} else if op == 0x24 && uint64(imm) == sp && prev[1].op == 0x22 && prev[0].op == 0x6b && prev[0].at == last.sub {
				last.after, last.local = r.p, uint64(prev[1].imm)
			}
		}
		if op == 0x6b && prev[0].op == 0x23 && uint64(prev[0].imm) == sp && prev[1].op == 0x41 && prev[1].imm > 0 {
			allocs = append(allocs, wasmFrameAlloc{at: prev[0].at, sub: at, size: prev[1].imm})
		}
		prev[0], prev[1] = prev[1], inst{op: op, at: at, imm: imm}
	}
	return allocs, r.err == nil
}

// wasmStackCheckIndices reads the indices of __stack_pointer,
// tinygo_stack_limit and tinygo_stack_overflow from the name section.
// https://webassembly.github.io/spec/core/appendix/custom.html#name-section
func wasmStackCheckIndices(content []byte) (sp, limit, overflow uint64, err error) {
	sp, limit, overflow = ^uint64(0), ^uint64(0), ^uint64(0)
	r := &wasmReader{b: content}
	for r.p < len(content) && r.err == nil {
		id := r.byte()
		sub := &wasmReader{b: r.bytes(int(r.leb()))}
		if id != 1 && id != 7 { // function and global names
			continue
		}
		for n := sub.leb(); n > 0 && sub.err == nil; n-- {
			idx := sub.leb()
			switch name := string(sub.bytes(int(sub.leb()))); {
			case id == 1 && name == "tinygo_stack_overflow":
				overflow = idx
			case id == 7 && name == "tinygo_stack_limit":
				limit = idx
			case id == 7 && name == "__stack_pointer":
				sp = idx
			}
		}
		if sub.err != nil {
			return sp, limit, overflow, sub.err
		}
	}
	return sp, limit, overflow, r.err
}

// wasmStackCheckBytes returns the module with the stack checks added, or nil
// when there is nothing to change.
func wasmStackCheckBytes(data []byte) ([]byte, error) {
	if len(data) < 8 || !bytes.Equal(data[:4], []byte("\x00asm")) {
		return nil, errWasmDecode
	}
	var code []byte
	codeStart, codeEnd := -1, -1
	sp, limit, overflow := ^uint64(0), ^uint64(0), ^uint64(0)
	r := &wasmReader{b: data, p: 8}
	for r.p < len(data) && r.err == nil {
		start := r.p
		id := r.byte()
		content := r.bytes(int(r.leb()))
		switch id {
		case 0: // custom
			c := &wasmReader{b: content}
			if string(c.bytes(int(c.leb()))) == "name" {
				var err error
				sp, limit, overflow, err = wasmStackCheckIndices(content[c.p:])
				if err != nil {
					return nil, err
				}
			}
		case 10: // code
			code, codeStart, codeEnd = content, start, r.p
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	if code == nil {
		return nil, nil
	}
	if sp == ^uint64(0) || limit == ^uint64(0) || overflow == ^uint64(0) {
		return nil, errWasmStackCheckNames
	}

	r = &wasmReader{b: code}
	count := r.leb()
	newCode := appendLEB(nil, count)
	changed := false
	for i := uint64(0); i < count && r.err == nil; i++ {
		body := r.bytes(int(r.leb()))
		if allocs, ok := wasmFrameAllocs(body, sp); ok && len(allocs) != 0 {
			var nb []byte
			last := 0
			for _, a := range allocs {
				nb = append(nb, body[last:a.checkOffset()]...)
				nb = appendWasmStackCheck(nb, a, sp, limit, overflow)
				last = a.checkOffset()
			}
			body = append(nb, body[last:]...)
			changed = true
		}
		newCode = appendLEB(newCode, uint64(len(body)))
		newCode = append(newCode, body...)
	}
	if r.err != nil {
		return nil, r.err
	}
	if !changed {
		return nil, nil
	}
	out := make([]byte, 0, len(data)+len(newCode)-len(code))
	out = append(out, data[:codeStart]...)
	out = append(out, 10)
	out = appendLEB(out, uint64(len(newCode)))
	out = append(out, newCode...)
	return append(out, data[codeEnd:]...), nil
}

// appendWasmStackCheck appends code that calls overflow when the frame of a
// would start below the limit global.
func appendWasmStackCheck(b []byte, a wasmFrameAlloc, sp, limit, overflow uint64) []byte {
	if a.after != 0 {
		b = append(b, 0x20) // local.get L
		b = appendLEB(b, a.local)
	} else {
		b = append(b, 0x23) // global.get SP
		b = appendLEB(b, sp)
		b = append(b, 0x41) // i32.const size
		b = appendSLEB(b, a.size)
		b = append(b, 0x6b) // i32.sub
	}
	b = append(b, 0x23) // global.get limit
	b = appendLEB(b, limit)
	b = append(b, 0x49, 0x04, 0x40, 0x10) // i32.lt_u, if, call overflow
	b = appendLEB(b, overflow)
	return append(b, 0x0b) // end
}
