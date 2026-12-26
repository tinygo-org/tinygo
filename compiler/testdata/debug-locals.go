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

type node[T any] struct {
	v    T
	next *node[T]
}

func genericNodes[T any](x T) T {
	a := node[T]{v: x}
	b := node[T]{v: x, next: &a}
	c := b
	return c.next.v
}

var genericNodesResult = genericNodes(3)

func genericComposite[E any](x E) E {
	gs := struct{ value E }{value: x}
	gf := func(e E) E { return e }
	var gi interface{ Get() E }
	_ = gi
	return gf(gs.value)
}

var genericCompositeResult = genericComposite(3)

var global int

func readGlobal() int {
	global++
	return global
}

type myErr int

func (myErr) Error() string { return "" }

func implicitConversion() error {
	e := myErr(3)
	return e
}

type pair struct {
	a, b int
	s    string
}

//go:noinline
func makePair(n int) pair { return pair{n, n, "x"} }

func callResult() int {
	q := makePair(5)
	return q.a + q.b
}

func arrayLocal(i int) int {
	arr := [3]int{i, i + 1, i + 2}
	return arr[i%3]
}

type big struct {
	a [100]byte
	n int
}

//go:noinline
func makeBig(n int) big { return big{n: n} }

func copyBig(n int) int {
	b := makeBig(n)
	c := b
	b.n = 99
	return c.n + b.n
}

func captured(x int) func() int {
	return func() int { return x }
}

type one struct{ v int }

var oneGlobal one

func singleField() one {
	o := oneGlobal
	return o
}
