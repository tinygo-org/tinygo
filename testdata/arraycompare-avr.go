package main

type samples [65]float32

//go:noheap
//go:noinline
func same(x, y samples) bool {
	return x == y
}

func main() {
	var x, y samples
	for i := range x {
		v := float32(i % 17)
		x[i] = v
		y[i] = v
	}
	println(same(x, y))

	y[64] = 1.5
	println(same(x, y))
}
