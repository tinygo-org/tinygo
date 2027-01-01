package queue

// Check returns the number of elements and the first broken invariant, or "".
func (q *PriorityQueue[T, P]) Check() (n int, msg string) {
	if q.root != nil && P(q.root).Links().parent != nil {
		return 0, "root has a parent"
	}
	var prev *T
	var visit func(x *T)
	visit = func(x *T) {
		if x == nil {
			return
		}
		l := P(x).Links()
		visit(l.left)
		n++
		if !l.queued {
			msg = "element in the queue is not queued"
		}
		if prev == nil && x != q.first {
			msg = "first is not the first element"
		}
		if prev != nil && !P(prev).Before(x) {
			msg = "elements out of order"
		}
		for _, c := range []*T{l.left, l.right} {
			if c != nil && (P(c).Links().parent != x || P(c).Links().prio > l.prio) {
				msg = "bad child"
			}
		}
		prev = x
		visit(l.right)
	}
	visit(q.root)
	return n, msg
}
