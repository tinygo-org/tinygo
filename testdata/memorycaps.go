package main

import (
	"runtime"
	"runtime/memory"
)

type node struct {
	next *node
	val  int
}

func main() {
	p := memory.New[int](0)
	println("new:", *p)
	*p = 5
	println("new:", *p)

	s := memory.MakeSlice[byte](0, 3, 8)
	println("slice:", len(s), cap(s), s[0], s[1], s[2])

	e := memory.New[struct{}](0)
	println("empty:", e != nil)

	newNode := memory.New[node]
	var head *node
	for i := 0; i < 100; i++ {
		n := newNode(0)
		n.val = i
		n.next = head
		head = n
	}
	runtime.GC()
	sum := 0
	for n := head; n != nil; n = n.next {
		sum += n.val
	}
	println("sum:", sum)

	defer func() {
		println("recovered:", recover() != nil)
	}()
	n := -1
	memory.MakeSlice[int](0, n, n)
}
