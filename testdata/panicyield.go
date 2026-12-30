package main

// Test that a panic message is complete when another goroutine panics too.

import "runtime"

// yields stands for a console that yields while it prints.
type yields struct{}

func (yields) Error() string {
	runtime.Gosched()
	return "first"
}

func second() {
	panic("second")
}

func main() {
	go second()
	panic(yields{})
}
