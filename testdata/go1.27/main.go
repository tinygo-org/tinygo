package main

// Generic methods (Go 1.27): method values and method expressions of types in
// other packages.

import (
	"github.com/tinygo-org/tinygo/testdata/go1.27/lib"
	"github.com/tinygo-org/tinygo/testdata/go1.27/lib2"
)

type outer struct{ *lib.T }

func main() {
	// Types with the same name in two packages.
	f1, f2 := lib.T{1}.Add[int], lib2.T{1}.Add[int]
	println("method values:", f1(2), f2(2))
	g1, g2 := lib.T.Add[int], lib2.T.Add[int]
	println("method expressions:", g1(lib.T{3}, 4), g2(lib2.T{3}, 4))

	// Unexported methods promoted from an embedded type.
	o1, o2 := lib.Outer{lib.T{9}}, lib2.Outer{lib2.T{9}}
	h1, k1 := o1.Hidden()
	h2, k2 := o2.Hidden()
	println("unexported method values:", h1(1), h2(1))
	println("unexported method expressions:", k1(o1, 2), k2(o2, 2))

	// Methods promoted from an embedded pointer to a type in another package.
	o := outer{&lib.T{10}}
	inc, incExpr := o.Inc[int], outer.Inc[int]
	println("promoted method value:", inc(1), o.N)
	println("promoted method expression:", incExpr(o, 1), o.N)
}
