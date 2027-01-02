package main

// This program must not import a package, because an import can load
// internal/reflectlite.

//go:noinline
func equal(a, b any) bool { return a == b }

func main() {
	m := map[any]int{1: 2, "a": 3}
	println(equal(1, 1), m["a"])
}
