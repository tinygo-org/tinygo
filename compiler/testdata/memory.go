package main

import "runtime/memory"

type pair struct {
	p *int
	n int
}

func newInt() *int {
	return memory.New[int](memory.DMA)
}

func newPair(caps memory.Caps) *pair {
	return memory.New[pair](caps)
}

func newEmpty() *struct{} {
	return memory.New[struct{}](memory.DMA)
}

func makeBytes(n int) []byte {
	return memory.MakeSlice[byte](memory.DMA, n, n)
}

func makePairs(n, c int) []pair {
	return memory.MakeSlice[pair](memory.Retained, n, c)
}

func newIntFunc() func(memory.Caps) *int {
	return memory.New[int]
}
