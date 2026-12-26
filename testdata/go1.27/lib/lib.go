package lib

type T struct{ N int }

func (t T) Add[E ~int](e E) E { return E(t.N) + e }

func (t *T) Inc[E ~int](e E) E { t.N++; return E(t.N) + e }

func (t T) hidden[E ~int](e E) E { return E(t.N) - e }

type Outer struct{ T }

func (o Outer) Hidden() (func(int) int, func(Outer, int) int) {
	return o.hidden[int], Outer.hidden[int]
}
