package main

import (
	"math"
	"os"
)

type samples [257]float32

//go:noheap
//go:noinline
func same(x, y samples) bool {
	return x == y
}

func main() {
	var x, y samples
	n := len(os.Args)
	for i := range x {
		v := float32((i + n) % 17)
		x[i] = v
		y[i] = v
	}
	println(same(x, y))

	y[256] = 1.5
	println(same(x, y))
	y[256] = float32((256 + n) % 17)

	x[0] = float32(math.Copysign(0, -1))
	y[0] = 0
	println(same(x, y))

	nan := float32(math.NaN())
	x[1] = nan
	y[1] = nan
	println(same(x, y))
}
