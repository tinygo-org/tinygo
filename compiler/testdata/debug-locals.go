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

func noParams() int { return 1 }

func twoResults(a int) (int, bool) { return a, true }

func generic[E any](x E) E {
	var s E = x
	return s
}

var genericResult = generic(3)
