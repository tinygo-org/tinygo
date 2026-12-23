package lib2

// T and Outer have the same names as in lib, but different results.

type T struct{ N int }

func (t T) Add[E ~int](e E) E { return E(t.N) + e + 100 }

func (t T) hidden[E ~int](e E) E { return E(t.N) - e + 100 }

type Outer struct{ T }

func (o Outer) Hidden() (func(int) int, func(Outer, int) int) {
	return o.hidden[int], Outer.hidden[int]
}
