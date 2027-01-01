package queue_test

import (
	"internal/queue"
	"math/rand"
	"testing"
)

type item struct {
	queue.Node[item]
	key, seq int
}

func (x *item) Before(y *item) bool {
	return x.key < y.key || x.key == y.key && x.seq < y.seq
}

// first returns the index of the element that must leave the queue next.
func first(model []*item) int {
	best := 0
	for i, x := range model {
		if x.Before(model[best]) {
			best = i
		}
	}
	return best
}

func TestPriorityQueueRandom(t *testing.T) {
	for _, keys := range []int{1, 4, 1 << 20} {
		for seed := int64(1); seed <= 50; seed++ {
			rnd := rand.New(rand.NewSource(seed))
			var q queue.PriorityQueue[item, *item]
			var model, free []*item
			pushPercent := 80
			for op := 0; op < 500; op++ {
				if op%100 == 0 {
					pushPercent = 20 + rnd.Intn(70)
				}
				if rnd.Intn(100) < pushPercent {
					// Timers are pushed again after they were removed.
					x := &item{}
					if len(free) != 0 {
						x, free = free[len(free)-1], free[:len(free)-1]
					}
					x.key, x.seq = rnd.Intn(keys), op
					q.Push(x)
					model = append(model, x)
				} else if len(model) != 0 {
					i := first(model)
					want := model[i]
					if rnd.Intn(2) == 0 {
						if got := q.Pop(); got != want {
							t.Fatalf("seed %d op %d: Pop returned the wrong element", seed, op)
						}
					} else {
						i = rnd.Intn(len(model))
						want = model[i]
						if !q.Remove(want) {
							t.Fatalf("seed %d op %d: Remove returned false", seed, op)
						}
					}
					if want.Queued() || q.Remove(want) {
						t.Fatalf("seed %d op %d: removed element is still queued", seed, op)
					}
					model = append(model[:i], model[i+1:]...)
					free = append(free, want)
				}
				n, msg := q.Check()
				if msg != "" {
					t.Fatalf("seed %d op %d: %s", seed, op, msg)
				}
				if n != len(model) {
					t.Fatalf("seed %d op %d: len %d, want %d", seed, op, n, len(model))
				}
				if len(model) == 0 {
					if q.Peek() != nil {
						t.Fatalf("seed %d op %d: Peek of an empty queue", seed, op)
					}
				} else if q.Peek() != model[first(model)] {
					t.Fatalf("seed %d op %d: Peek returned the wrong element", seed, op)
				}
			}
		}
	}
}
