package builder

import (
	"bytes"
	"testing"
)

func wasmSection(id byte, content []byte) []byte {
	return append(appendLEB([]byte{id}, uint64(len(content))), content...)
}

func wasmBody(code []byte) []byte {
	body := append([]byte{1, 1, 0x7f}, code...) // one i32 local
	return append(appendLEB(nil, uint64(len(body))), body...)
}

// wasmStackCheckModule returns a module with an import, the given function
// bodies, globals __stack_pointer and tinygo_stack_limit, and function 4
// named tinygo_stack_overflow.
func wasmStackCheckModule(bodies [][]byte, names bool) []byte {
	var m []byte
	m = append(m, "\x00asm\x01\x00\x00\x00"...)
	m = append(m, wasmSection(1, []byte{1, 0x60, 0, 0})...)
	imp := append([]byte{1, 3}, "env"...)
	imp = append(imp, 3)
	imp = append(imp, "imp"...)
	m = append(m, wasmSection(2, append(imp, 0, 0))...)
	m = append(m, wasmSection(3, []byte{4, 0, 0, 0, 0})...)
	m = append(m, wasmSection(6, []byte{2, 0x7f, 1, 0x41, 0x80, 0x80, 0x04, 0x0b, 0x7f, 1, 0x41, 0, 0x0b})...)
	code := []byte{byte(len(bodies))}
	for _, b := range bodies {
		code = append(code, wasmBody(b)...)
	}
	m = append(m, wasmSection(10, code)...)
	if !names {
		return m
	}
	ns := append([]byte{4}, "name"...)
	fn := append([]byte{1, 4, 21}, "tinygo_stack_overflow"...)
	ns = append(ns, append([]byte{1, byte(len(fn))}, fn...)...)
	gl := append([]byte{2, 0, 15}, "__stack_pointer"...)
	gl = append(gl, 1, 18)
	gl = append(gl, "tinygo_stack_limit"...)
	ns = append(ns, append([]byte{7, byte(len(gl))}, gl...)...)
	return append(m, wasmSection(0, ns)...)
}

func TestWasmStackCheck(t *testing.T) {
	const sp, limit, overflow = 0, 1, 4
	// A 32 byte frame in local 0 that calls the import and is freed again.
	frame := []byte{0x23, 0x00, 0x41, 0x20, 0x6b, 0x22, 0x00, 0x24, 0x00, 0x10, 0x00, 0x20, 0x00, 0x41, 0x20, 0x6a, 0x24, 0x00, 0x0b}
	leaf := []byte{0x23, 0x00, 0x41, 0x80, 0x01, 0x6b, 0x21, 0x00, 0x0b}       // 128 byte frame in local 0, SP not stored back
	bare := []byte{0x23, 0x00, 0x41, 0x10, 0x6b, 0x28, 0x02, 0x00, 0x1a, 0x0b} // 16 byte frame used without a local
	none := []byte{0x00, 0x0b}
	bodies := [][]byte{frame, none, leaf, bare}

	insert := func(b []byte, at int, code []byte) []byte {
		out := append([]byte{}, b[:at]...)
		out = append(out, code...)
		return append(out, b[at:]...)
	}
	fromLocal := appendWasmStackCheck(nil, wasmFrameAlloc{after: 1, local: 0}, sp, limit, overflow)
	if want := []byte{0x20, 0x00, 0x23, 0x01, 0x49, 0x04, 0x40, 0x10, 0x04, 0x0b}; !bytes.Equal(fromLocal, want) {
		t.Errorf("check from a local is %x, want %x", fromLocal, want)
	}
	computed := appendWasmStackCheck(nil, wasmFrameAlloc{size: 16}, sp, limit, overflow)
	if want := []byte{0x23, 0x00, 0x41, 0x10, 0x6b, 0x23, 0x01, 0x49, 0x04, 0x40, 0x10, 0x04, 0x0b}; !bytes.Equal(computed, want) {
		t.Errorf("computed check is %x, want %x", computed, want)
	}

	out, err := wasmStackCheckBytes(wasmStackCheckModule(bodies, true))
	if err != nil {
		t.Fatal(err)
	}
	want := wasmStackCheckModule([][]byte{
		insert(frame, 9, fromLocal),
		none,
		insert(leaf, 8, fromLocal),
		insert(bare, 0, computed),
	}, true)
	if !bytes.Equal(out, want) {
		t.Errorf("rewritten module differs\n got: %x\nwant: %x", out, want)
	}

	if out, err := wasmStackCheckBytes(wasmStackCheckModule([][]byte{none}, true)); out != nil || err != nil {
		t.Errorf("got %x, %v for a module without frames, want no change", out, err)
	}
	if _, err := wasmStackCheckBytes(wasmStackCheckModule(bodies, false)); err != errWasmStackCheckNames {
		t.Errorf("got %v without the names, want errWasmStackCheckNames", err)
	}
}

func TestWasmLEB(t *testing.T) {
	for _, v := range []int64{0, 1, 63, 64, 127, 128, -1, -64, -65, 1 << 40, -1 << 40} {
		r := &wasmReader{b: appendSLEB(nil, v)}
		if got := r.sleb(); got != v || r.err != nil || r.p != len(r.b) {
			t.Errorf("sleb %d: got %d, %v", v, got, r.err)
		}
		if v < 0 {
			continue
		}
		r = &wasmReader{b: appendLEB(nil, uint64(v))}
		if got := r.leb(); got != uint64(v) || r.err != nil || r.p != len(r.b) {
			t.Errorf("leb %d: got %d, %v", v, got, r.err)
		}
	}
}
