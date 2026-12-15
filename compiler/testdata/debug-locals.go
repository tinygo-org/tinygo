package main

type point struct{ x, y int }

//go:noinline
func use(p *point) {}

func sliceLocal(n int) int {
	s := make([]byte, n, 10)
	return len(s)
}

func addrLocal() int {
	p := point{1, 2}
	use(&p)
	return p.x
}
