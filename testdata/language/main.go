package main

// Tests of the Go language. Each test has its own package, so a rollback of one
// package initializer does not affect the others. Test is noinline because AVR
// goroutine stacks are too small for all the tests in one frame.

import (
	"github.com/tinygo-org/tinygo/testdata/language/binop"
	"github.com/tinygo-org/tinygo/testdata/language/builtins"
	"github.com/tinygo-org/tinygo/testdata/language/clearloop"
	"github.com/tinygo-org/tinygo/testdata/language/compareorder"
	"github.com/tinygo-org/tinygo/testdata/language/emptystring"
	"github.com/tinygo-org/tinygo/testdata/language/float"
	"github.com/tinygo-org/tinygo/testdata/language/makeslice"
	"github.com/tinygo-org/tinygo/testdata/language/mathbits"
	"github.com/tinygo-org/tinygo/testdata/language/slice"
	"github.com/tinygo-org/tinygo/testdata/language/stringfrombytes"
	"github.com/tinygo-org/tinygo/testdata/language/structs"
	"github.com/tinygo-org/tinygo/testdata/language/typealias"
)

func main() {
	println("# binop")
	binop.Test()
	println("# clearloop")
	clearloop.Test()
	println("# compareorder")
	compareorder.Test()
	println("# emptystring")
	emptystring.Test()
	println("# float")
	float.Test()
	println("# builtins")
	builtins.Test()
	println("# makeslice")
	makeslice.Test()
	println("# mathbits")
	mathbits.Test()
	println("# slice")
	slice.Test()
	println("# stringfrombytes")
	stringfrombytes.Test()
	println("# structs")
	structs.Test()
	println("# typealias")
	typealias.Test()
}
