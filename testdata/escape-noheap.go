package main

//go:noheap
func main() {
	var a int
	add(&a)
}

//go:noinline
func add(p *int) { *p++ }
