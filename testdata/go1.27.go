package main

// Generic methods (Go 1.27): method values and method expressions.

type T struct{ n int }

func (t T) Add[E ~int](e E) E { return E(t.n) + e }

func (t *T) Inc[E ~int](e E) E { t.n++; return E(t.n) + e }

type pair[V any] struct{ v V }

func (p pair[V]) With[E any](e E) (V, E) { return p.v, e }

type outer struct{ T }

func main() {
	f := T{1}.Add[int]
	println("method value:", f(2))
	g := T.Add[int]
	println("method expression:", g(T{3}, 4))

	p := &T{5}
	h := p.Inc[int]
	println("pointer method value:", h(1))
	k := (*T).Inc[int]
	println("pointer method expression:", k(p, 1))

	v, e := pair[string]{"a"}.With[int](1)
	println("direct call:", v, e)
	w := pair[string]{"b"}.With[bool]
	v, b := w(true)
	println("generic receiver:", v, b)

	o := outer{T{8}}
	ov := o.Add[int]
	println("promoted method value:", ov(1))
	oe := outer.Add[int]
	println("promoted method expression:", oe(o, 2))

	localInt()
	localString()

	println("in a generic function:", viaTypeParam(1))
}

// Two local types named x must give two different wrappers.
func localInt() {
	type x int
	f := pair[string]{"c"}.With[x]
	v, n := f(3)
	println("local type:", v, n)
}

func localString() {
	type x string
	f := pair[string]{"d"}.With[x]
	v, s := f("e")
	println("other local type:", v, s)
}

// Same instance as the method value in main, from inside a generic function.
func viaTypeParam[X ~int](x X) X {
	f := T{10}.Add[X]
	return f(x)
}
