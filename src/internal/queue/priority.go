// Package queue provides an intrusive priority queue. The links are part of the
// elements, so no operation allocates memory.
package queue

import _ "unsafe" // for go:linkname

// Node contains the links of an element. Embed it in the element type.
type Node[T any] struct {
	left, right, parent *T

	// prio is random and keeps the tree balanced.
	prio uint32

	queued bool
}

// Links returns n. Types that embed a Node use it to implement Element.
func (n *Node[T]) Links() *Node[T] {
	return n
}

// Queued reports whether the element is in a queue.
func (n *Node[T]) Queued() bool {
	return n.queued
}

// Element is a pointer to a type that embeds Node.
type Element[T any] interface {
	*T
	Links() *Node[T]

	// Before reports whether the element leaves the queue before other. It
	// must be a strict total order.
	Before(other *T) bool
}

// PriorityQueue returns its elements in the order of Before. The zero value is an
// empty queue. It is implemented as a treap.
type PriorityQueue[T any, P Element[T]] struct {
	root, first *T
}

// Peek returns the first element, or nil if the queue is empty.
func (q *PriorityQueue[T, P]) Peek() *T {
	return q.first
}

// Push adds x, which must not be in a queue.
func (q *PriorityQueue[T, P]) Push(x *T) {
	prio := fastrand()
	n := P(x).Links()
	n.prio = prio
	n.queued = true
	if q.first == nil || P(x).Before(q.first) {
		q.first = x
	}

	// Find the place for x. Parents have a higher or equal prio.
	slot := &q.root
	cur := q.root
	for cur != nil && P(cur).Links().prio >= prio {
		n.parent = cur
		slot = &P(cur).Links().right
		if P(x).Before(cur) {
			slot = &P(cur).Links().left
		}
		cur = *slot
	}
	*slot = x

	// Split the subtree that was there into the elements before and after x.
	before, after := &n.left, &n.right
	beforeParent, afterParent := x, x
	for cur != nil {
		c := P(cur).Links()
		if P(x).Before(cur) {
			*after = cur
			c.parent = afterParent
			afterParent = cur
			after = &c.left
			cur = c.left
		} else {
			*before = cur
			c.parent = beforeParent
			beforeParent = cur
			before = &c.right
			cur = c.right
		}
	}
	*before, *after = nil, nil
}

// Pop removes and returns the first element. The queue must not be empty.
func (q *PriorityQueue[T, P]) Pop() *T {
	x := q.first
	q.remove(x)
	return x
}

// Remove removes x and reports whether it was queued. x must not be in another
// queue.
func (q *PriorityQueue[T, P]) Remove(x *T) bool {
	if !P(x).Links().queued {
		return false
	}
	q.remove(x)
	return true
}

func (q *PriorityQueue[T, P]) remove(x *T) {
	n := P(x).Links()
	if x == q.first {
		// The first element has no left child.
		q.first = n.parent
		for c := n.right; c != nil; c = P(c).Links().left {
			q.first = c
		}
	}

	parent := n.parent
	slot := &q.root
	if parent != nil {
		slot = &P(parent).Links().left
		if *slot != x {
			slot = &P(parent).Links().right
		}
	}

	// Join the children. All elements in a go before those in b.
	a, b := n.left, n.right
	for a != nil && b != nil {
		an, bn := P(a).Links(), P(b).Links()
		if an.prio >= bn.prio {
			*slot = a
			an.parent = parent
			parent = a
			slot = &an.right
			a = an.right
		} else {
			*slot = b
			bn.parent = parent
			parent = b
			slot = &bn.left
			b = bn.left
		}
	}
	if a == nil {
		a = b
	}
	*slot = a
	if a != nil {
		P(a).Links().parent = parent
	}

	n.left, n.right, n.parent = nil, nil, nil
	n.queued = false
}

//go:linkname fastrand runtime.fastrand
func fastrand() uint32
