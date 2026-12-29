package emptystring

import "unsafe"

type name string

var (
	empty    = ""
	nonEmpty = "x"
	sliced   = "abc"[1:1] // zero length, non-nil data pointer
	nilData  = unsafe.String(nil, 0)
	nameE    = name("")
	nameX    = name("x")
)

//go:noinline
func isEmpty(s string) bool { return s == "" }

//go:noinline
func notEmpty(s string) bool { return s != "" }

//go:noinline
func isEmptyRev(s string) bool { return "" == s }

//go:noinline
func notEmptyRev(s string) bool { return "" != s }

//go:noinline
func Test() {
	for _, tc := range []struct {
		name string
		s    string
	}{
		{"empty", empty},
		{"nonEmpty", nonEmpty},
		{"sliced", sliced},
		{"nilData", nilData},
		{"concat", nonEmpty[:0] + nonEmpty[1:]},
	} {
		println(tc.name, isEmpty(tc.s), notEmpty(tc.s), isEmptyRev(tc.s), notEmptyRev(tc.s),
			tc.s == "", tc.s != "")
	}

	// Named string types.
	println("named", nameE == "", nameE != "", nameX == "", nameX != "")

	// Constant on both sides.
	println("const", "" == "", "" != "", "" == "x", "" != "x")

	// Used directly in control flow.
	if sliced == "" {
		println("branch empty")
	}
	if nonEmpty != "" {
		println("branch nonempty")
	}
}
